package intercept

import "github.com/BaaRai/NeuroArtex/config"

// Tabela multilingue dos rotulos de acao do judge (allow/deny/ask), usada nas
// mensagens de veredito e seguindo o idioma de saida (config.ActiveLanguage).
// O ingles mantem a redacao descritiva da linhagem Neuro; os demais idiomas
// (incluindo pt) sao do Samuel. As chaves enum (allow/deny/ask) sao
// identificadores estaveis e nao se traduzem. Idioma ausente cai em "en".
var judgeActionLabels = map[string]map[string]string{
	"en": {"allow": "allow", "deny": "block", "ask": "escalated to manual approval"},
	"ko": {"allow": "허용", "deny": "차단", "ask": "확인 요청"},
	"zh": {"allow": "允许", "deny": "拦截", "ask": "询问"},
	"es": {"allow": "permitir", "deny": "bloquear", "ask": "preguntar"},
	"ja": {"allow": "許可", "deny": "ブロック", "ask": "確認"},
	"pt": {"allow": "permitir", "deny": "bloquear", "ask": "perguntar"},
}

func judgeActionLang() string {
	lang := config.ActiveLanguage()
	if _, ok := judgeActionLabels[lang]; ok {
		return lang
	}
	return "en"
}
