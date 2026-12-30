package server

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/BaaRai/NeuroArtex/agent"
	"github.com/BaaRai/NeuroArtex/db"
)

func (s *Server) parallelProfileForAgent(key string) int64 {
	if s.m.pg == nil {
		return 0
	}
	a, err := s.m.pg.GetAgentByKey(key)
	if err != nil || a == nil || a.Role != "assistant" || a.LLMProfileID == nil {
		return 0
	}
	routes, err := s.m.pg.GetAgentLLMRoutes(key)
	if err != nil || routes.ParallelID == nil || *routes.ParallelID == *a.LLMProfileID {
		return 0
	}
	return *routes.ParallelID
}

func shortParallelResult(s string) string {
	if len(s) > 10000 {
		return s[:10000] + "…"
	}
	return s
}

func (s *Server) runParallelConversation(ctx context.Context, c *db.Conversation, primary *agent.ChatAgent, secondaryID int64, sessionID, msg string, maxTurns int, maxDuration time.Duration, webSearch bool, emit func(db.Activity)) error {
	prov, cfg, ok := s.providerForProfile(secondaryID)
	if !ok {
		return fmt.Errorf("segunda LLM indisponível")
	}
	secondary := s.newChatAgent(prov, cfg)
	type branch struct {
		name, text string
		err        error
	}
	out := make([]branch, 2)
	out[0].name = "principal"
	out[1].name = "segunda"
	var wg sync.WaitGroup
	for i, ca := range []*agent.ChatAgent{primary, secondary} {
		wg.Add(1)
		go func(index int, runner *agent.ChatAgent) {
			defer wg.Done()
			branchMsg := msg + "\n\n[Execução paralela: use sessão e objetos de teste exclusivos deste ramo; identifique suas ações e evidências. Não altere os objetos do outro ramo.]"
			branchEmit := func(rec db.Activity) { rec.Worker = c.AgentKey + " · " + out[index].name; emit(rec) }
			out[index].text, out[index].err = runner.Chat(ctx, c.AgentKey, sessionID+fmt.Sprintf("-llm%d", index+1), branchMsg, maxTurns, maxDuration, webSearch, branchEmit)
		}(i, ca)
	}
	wg.Wait()
	var body strings.Builder
	for _, v := range out {
		fmt.Fprintf(&body, "\n[%s]\n%s\n", v.name, shortParallelResult(v.text))
		if v.err != nil {
			fmt.Fprintf(&body, "Erro: %v\n", v.err)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if out[0].err != nil || out[1].err != nil {
		_, _ = s.m.pg.AppendConvActivity(c.ID, db.Activity{Worker: c.AgentKey + " · comparação", Kind: "text", IsError: true, Summary: "Uma das LLMs não concluiu; comparação parcial", Detail: body.String()})
		if out[0].err != nil {
			return out[0].err
		}
		return out[1].err
	}
	compareCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	comparison, err := streamCollectText(compareCtx, prov, "Compare duas análises independentes de uma tarefa autorizada. Aponte concordâncias, diferenças e lacunas. Não invente evidências nem execute ferramentas. Se houver discordância, marque a conclusão como pendente de validação. Responda em português do Brasil.", body.String(), 4096)
	if err != nil {
		comparison = "Comparação automática indisponível: " + err.Error() + "\n" + body.String()
	}
	_, _ = s.m.pg.AppendConvActivity(c.ID, db.Activity{Worker: c.AgentKey + " · comparação", Kind: "text", Summary: firstLine(comparison, 200), Detail: comparison})
	return nil
}
