package scopenet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
	actool "github.com/Autumn-27/norma/tool"
)

// sandboxDisabledForTest bypasses the network sandbox so WrapBash returns the
// unwrapped tool. It is a test-only seam, mirroring agent.SetCapabilityStrictMode:
// only the server test suite's TestMain sets it, so the production binary always
// runs task Bash fail-closed through the scoped sandbox.
var sandboxDisabledForTest atomic.Bool

// SetSandboxDisabledForTest toggles the test-only sandbox bypass. The server test
// suite calls it because its handoff/checkpoint/polling tests exercise worker-loop
// logic (not network isolation) against loopback fixtures the scoped proxy would
// refuse, and the bwrap/socat toolchain is absent in the test container — the same
// condition under which scopenet's own tests skip. Never called in production.
func SetSandboxDisabledForTest(v bool) { sandboxDisabledForTest.Store(v) }

// WrapBash keeps the SDK's schema and permissions while replacing the process
// launcher for task-scoped calls. Every network socket must cross the scoped
// proxy; tools that ignore HTTP_PROXY simply cannot reach the host network.
func WrapBash(original actool.CoreTool, database *db.DB, taskID int64) actool.CoreTool {
	if original == nil || database == nil || taskID <= 0 {
		return original
	}
	if sandboxDisabledForTest.Load() {
		return original
	}
	return &scopedBash{CoreTool: original, db: database, taskID: taskID}
}

type scopedBash struct {
	actool.CoreTool
	db     *db.DB
	taskID int64
}

func (t *scopedBash) Call(ctx context.Context, input json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	var in struct {
		Command         string `json:"command"`
		TimeoutMS       int    `json:"timeout_ms"`
		RunInBackground bool   `json:"run_in_background"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return actool.Errorf("argumentos inválidos para Bash"), nil
	}
	if strings.TrimSpace(in.Command) == "" {
		return actool.Errorf("comando vazio"), nil
	}
	if in.RunInBackground {
		return actool.Errorf("execução em segundo plano indisponível para tarefas com isolamento de rede; execute o comando de forma síncrona"), nil
	}
	limit := 120 * time.Second
	if in.TimeoutMS > 0 {
		limit = time.Duration(in.TimeoutMS) * time.Millisecond
		if limit > 600*time.Second {
			limit = 600 * time.Second
		}
	}
	workDir, env := "", []string(nil)
	if tc != nil {
		workDir, env = tc.WorkingDir, tc.Env
	}
	if workDir == "" {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			return actool.Errorf("diretório de execução indisponível"), nil
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	proxy, err := New(t.db, t.taskID)
	if err != nil {
		return actool.Errorf("isolamento de rede indisponível: " + err.Error()), nil
	}
	defer proxy.Close()
	cmd, err := Command(runCtx, proxy.SocketPath, workDir, env, "/bin/bash", "-c", in.Command)
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	output := &boundedOutput{limit: 2 << 20}
	cmd.Stdout, cmd.Stderr = output, output
	err = cmd.Run()
	body := strings.TrimSpace(actool.Capture(tc, output.String()))
	if output.Truncated() {
		body += "\n[saída limitada a 2 MiB; grave resultados longos em arquivo da tarefa]"
	}
	if runCtx.Err() == context.DeadlineExceeded {
		return actool.Errorf(body + fmt.Sprintf("\n[tempo limite de %s excedido]", limit)), nil
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return actool.Errorf(body + fmt.Sprintf("\n[código de saída %d]", exit.ExitCode())), nil
		}
		return actool.Errorf(body + "\n[falha ao iniciar ou executar: " + err.Error() + "]"), nil
	}
	if body == "" {
		body = "(comando sem saída)"
	}
	return actool.Text(body), nil
}

// boundedOutput drains stdout/stderr without letting a verbose command consume
// unbounded backend memory. Full output can still be written to task files.
type boundedOutput struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (w *boundedOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	remaining := w.limit - w.buf.Len()
	if remaining > 0 {
		if len(p) < remaining {
			remaining = len(p)
		}
		_, _ = w.buf.Write(p[:remaining])
	}
	if n > remaining {
		w.truncated = true
	}
	return n, nil
}

func (w *boundedOutput) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func (w *boundedOutput) Truncated() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.truncated
}
