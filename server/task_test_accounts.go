package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/BaaRai/NeuroArtex/db"
)

type taskTestAccountReq struct {
	Slot         string `json:"slot"`
	Mode         string `json:"mode"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	RoleName     string `json:"role_name"`
	Organization string `json:"organization"`
}

func (s *Server) testAccountAEAD() (cipher.AEAD, error) {
	if len(s.jwtKey) < 32 {
		return nil, errors.New("chave local insuficiente para cifrar contas de teste")
	}
	mac := hmac.New(sha256.New, s.jwtKey)
	_, _ = mac.Write([]byte("ARTEX task test accounts v1"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (s *Server) encryptTaskTestAccounts(raw []taskTestAccountReq) ([]db.TaskTestAccountInput, error) {
	if len(raw) > 2 {
		return nil, errors.New("informe no máximo as contas A e B")
	}
	if len(raw) == 0 {
		return nil, nil
	}
	aead, err := s.testAccountAEAD()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]db.TaskTestAccountInput, 0, len(raw))
	for _, account := range raw {
		account.Username = strings.TrimSpace(account.Username)
		if (account.Slot != "A" && account.Slot != "B") || seen[account.Slot] {
			return nil, errors.New("identificador de conta inválido")
		}
		if account.Mode != "existing" && account.Mode != "create" {
			return nil, fmt.Errorf("modo inválido para a conta %s", account.Slot)
		}
		if account.Username == "" || len(account.Username) > 254 || len(account.RoleName) > 100 || len(account.Organization) > 100 || len(account.Password) > 1024 {
			return nil, fmt.Errorf("dados inválidos para a conta %s", account.Slot)
		}
		if account.Password == "" && account.Mode == "existing" {
			return nil, fmt.Errorf("informe a senha da conta %s", account.Slot)
		}
		if account.Password == "" {
			random := make([]byte, 32)
			if _, err := rand.Read(random); err != nil {
				return nil, err
			}
			account.Password = base64.RawURLEncoding.EncodeToString(random)
		}
		nonce := make([]byte, aead.NonceSize())
		if _, err := rand.Read(nonce); err != nil {
			return nil, err
		}
		ciphertext := append(nonce, aead.Seal(nil, nonce, []byte(account.Password), []byte(account.Slot))...)
		out = append(out, db.TaskTestAccountInput{Slot: account.Slot, Mode: account.Mode, Username: account.Username,
			PasswordCipher: ciphertext, RoleName: strings.TrimSpace(account.RoleName), Organization: strings.TrimSpace(account.Organization)})
		seen[account.Slot] = true
	}
	return out, nil
}

func (s *Server) decryptTaskTestAccount(account db.TaskTestAccount) (string, error) {
	aead, err := s.testAccountAEAD()
	if err != nil {
		return "", err
	}
	if len(account.PasswordCipher) < aead.NonceSize() {
		return "", errors.New("senha cifrada inválida")
	}
	nonce := account.PasswordCipher[:aead.NonceSize()]
	plain, err := aead.Open(nil, nonce, account.PasswordCipher[aead.NonceSize():], []byte(account.Slot))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
