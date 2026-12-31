package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync"

	actool "github.com/Autumn-27/norma/tool"
)

// These hooks are installed by the server with the task database. The agent
// package deliberately does not import db. An unavailable policy reader blocks
// sandbox execution; it can never silently turn a mandatory header off.
var taskHeaderHooks struct {
	sync.RWMutex
	check func(int64) (bool, error)
	fetch func(int64) actool.CoreTool
}

var taskURLBlockHooks struct {
	sync.RWMutex
	check func(int64) (bool, error)
}

// SetTaskURLBlockWebFetchCheck selects an inspected HTTP WebFetch for tasks
// whose URL block rules cannot be enforced on opaque TLS tunnels.
func SetTaskURLBlockWebFetchCheck(check func(int64) (bool, error)) {
	taskURLBlockHooks.Lock()
	taskURLBlockHooks.check = check
	taskURLBlockHooks.Unlock()
}

func SetTaskRequiredHeaderHooks(check func(int64) (bool, error), webFetch func(int64) actool.CoreTool) {
	taskHeaderHooks.Lock()
	taskHeaderHooks.check, taskHeaderHooks.fetch = check, webFetch
	taskHeaderHooks.Unlock()
}

func requiredHeadersForTask(taskID int64) (bool, error) {
	if taskID <= 0 {
		return false, nil
	}
	taskHeaderHooks.RLock()
	check := taskHeaderHooks.check
	taskHeaderHooks.RUnlock()
	if check == nil {
		return false, errors.New("política de cabeçalhos da tarefa indisponível")
	}
	return check(taskID)
}

func taskIDForHeaderPolicy(ctx context.Context) int64 {
	if id := RunInfoFrom(ctx).TaskID; id > 0 {
		return id
	}
	if info, ok := SandboxRunInfoFromContext(ctx); ok {
		id, _ := strconv.ParseInt(info.TaskID, 10, 64)
		return id
	}
	return 0
}

func taskRequiredWebFetch(ctx context.Context) actool.CoreTool {
	id := taskIDForHeaderPolicy(ctx)
	if id <= 0 {
		return nil
	}
	active, err := requiredHeadersForTask(id)
	if err == nil && !active {
		taskURLBlockHooks.RLock()
		check := taskURLBlockHooks.check
		taskURLBlockHooks.RUnlock()
		if check == nil {
			return blockedMandatoryWebFetch{CoreTool: actool.NewWebFetch(actool.WebFetchConfig{})}
		}
		active, err = check(id)
	}
	if err == nil && !active {
		return nil
	}
	taskHeaderHooks.RLock()
	fetch := taskHeaderHooks.fetch
	taskHeaderHooks.RUnlock()
	if fetch == nil {
		return blockedMandatoryWebFetch{CoreTool: actool.NewWebFetch(actool.WebFetchConfig{})}
	}
	return fetch(id) // its database read fails closed at Call when policy is unavailable
}

type blockedMandatoryWebFetch struct{ actool.CoreTool }

func (blockedMandatoryWebFetch) Call(context.Context, json.RawMessage, *actool.ToolContext) (actool.Result, error) {
	return actool.Errorf("WebFetch bloqueado: política HTTP da tarefa indisponível"), nil
}
