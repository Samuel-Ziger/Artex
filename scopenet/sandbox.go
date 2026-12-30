package scopenet

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Command starts a child in a network namespace with no route to the host or
// Internet. The only network path is an HTTP proxy listening on the sandbox's
// loopback interface, bridged through a Unix socket supplied by Proxy.
func Command(ctx context.Context, socketPath, workDir string, env []string, program string, args ...string) (*exec.Cmd, error) {
	if _, err := exec.LookPath("bwrap"); err != nil {
		return nil, fmt.Errorf("isolamento de rede indisponível: bwrap: %w", err)
	}
	if _, err := exec.LookPath("socat"); err != nil {
		return nil, fmt.Errorf("isolamento de rede indisponível: socat: %w", err)
	}
	if program == "" {
		return nil, errors.New("programa vazio")
	}
	if !filepath.IsAbs(socketPath) || filepath.Clean(socketPath) != socketPath {
		return nil, errors.New("socket do proxy inválido")
	}
	if !filepath.IsAbs(workDir) {
		return nil, errors.New("diretório de trabalho deve ser absoluto")
	}
	info, err := os.Lstat(socketPath)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return nil, errors.New("socket do proxy de escopo indisponível")
	}
	info, err = os.Stat(workDir)
	if err != nil || !info.IsDir() {
		return nil, errors.New("diretório de trabalho indisponível")
	}
	// /run and /tmp are private so host sockets cannot become alternate egress.
	// /proc is re-mounted inside the PID namespace, hiding host processes.
	bwrapArgs := []string{
		"--unshare-user", "--unshare-net", "--unshare-pid", "--unshare-ipc", "--disable-userns", "--die-with-parent",
		"--ro-bind", "/", "/", "--tmpfs", "/tmp", "--tmpfs", "/run",
		"--dev", "/dev", "--proc", "/proc", "--bind", workDir, workDir,
		"--ro-bind", socketPath, "/tmp/artex-scope-proxy.sock", "--chdir", workDir,
		"--", "/bin/sh", "-c",
		`socat TCP-LISTEN:8788,bind=127.0.0.1,reuseaddr,fork UNIX-CONNECT:/tmp/artex-scope-proxy.sock 2>/dev/null & relay=$!; sleep 0.05; "$@"; status=$?; kill "$relay" 2>/dev/null; wait "$relay" 2>/dev/null; exit "$status"`,
		"artex-sandbox", program,
	}
	bwrapArgs = append(bwrapArgs, args...)
	cmd := exec.CommandContext(ctx, "bwrap", bwrapArgs...)
	cmd.Dir = workDir
	cmd.Env = scopedEnv(env)
	return cmd, nil
}

func scopedEnv(extra []string) []string {
	// Replace every parent or tool proxy override with the scoped endpoint.
	proxyKeys := map[string]bool{
		"HTTP_PROXY": true, "HTTPS_PROXY": true, "ALL_PROXY": true,
		"http_proxy": true, "https_proxy": true, "all_proxy": true,
		"NO_PROXY": true, "no_proxy": true,
	}
	out := make([]string, 0, len(os.Environ())+len(extra)+10)
	for _, pair := range append(os.Environ(), extra...) {
		key, _, ok := strings.Cut(pair, "=")
		if ok && !proxyKeys[key] {
			out = append(out, pair)
		}
	}
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		out = append(out, key+"=http://127.0.0.1:8788")
	}
	out = append(out, "NO_PROXY=", "no_proxy=", "NODE_USE_ENV_PROXY=1")
	return out
}
