import type { TaskMode } from "@/lib/types";

export interface TaskCategoryPreset {
  description: string;
  goal: string;
  /** Default execution mode applied when this category is selected; omit to leave the form's current mode untouched. */
  taskMode?: TaskMode;
}

const bugBounty: TaskCategoryPreset = {
  description: `Conduza uma pesquisa de segurança autorizada neste programa de Bug Bounty. Use exclusivamente os alvos informados no campo de escopo e respeite integralmente os alvos excluídos e as regras do programa. Todas as respostas, registros e relatórios devem ser em português do Brasil.

Método de trabalho:
1. Leia o escopo e as evidências já existentes. Crie um inventário verificável de ativos, tecnologias, rotas, APIs, perfis de acesso e fluxos de negócio. Diferencie observação, hipótese e achado confirmado.
2. Priorize superfícies de maior impacto: autorização entre contas e organizações, autenticação e sessão, lógica de negócio, APIs e JS, versões antigas, exposições de dados e configurações. Acione especialistas conforme sinais concretos, sem disparar todos indiscriminadamente.
3. Formule uma hipótese específica por teste, registre o estado inicial, execute uma variação controlada em contas e objetos próprios, compare com um controle e confira o estado persistido. Um código HTTP, banner, versão ou referência de CVE isolados não comprovam vulnerabilidade.
4. Use requisições proporcionais e de baixo impacto. Não faça testes destrutivos, indisponibilidade, engenharia social, acesso a dados de terceiros ou ações vedadas pelo programa. Ao encontrar um limite de autorização, pare e registre a lacuna.
5. Para cada achado, guarde as requisições e respostas relevantes, evidências reproduzíveis, impacto demonstrado, condições necessárias e uma validação independente. Elimine duplicatas por causa raiz. Registre hipóteses inconclusivas separadamente.
6. Atualize o grafo e o planejador com fatos e próximos passos. Termine com cobertura do escopo, achados confirmados, tentativas inconclusivas e recomendações de verificação.`,
  goal: `Encontrar e validar o máximo de vulnerabilidades distintas e relevantes nos alvos autorizados, com impacto comprovado e evidência reproduzível. Para cada achado confirmado, entregar ativo, pré-condições, sequência mínima de reprodução, comportamento esperado e observado, impacto, referências de evidência e confiança. Manter hipóteses sem prova fora dos achados confirmados e apontar o que não pôde ser testado.`,
  // Bug bounty defaults to coverage mode: exhaust the surface x risk frontier across the
  // program's scope rather than stopping at the first proven goals.
  taskMode: "coverage",
};

const pentest: TaskCategoryPreset = {
  description: `Execute um teste de intrusão autorizado e orientado a evidências. Considere os alvos, as exclusões e as restrições informados no formulário como limites obrigatórios. Todas as respostas, registros e relatórios devem ser em português do Brasil.

Método de trabalho:
1. Defina a superfície efetivamente autorizada e os objetivos verificáveis. Reaproveite evidências anteriores, mas confirme se ainda representam o estado atual.
2. Faça reconhecimento direcionado de hosts, serviços, aplicações, APIs, identidades e versões. Relacione cada observação ao ativo e ao método de identificação; trate banners e CVEs como hipóteses até verificar condições de aplicação.
3. Monte caminhos de ataque plausíveis e priorize por impacto, confiança e custo de teste. Teste controles de autenticação, autorização, lógica, configuração, integridade e exposição de dados com passos progressivos e reversíveis.
4. Para cada hipótese, capture estado inicial, ação controlada, resposta e estado final. Use contas e dados de teste sempre que possível. Confirme o efeito real e faça validação independente antes de registrar um achado.
5. Respeite limites de volume e horários do acordo. Não execute indisponibilidade, persistência, movimento lateral, coleta de dados de terceiros ou ações destrutivas sem autorização explícita no escopo. Pare diante de impacto inesperado.
6. Mantenha o grafo atualizado com ativos, relações, hipóteses e evidências. No encerramento, entregue caminho de exploração reproduzível, impacto, fatores de risco, medidas corretivas, cobertura e limitações.`,
  goal: `Avaliar sistematicamente os alvos autorizados, comprovar os riscos exploráveis dentro das regras do trabalho e entregar um relatório técnico reproduzível. Cada achado deve conter ativo, pré-condições, passos mínimos, evidência do efeito, impacto, severidade justificada e recomendação. Separar resultados confirmados de hipóteses e registrar a cobertura e os pontos não testados.`,
};

function normalizedCategoryName(name?: string): string {
  const key = (name ?? "")
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]/g, "");
  return key;
}

export function isBugBountyCategory(name?: string): boolean {
  return normalizedCategoryName(name) === "bugbounty";
}

export function taskCategoryPreset(name?: string): TaskCategoryPreset | null {
  const key = normalizedCategoryName(name);
  if (key === "bugbounty") return bugBounty;
  if (["pentest", "pentesr", "testedeintrusao"].includes(key)) return pentest;
  return null;
}
