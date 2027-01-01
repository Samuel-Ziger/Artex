package server

import (
	"errors"
	"strings"
)

const settingBugBountyUsername = "bug_bounty_username"

func isBugBountyCategoryName(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.NewReplacer(" ", "", "-", "", "_", "").Replace(name)
	return name == "bugbounty" || name == "bugbunty" || name == "bugbouty"
}

func validBugBountyUsername(raw string) bool {
	if len(raw) < 1 || len(raw) > 80 || raw[0] == '.' || raw[0] == '-' || raw[0] == '_' {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}

// resolveBugBountyHeaders resolves only explicitly configured identification
// templates. No header is added to an unrelated task.
func resolveBugBountyHeaders(mode, custom, configured string, isBugBounty bool, templates map[string]string) (map[string]string, error) {
	if mode == "" {
		return templates, nil
	}
	if !isBugBounty {
		return nil, errors.New("a identificação de Bug Bounty só pode ser usada nessa categoria")
	}
	if mode == "none" {
		for _, value := range templates {
			if strings.Contains(value, "{username}") {
				return nil, errors.New("remova {username} dos cabeçalhos ao desativar o nome de usuário")
			}
		}
		return templates, nil
	}
	username := configured
	if mode == "custom" {
		username = custom
	} else if mode != "default" {
		return nil, errors.New("modo de identificação de Bug Bounty inválido")
	}
	if !validBugBountyUsername(username) {
		return nil, errors.New("informe um nome de usuário Bugcrowd válido nas configurações ou nesta tarefa")
	}
	if len(templates) == 0 {
		return nil, errors.New("configure o cabeçalho exigido pelo programa para identificar as requisições")
	}
	resolved := make(map[string]string, len(templates))
	usedUsername := false
	for name, value := range templates {
		if strings.Contains(value, "{username}") {
			usedUsername = true
		}
		resolved[name] = strings.ReplaceAll(value, "{username}", username)
	}
	if !usedUsername {
		return nil, errors.New("ao usar o nome de usuário, inclua {username} em pelo menos um cabeçalho")
	}
	return resolved, nil
}
