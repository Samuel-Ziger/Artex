package agent

import (
	"context"
	"errors"
	"iter"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

type compactionStreamProvider struct {
	completeCalled bool
}

func (p *compactionStreamProvider) Complete(context.Context, llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	p.completeCalled = true
	return llm.Message{}, "", llm.Usage{}, errors.New("resposta não streaming indisponível")
}

func (p *compactionStreamProvider) Stream(context.Context, llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(yield func(llm.StreamEvent, error) bool) {
		if !yield(llm.StreamEvent{Type: llm.SETextDelta, Text: "resumo "}, nil) {
			return
		}
		yield(llm.StreamEvent{Type: llm.SETextDelta, Text: "em português"}, nil)
	}
}

func TestCompactorUsesStreamingProvider(t *testing.T) {
	p := &compactionStreamProvider{}
	got, err := NewCompactor(p, "teste").compress(t.Context(), &coldGraph{}, block{}, nil)
	if err != nil || got != "resumo em português" || p.completeCalled {
		t.Fatalf("resumo=%q, erro=%v, completeCalled=%v", got, err, p.completeCalled)
	}
}
