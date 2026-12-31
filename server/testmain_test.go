package server

import (
	"database/sql"
	"fmt"
	"log"
	"net/url"
	"os"
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
	"github.com/BaaRai/NeuroArtex/scopenet"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestMain acquires a PostgreSQL advisory lock (7337741002) for the entire
// server test suite so cross-package DELETE cleanup races with db/agent
// packages are avoided when running `go test ./...`.
func TestMain(m *testing.M) {
	// The executor tests (execpriv_root_linux_test.go) start this binary as the bash
	// shim and as the MCP drop shim, the way cmd/artex's main does.
	RunExecShimIfRequested(os.Args)
	// The server suite runs worker Bash directly: its handoff/checkpoint/polling
	// tests drive worker-loop logic against loopback fixtures, not network
	// isolation, and the bwrap/socat sandbox toolchain is absent here. Production
	// keeps the scoped sandbox — this seam is never set outside tests.
	scopenet.SetSandboxDisabledForTest(true)
	// Norma keeps background-task output in os.TempDir()/norma. The tests get a temp
	// directory of their own, so a session they start never writes the host's
	// <temp>/norma. It is world-writable and sticky like /tmp: MkdirTemp makes it
	// 0700, which the executor of the root tests could not traverse.
	tmp, err := os.MkdirTemp("", "artex-test-tmp-")
	if err != nil {
		log.Fatalf("test temp directory: %v", err)
	}
	if err := os.Chmod(tmp, 0o777|os.ModeSticky); err != nil {
		os.RemoveAll(tmp)
		log.Fatalf("test temp directory: %v", err)
	}
	os.Setenv("TMPDIR", tmp)
	// run removes the temp directory on every exit path: os.Exit runs no defer.
	run := func() int {
		code := m.Run()
		os.RemoveAll(tmp)
		return code
	}
	// Own database per package (#80): with separate databases, packages stop
	// contending on shared tables and the advisory lock below stops
	// serializing go test ./... across packages.
	db.SuffixTestDatabase("server")
	// Fixed test key via env: NewManager's InitSecrets then writes no key file.
	// Not in the sealed-environment helper process (envseal_linux_test.go): it must see
	// the empty ARTEX_SECRET_KEY the parent test set.
	if os.Getenv("ARTEX_SEAL_TEST_HELPER") != "1" {
		os.Setenv("ARTEX_SECRET_KEY", "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	}
	// A re-exec test helper is exempt from every database step below: the suite starts
	// it via os.Args[0] (with -test.run) to probe one behavior in a fresh process, and
	// it brings its own controlled environment. envseal seals the environment it was
	// handed and asserts on it, so it must not have ARTEX_PG_DSN rewritten to the test
	// DSN, a live connection opened, or the shared advisory lock taken — any of which
	// would mutate the very environment it is probing. The other helpers set a dummy,
	// unreachable ARTEX_PG_DSN their TestMain and NewManager give up on at once. Run it
	// directly, the same as the suite does when db.DSN() gives up.
	if isReExecTestHelper() {
		os.Exit(run())
	}
	// The server suite refuses to run against the application database: it needs a
	// dedicated test database via ARTEX_TEST_PG_DSN whose name differs from ARTEX_PG_DSN.
	liveDSN, _, liveErr := db.DSN()
	testDSN := os.Getenv("ARTEX_TEST_PG_DSN")
	if testDSN == "" {
		if liveErr == nil {
			fmt.Fprintln(os.Stderr, "testes do servidor recusados: configure ARTEX_TEST_PG_DSN com outro banco; ARTEX_PG_DSN é o banco da aplicação")
			os.Exit(2)
		}
		os.Exit(run())
	}
	testURL, err := url.Parse(testDSN)
	if err != nil || testURL.Path == "" || testURL.Path == "/" {
		fmt.Fprintln(os.Stderr, "ARTEX_TEST_PG_DSN precisa indicar um banco de testes específico")
		os.Exit(2)
	}
	if liveErr == nil {
		liveURL, parseErr := url.Parse(liveDSN)
		if parseErr != nil || testURL.Path == liveURL.Path {
			fmt.Fprintln(os.Stderr, "ARTEX_TEST_PG_DSN precisa ter outro nome de banco que o ARTEX")
			os.Exit(2)
		}
	}
	os.Setenv("ARTEX_PG_DSN", testDSN)
	os.Setenv("ARTEX_TEST_DB_ISOLATED", "1")
	dsn := testDSN
	conn, err := sql.Open("pgx", dsn)
	if err != nil || conn.Ping() != nil {
		os.Exit(run())
	}
	defer conn.Close()
	if _, err := conn.Exec(`SELECT pg_advisory_lock(7337741002)`); err != nil {
		os.Exit(run())
	}
	defer conn.Exec(`SELECT pg_advisory_unlock(7337741002)`) //nolint:errcheck
	os.Exit(run())
}

// isReExecTestHelper reports whether this process is one of the server suite's
// re-exec helper children: a fresh process the suite starts via os.Args[0] (with
// -test.run) to probe one behavior in isolation. Each sets a dedicated sentinel
// in the child's environment. These children manage their own database settings
// (often a dummy, unreachable ARTEX_PG_DSN), so TestMain's application-database
// guard must not refuse them. A new re-exec helper adds its sentinel here. The
// sentinel names are duplicated as literals because each constant lives in a
// build-tagged file, while this TestMain compiles on every platform.
func isReExecTestHelper() bool {
	for _, env := range []string{
		"ARTEX_SEAL_TEST_HELPER",         // envseal_linux_test.go
		"ARTEX_NNP_SHIM_HELPER",          // execpriv_shim_nnp_linux_test.go
		"ARTEX_TEST_NORMA_RIPGREP_CHILD", // norma_ripgrep_unix_test.go
		"ARTEX_SEARCH_ENV_CHILD",         // search_route_test.go
	} {
		if os.Getenv(env) != "" {
			return true
		}
	}
	return false
}

// skipWithoutDSN skips the test when neither ARTEX_PG_DSN nor a config file
// supplies a database, so fixtures that t.Fatal on a NewManager error skip
// instead of failing. A configured database that cannot be reached still fails.
func skipWithoutDSN(t *testing.T) {
	t.Helper()
	if _, _, err := db.DSN(); err != nil {
		db.SkipPGUnavailable(t, err)
	}
}
