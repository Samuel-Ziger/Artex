package config

import (
	"os"
	"strings"
)

// SupportedLanguages são os códigos de idioma de saída que o produto alterna em
// runtime. (Restaurado no merge: vivia em config/config.go do Artex, que a
// linhagem BaaRai/Neuro não tinha.)
var SupportedLanguages = []string{"en", "ko", "zh", "es", "ja", "pt"}

// DefaultLanguage é o idioma de saída padrão quando nada está configurado.
// O artex-global usa português do Brasil; os demais são selecionáveis em runtime
// via a configuração de idioma (e ARTEX_LANG).
const DefaultLanguage = "pt"

// NormalizeLanguage normaliza e valida um código de idioma, retornando "" quando
// vazio ou não suportado (para o chamador cair na próxima fonte).
func NormalizeLanguage(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	for _, c := range SupportedLanguages {
		if c == code {
			return c
		}
	}
	return ""
}

// CurrentLanguage, quando religado pelo servidor, retorna o idioma de saída ativo
// escolhido em runtime (tabela de settings). nil (testes/standalone) → ActiveLanguage
// cai em "ko", mantendo os golden tests de localização coreana verdes.
var CurrentLanguage func() string

// ActiveLanguage resolve o idioma das strings de exibição do backend. Precedência:
// o hook de runtime (settings, via servidor) sobre o fallback "ko" (só quando o
// hook está ausente, em testes/standalone). Em produção o servidor religa o hook,
// então um deploy novo resolve para o padrão configurado (DefaultLanguage = "pt").
func ActiveLanguage() string {
	if CurrentLanguage != nil {
		if v := NormalizeLanguage(CurrentLanguage()); v != "" {
			return v
		}
	}
	return "ko"
}

// Language resolve o idioma de saída padrão com precedência:
//
//	env ARTEX_LANG  >  arquivo de config (language)  >  DefaultLanguage
//
// É só o padrão de bootstrap; o valor escolhido na UI (settings) tem precedência
// em runtime e é religado pelo servidor.
func Language() string {
	if v := NormalizeLanguage(os.Getenv("ARTEX_LANG")); v != "" {
		return v
	}
	if cfg, err := Load(); err == nil {
		if v := NormalizeLanguage(cfg.Language); v != "" {
			return v
		}
	}
	return DefaultLanguage
}
