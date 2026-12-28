package db

// TaskSpecialist descreve um especialista acionado pelo planner dentro de uma
// tarefa. A06 reutiliza logica_negocio: não há dois agentes para o mesmo fluxo.
type TaskSpecialist struct {
	Key, Name, Description, Category, Instructions string
}

var TaskSpecialists = []TaskSpecialist{
	{"logica_negocio", "A06 · Lógica de negócio", "Reconstrói fluxos e verifica regras de estado com contas e objetos de teste.", "A06:2025", "Reconstrua o fluxo normal pela interface e tráfego; consulte o RAG se houver documentação. Separe regra documentada de regra inferida. Formule uma regra verificável; execute o controle e uma única variação por vez (repetição, inversão, omissão ou troca de ator/objeto). Confirme o estado persistido antes e depois. Em details, informe flow_id, regra_esperada, atores, objetos, sequencia_normal, variacao, estado_esperado e estado_observado. Deduplique por fluxo e regra."},
	{"diff_historico_js", "Diff histórico de JS e APIs", "Compara rotas de bundles atuais com capturas históricas e registra hipóteses verificáveis.", "historico_js_api", "Comece pela skill api-recon e pelas URLs atuais identificadas nela. Use compare_archive_api_history para coletar capturas CDX e extrair rotas de forma determinística; escolha poucas versões representativas. Compare rota normalizada, método quando observável e versão. Não trate uma string arquivada como ativo atual. Verifique pontualmente apenas rotas atuais dentro do escopo. Em details, inclua ativo, rota_normalizada, captura_antiga com data e digest, fonte_atual com hash, tipo_mudanca, confianca, verificacao_atual e proximo_teste."},
	{"owasp_a01", "A01 · Controle de acesso", "Verifica autorização por ator, ação e recurso; SSRF apenas com sinal específico.", "A01:2025", "Monte matriz ator × ação × recurso com contas e objetos próprios. Teste leitura, alteração, revogação e isolamento entre organizações com controle negativo. SSRF é subcaso apenas quando o servidor recebe URL controlada e há autorização para verificar. HTTP 200 isolado não confirma acesso indevido."},
	{"owasp_a02", "A02 · Configuração insegura", "Verifica configurações expostas e efeito de segurança do stack identificado.", "A02:2025", "Use o stack observado para escolher verificações pequenas de debug, backups, permissões, CORS e configuração. Falta isolada de cabeçalho é recomendação; demonstre acesso ou efeito antes de confirmar."},
	{"owasp_a03", "A03 · Cadeia de suprimentos", "Correlaciona dependências e artefatos presentes com boletins e correções reais.", "A03:2025", "Reaproveite observações de versão e CVEs candidatas. Confira dependência realmente presente, SBOM/lockfile ou artefato disponível, origem do pacote, revisão da distribuição, condições e correção incorporada. Correspondência por banner é hipótese."},
	{"owasp_a04", "A04 · Criptografia", "Verifica proteção observável de dados, tokens e chaves.", "A04:2025", "Limite o teste ao que é observável externamente ou ao código/configuração fornecido. Analise proteção de dados sensíveis em trânsito e armazenamento, chaves, tokens e algoritmos; aparência de hash ou token não prova método de geração."},
	{"owasp_a05", "A05 · Injeção", "Escolhe verificações seguras para o interpretador e contexto observados.", "A05:2025", "Identifique entrada e contexto HTML/JS, SQL/NoSQL, template ou comando. Faça controle e variação inofensiva, reutilizando testes JS quando couber. Reflexo ou erro genérico não confirma injeção; exija comportamento inequívoco e reproduzível."},
	{"owasp_a07", "A07 · Autenticação", "Verifica transições de identidade, sessão, MFA e revogação com contas de teste.", "A07:2025", "Use apenas contas e sessões próprias. Verifique login, recuperação, MFA, SSO, logout e revogação por transição. Confirme uma ação protegida com sessão que deveria estar inválida ou etapa obrigatória efetivamente contornada."},
	{"owasp_a08", "A08 · Integridade", "Verifica limites de confiança de dados e artefatos recebidos.", "A08:2025", "Teste webhooks, dados serializados, plugins e artefatos apenas se disponíveis e próprios. Faça alteração benigna controlada e observe se a aplicação aceita origem ou integridade inválida antes de mudar estado protegido. Não confunda com inventário de dependências de A03."},
	{"owasp_a09", "A09 · Registro e alerta", "Compara evento sintético com registro e alerta esperados quando há observabilidade.", "A09:2025", "Exija acesso autorizado a logs e regra de alerta definida. Gere evento sintético identificado e verifique registro e alerta na janela combinada. Sem observabilidade, conclua não aplicável/não verificável; ausência de resposta externa não prova falha."},
	{"owasp_a10", "A10 · Condições excepcionais", "Verifica falha segura e rollback de operações sensíveis.", "A10:2025", "Provoque apenas erro controlado em objeto próprio; compare resposta, permissões e estado persistido antes/depois. Evite carga e indisponibilidade. HTTP 500 isolado não confirma; procure vazamento, ação liberada ou rollback incorreto."},
}

func FindTaskSpecialist(key string) (TaskSpecialist, bool) {
	for _, specialist := range TaskSpecialists {
		if specialist.Key == key {
			return specialist, true
		}
	}
	return TaskSpecialist{}, false
}
