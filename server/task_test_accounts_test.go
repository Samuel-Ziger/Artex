package server

import (
	"bytes"
	"net/url"
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestOptionalTaskTestAccountsAreEncrypted(t *testing.T) {
	s := &Server{jwtKey: bytes.Repeat([]byte("k"), 32)}
	accounts, err := s.encryptTaskTestAccounts(nil)
	if err != nil || len(accounts) != 0 {
		t.Fatalf("contas opcionais: %v, %d", err, len(accounts))
	}
	accounts, err = s.encryptTaskTestAccounts([]taskTestAccountReq{{Slot: "A", Mode: "existing", Username: "a@example.test", Password: "secret-A"}, {Slot: "B", Mode: "create", Username: "b@example.test"}})
	if err != nil || len(accounts) != 2 {
		t.Fatalf("contas: %v, %d", err, len(accounts))
	}
	for i, account := range accounts {
		if bytes.Contains(account.PasswordCipher, []byte("secret-A")) {
			t.Fatal("senha em claro")
		}
		password, err := s.decryptTaskTestAccount(db.TaskTestAccount{TaskTestAccountInput: account})
		if err != nil || password == "" {
			t.Fatalf("conta %d: %v", i, err)
		}
		if i == 0 && password != "secret-A" {
			t.Fatal("senha alterada")
		}
		if i == 1 && len(password) < 32 {
			t.Fatal("senha gerada muito curta")
		}
	}
	if _, err := s.encryptTaskTestAccounts([]taskTestAccountReq{{Slot: "A", Mode: "existing", Username: "a@example.test"}}); err == nil {
		t.Fatal("aceitou conta existente sem senha")
	}
}

func TestTaskAccountHostRequiresAllowAndHonorsBlock(t *testing.T) {
	parse := func(raw string) *url.URL {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	rules := []db.AssetInterceptRule{{Enabled: true, Action: "allow", Kind: "domain_suffix", Pattern: "example.test"}, {Enabled: true, Action: "block", Kind: "exact_domain", Pattern: "admin.example.test"}}
	for raw, want := range map[string]bool{
		"https://app.example.test/login":   true,
		"https://admin.example.test/login": false,
		"https://example.test/login":       false,
		"https://fakeexample.test/login":   false,
	} {
		if got := taskAccountHostAllowed(parse(raw), rules); got != want {
			t.Errorf("%s: %v, want %v", raw, got, want)
		}
	}
	if taskAccountHostAllowed(parse("https://app.example.test"), nil) {
		t.Fatal("escopo sem allow foi aceito")
	}
}
