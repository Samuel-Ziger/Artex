package server

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"

	"github.com/Autumn-27/artex/db"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestMain acquires a PostgreSQL advisory lock (7337741002) for the entire
// server test suite so cross-package DELETE cleanup races with db/agent
// packages are avoided when running `go test ./...`.
func TestMain(m *testing.M) {
	// server.New starts the realtime notifier's background delivery loop
	// (notifyTick) unless this env var is set. The notify integration tests
	// drive stepRealtime/stepDigest directly (see newNotifyFixture) and only
	// that fixture disabled the loop per-test. Other tests construct a server
	// with a live context.Background() that is never cancelled, so their
	// notifier goroutine leaks and keeps ticking for the rest of the binary;
	// when it fires inside a later test's window it claims that test's
	// deliveries out of band and corrupts the exact per-delivery attempt
	// accounting. That is what made TestNotifyDeliveriesHistoryAndRetry flake
	// intermittently ("重试耗尽后应为 failed，得到 pending"). No test asserts on the
	// background loop itself, so disable it suite-wide for determinism; the
	// loop's dispatch is covered through direct stepRealtime/stepDigest calls.
	os.Setenv(notifyBackgroundDisabledEnv, "1")
	// The server suite verifies the Korean localization of user-facing output,
	// so pin the default output language to Korean for the whole test binary.
	// Production defaults to Brazilian Portuguese (config.DefaultLanguage); individual tests
	// that need another language set it explicitly (t.Setenv / the settings table).
	os.Setenv("ARTEX_LANG", "ko")

	liveDSN, _, liveErr := db.DSN()
	testDSN := os.Getenv("ARTEX_TEST_PG_DSN")
	if testDSN == "" {
		if liveErr == nil {
			fmt.Fprintln(os.Stderr, "testes do servidor recusados: configure ARTEX_TEST_PG_DSN com outro banco; ARTEX_PG_DSN é o banco da aplicação")
			os.Exit(2)
		}
		os.Exit(m.Run())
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
		os.Exit(m.Run())
	}
	defer conn.Close()
	if _, err := conn.Exec(`SELECT pg_advisory_lock(7337741002)`); err != nil {
		os.Exit(m.Run())
	}
	defer conn.Exec(`SELECT pg_advisory_unlock(7337741002)`) //nolint:errcheck
	os.Exit(m.Run())
}
