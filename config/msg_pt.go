package config

// Traduções brasileiras das mensagens de configuração e do console.
var cfgCatalogPt = map[string]string{
	"데이터베이스 설정을 찾을 수 없습니다: 환경 변수 ARTEX_PG_DSN 이 설정되어 있지 않고, 설정 파일 %s 에도 database (dsn 또는 host/user/dbname) 설정이 없습니다. 설정 파일을 만들거나 환경 변수를 설정한 뒤 다시 시도하세요": "configuração do banco de dados não encontrada: a variável de ambiente ARTEX_PG_DSN não está definida, e o arquivo de configuração %s não contém o campo database (dsn ou host/user/dbname). Crie um arquivo de configuração ou defina a variável de ambiente e tente novamente",
	"설정 파일 %s (database 필드)":  "arquivo de configuração %s (campos do banco de dados)",
	"설정 파일 %s (database.dsn)": "arquivo de configuração %s (database.dsn)",
	"환경 변수 ARTEX_PG_DSN":      "variável de ambiente ARTEX_PG_DSN",
}

var logCatalogPt = map[string]string{
	"[auth] %s 가 %d바이트를 넘어 무시합니다. 설정 토큰 방식으로 초기화하세요": "[auth] ignorando %s porque excede %d bytes; inicialize usando o token de configuração",
	"[auth] %s 가 %d자 미만이라 무시합니다. 설정 토큰 방식으로 초기화하세요":  "[auth] ignorando %s porque tem menos de %d caracteres; inicialize usando o token de configuração",
	"[auth] %s 저장 실패: %v":    "[auth] falha ao armazenar %s: %v",
	"[auth] %s 해시 생성 실패: %v": "[auth] falha ao gerar o hash de %s: %v",
	"[auth] JWT 키를 %s 에서 %s 로 이전(탐색 가능한 워크스페이스 밖으로 이동)": "[auth] chave JWT movida de %s para %s (para fora do espaço de trabalho localizável)",
	"[auth] 경고: 관리자 비밀번호가 아직 설정되지 않았는데 서버가 %q 에 바인딩되어 다른 호스트에서도 접속할 수 있습니다. 설정 토큰 없이는 초기화할 수 없지만, 초기 설정을 마칠 때까지 이 포트를 외부 네트워크에 노출하지 마십시오(기본값 127.0.0.1:8787)": "[auth] aviso: a senha de administrador ainda não foi definida e o servidor está vinculado a %q, portanto, outros hosts podem se conectar. A inicialização ainda exige o token de configuração, mas não exponha esta porta a redes externas até que a configuração inicial seja concluída (padrão 127.0.0.1:8787)",
	"[auth] 관리자 비밀번호가 아직 설정되지 않았습니다. 설정 토큰: %s":                         "[auth] a senha de administrador ainda não foi definida. Token de configuração: %s",
	"[auth] 관리자 비밀번호가 아직 설정되지 않았습니다. 설정 토큰은 환경 변수 %s 값입니다(로그에 출력하지 않음)": "[auth] a senha de administrador ainda não foi definida. O token de configuração é o valor da variável de ambiente %s (não impresso no log)",
	"[auth] 관리자 비밀번호를 변경했습니다. 기존 세션은 모두 무효화됩니다 (client=%s)":             "[auth] senha de administrador alterada; todas as sessões existentes foram invalidadas (cliente=%s)",
	"[auth] 관리자 비밀번호를 초기화했습니다 (client=%s)":                              "[auth] senha de administrador inicializada (cliente=%s)",
	"[auth] 로그인 실패 (client=%s)":                  "[auth] falha no login (cliente=%s)",
	"[auth] 비밀번호 변경 거부: 현재 비밀번호 불일치 (client=%s)": "[auth] alteração de senha rejeitada: a senha atual não corresponde (cliente=%s)",
	"[auth] 비밀번호 상태를 읽지 못해 첫 실행 초기화를 건너뜁니다: %v":  "[auth] não foi possível ler o estado da senha; ignorando a inicialização da primeira execução: %v",
	"[auth] 새 JWT 키를 %s 에 기록":                    "[auth] nova chave JWT gravada em %s",
	"[auth] 설정 토큰 생성 실패: %v":                     "[auth] falha ao gerar o token de configuração: %v",
	"[auth] 첫 화면(/setup)의 \"설정 토큰\" 칸에 위 값을 입력하거나 POST /api/auth/init 본문의 setup_token 으로 보내십시오. 이 토큰은 네트워크로 전달되지 않으며 이 콘솔 로그에서만 확인할 수 있습니다": "[auth] insira o valor acima no campo \"Token de configuração\" da primeira tela (/setup) ou envie-o como setup_token no corpo de POST /api/auth/init. Este token nunca é enviado pela rede e só fica visível neste log do console",
	"[auth] 초기 설정 거부: 설정 토큰 불일치 (client=%s)":               "[auth] configuração inicial rejeitada: o token de configuração não corresponde (cliente=%s)",
	"[auth] 환경 변수 %s 로 관리자 비밀번호를 초기화했습니다(사용자 이름 ARTEX)":    "[auth] senha de administrador inicializada a partir da variável de ambiente %s (nome de usuário ARTEX)",
	"[config] skill 디렉터리: %s":                              "[config] diretório de habilidades: %s",
	"[config] 설정 파일: %s":                                   "[config] arquivo de configuração: %s",
	"[config] 설정 파일: %s (파일 없음 · 환경 변수 ARTEX_PG_DSN 만 사용)": "[config] arquivo de configuração: %s (não encontrado · usando apenas a variável de ambiente ARTEX_PG_DSN)",
	"[custom-tool] python 인터프리터 자동 감지: %s":                 "[custom-tool] interpretador Python detectado automaticamente: %s",
	"[mcp] %s 에서 도구 %d개를 발견해 캐시했습니다":                       "[mcp] de %s, %d ferramenta(s) descoberta(s) e armazenada(s) em cache",
	"[mcp] browser MCP 캡처 프록시 설정 제거":                       "[mcp] configuração do proxy de captura do navegador MCP removida",
	"[mcp] browser MCP 캡처 프록시 연결: %s (CA %s)":              "[mcp] proxy de captura do MCP do navegador conectado: %s (CA %s)",
	"[mcp] 시작 시 %s 자동 발견에 실패했습니다: %v":                      "[mcp] falha na descoberta automática de %s na inicialização: %v",
	"[mcp] 시작 시 자동 발견: 목록을 읽지 못했습니다: %v":                   "[mcp] falha ao ler a lista durante a descoberta automática na inicialização: %v",
	"[notify] 백그라운드 알림 전송 루프가 %s 로 꺼졌습니다(테스트 전용) — 취약점 IM 알림이 전송되지 않습니다": "[notify] ciclo de notificações em segundo plano desativado por meio de %s (somente para testes) — alertas de vulnerabilidade por mensagem instantânea não serão enviados",
	"[pg] 데이터베이스 설정 출처: %s":                                     "[pg] origem da configuração do banco de dados: %s",
	"[reporter] 「%s」 agent + finding 트리거 사전 구성":                 "[reporter] agente \"%s\" e gatilho de descoberta pré-configurados",
	"[tools] orchestration/platform 도구 스키마를 코드 기본값으로 새로고침(1회성)": "[tools] esquemas das ferramentas de orquestração/plataforma atualizados para os padrões do código (uma única vez)",
	"일시정지됨": "pausado",
	"재개됨":   "retomado",
}

func init() {
	for key, value := range cfgCatalogPt {
		if translations, ok := cfgCatalog[key]; ok {
			translations["pt"] = value
		}
	}
	for key, value := range logCatalogPt {
		if translations, ok := logCatalog[key]; ok {
			translations["pt"] = value
		}
	}
}
