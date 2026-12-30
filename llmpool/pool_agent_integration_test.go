package llmpool_test

// Integration tests between the agent provider (which carries the LLM
// idle-timeout instrumentation) and the llmpool failover logic. They live in
// the EXTERNAL llmpool_test package on purpose: they import the agent package,
// and agent imports llmpool, so an internal (package llmpool) test importing
// agent would close an import cycle in the test build. The provider/registry
// fixtures below are small copies of the ones in pool_test.go, kept here so
// this external package needs nothing unexported from llmpool.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Autumn-27/norma/llm"
	"github.com/BaaRai/NeuroArtex/agent"
	"github.com/BaaRai/NeuroArtex/llmpool"
)

// --- fixtures copied from pool_test.go (see note above) ---

type fakeProv struct {
	name   string
	calls  int
	events [][]llm.StreamEvent // events emitted before the error, per call
	errs   []error             // error to end each call with (nil = clean finish)
}

// at returns script entry n, repeating the last one once the script runs out, so
// a provider defined as "always succeeds" / "always 402" keeps behaving that way
// across repeated calls.
func at[T any](s []T, n int) (T, bool) {
	var zero T
	if len(s) == 0 {
		return zero, false
	}
	if n >= len(s) {
		n = len(s) - 1
	}
	return s[n], true
}

func (f *fakeProv) Stream(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	n := f.calls
	f.calls++
	return func(yield func(llm.StreamEvent, error) bool) {
		if evs, ok := at(f.events, n); ok {
			for _, e := range evs {
				if !yield(e, nil) {
					return
				}
			}
		}
		err, _ := at(f.errs, n)
		if err != nil {
			yield(llm.StreamEvent{}, err)
			return
		}
		yield(llm.StreamEvent{Type: llm.SEMessageStop}, nil)
	}
}

func (f *fakeProv) Complete(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	acc := llm.NewAccumulator()
	for ev, err := range f.Stream(ctx, req) {
		if err != nil {
			return llm.Message{}, "", llm.Usage{}, err
		}
		acc.Add(ev)
	}
	return acc.Message(), acc.StopReason, acc.Usage, nil
}

// ok builds a provider that always succeeds with one text delta.
func okProv(name, text string) *fakeProv {
	return &fakeProv{name: name, events: [][]llm.StreamEvent{{{Type: llm.SETextDelta, Text: text}}}}
}

// failProv builds a provider that fails immediately (before any event) with status.
func failProv(name string, status int) *fakeProv {
	return &fakeProv{name: name, errs: []error{fmt.Errorf("anthropic: status %d: nope", status)}}
}

func member(id int64, name string, rank int, p llm.Provider) *llmpool.Member {
	return &llmpool.Member{ID: id, Name: name, Model: "m" + name, Rank: rank, Prov: p}
}

// drain consumes a stream, returning the concatenated text and terminal error.
func drain(seq iter.Seq2[llm.StreamEvent, error]) (string, error) {
	var sb strings.Builder
	for ev, err := range seq {
		if err != nil {
			return sb.String(), err
		}
		if ev.Type == llm.SETextDelta {
			sb.WriteString(ev.Text)
		}
	}
	return sb.String(), nil
}

// --- transport fixtures + integration test (moved from pool_test.go) ---

type poolRoundTripperFunc func(*http.Request) (*http.Response, error)

func (f poolRoundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type poolEOFOnCancelBody struct {
	ctx       context.Context
	prefix    []byte
	prefixOut bool
	onBlock   func()
	once      sync.Once
}

func (b *poolEOFOnCancelBody) Read(p []byte) (int, error) {
	if !b.prefixOut && len(b.prefix) > 0 {
		b.prefixOut = true
		return copy(p, b.prefix), nil
	}
	if b.onBlock != nil {
		b.once.Do(b.onBlock)
	}
	<-b.ctx.Done()
	return 0, io.EOF
}

func (b *poolEOFOnCancelBody) Close() error { return nil }

type poolScriptedRead struct {
	data []byte
	err  error
}

type poolScriptedBody struct {
	reads []poolScriptedRead
	idx   int
}

func (b *poolScriptedBody) Read(p []byte) (int, error) {
	if b.idx >= len(b.reads) {
		return 0, io.EOF
	}
	r := b.reads[b.idx]
	b.idx++
	return copy(p, r.data), r.err
}

func (b *poolScriptedBody) Close() error { return nil }

func newPoolCustomTransportProvider(t *testing.T, rt http.RoundTripper) llm.Provider {
	t.Helper()
	cfg := agent.ConfigFrom("openai", "gpt-4o", "http://llm.example.invalid/v1", "synthetic-key", "")
	cfg.Retry.ConnectAttempts = -1
	cfg.HTTPTransport = rt
	prov, err := cfg.NewProvider()
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	return prov
}

func TestLLMPoolCustomRoundTripperEOFHandling(t *testing.T) {
	const ssePartial = "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"partial\"}}]}\n\n"
	const sseOK = "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"ok\"}}]}\n\n" +
		"data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"

	t.Run("idle timeout returning io.EOF records failure and preserves prior failure", func(t *testing.T) {
		t.Setenv("ARTEX_LLM_RESPONSE_HEADER_TIMEOUT", "5s")
		t.Setenv("ARTEX_LLM_STREAM_IDLE_TIMEOUT", "80ms")

		t.Run("before first content fails over and increments failures", func(t *testing.T) {
			provA := newPoolCustomTransportProvider(t, poolRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
					Body:       &poolEOFOnCancelBody{ctx: req.Context()},
					Request:    req,
				}, nil
			}))
			b := okProv("b", "fallback")
			reg := llmpool.NewRegistry(nil, nil)
			reg.Trip(1, "prior transient error", false)

			p := llmpool.New([]*llmpool.Member{member(1, "a", 10, provA), member(2, "b", 5, b)}, reg)
			got, err := drain(p.Stream(context.Background(), llm.CompletionRequest{
				Messages: []llm.Message{llm.UserText("ping")},
			}))
			if err != nil {
				t.Fatalf("expected failover to succeed, got %v", err)
			}
			if got != "fallback" || b.calls != 1 {
				t.Fatalf("got=%q b.calls=%d, want fallback / 1", got, b.calls)
			}
			if st := reg.Get(1); st.Fails != 2 || st.Trips != 0 {
				t.Fatalf("profile 1 state = %+v, want Fails=2 Trips=0", st)
			}
		})

		t.Run("single member returns idle timeout error and records failure", func(t *testing.T) {
			provA := newPoolCustomTransportProvider(t, poolRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
					Body:       &poolEOFOnCancelBody{ctx: req.Context()},
					Request:    req,
				}, nil
			}))
			reg := llmpool.NewRegistry(nil, nil)
			reg.Trip(1, "prior transient error", false)

			p := llmpool.New([]*llmpool.Member{member(1, "a", 10, provA)}, reg)
			_, err := drain(p.Stream(context.Background(), llm.CompletionRequest{
				Messages: []llm.Message{llm.UserText("ping")},
			}))
			if !errors.Is(err, llmpool.ErrExhausted) || !errors.Is(err, agent.ErrLLMStreamIdleTimeout) {
				t.Fatalf("err = %v, want ErrExhausted wrapping %v", err, agent.ErrLLMStreamIdleTimeout)
			}
			if st := reg.Get(1); st.Fails != 2 || st.Trips != 0 {
				t.Fatalf("profile 1 state = %+v, want Fails=2 Trips=0", st)
			}
		})

		t.Run("mid-stream stall returns error and does not clear prior failure", func(t *testing.T) {
			provA := newPoolCustomTransportProvider(t, poolRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
					Body: &poolEOFOnCancelBody{
						ctx:    req.Context(),
						prefix: []byte(ssePartial),
					},
					Request: req,
				}, nil
			}))
			b := okProv("b", "fallback")
			reg := llmpool.NewRegistry(nil, nil)
			reg.Trip(1, "prior transient error", false)

			p := llmpool.New([]*llmpool.Member{member(1, "a", 10, provA), member(2, "b", 5, b)}, reg)
			got, err := drain(p.Stream(context.Background(), llm.CompletionRequest{
				Messages: []llm.Message{llm.UserText("ping")},
			}))
			if got != "partial" {
				t.Fatalf("got = %q, want partial", got)
			}
			if !errors.Is(err, agent.ErrLLMStreamIdleTimeout) {
				t.Fatalf("err = %v, want ErrLLMStreamIdleTimeout", err)
			}
			if b.calls != 0 {
				t.Fatalf("mid-stream stall must not fail over: b.calls=%d", b.calls)
			}
			if st := reg.Get(1); st.Fails != 1 || st.LastError != "prior transient error" {
				t.Fatalf("profile 1 state = %+v, want prior failure preserved", st)
			}
		})
	})

	t.Run("parent cancel returning io.EOF preserves prior failure and does not blame profile", func(t *testing.T) {
		t.Setenv("ARTEX_LLM_RESPONSE_HEADER_TIMEOUT", "5s")
		t.Setenv("ARTEX_LLM_STREAM_IDLE_TIMEOUT", "5s")

		blocking := make(chan struct{})
		provA := newPoolCustomTransportProvider(t, poolRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
				Body: &poolEOFOnCancelBody{
					ctx:     req.Context(),
					onBlock: func() { close(blocking) },
				},
				Request: req,
			}, nil
		}))
		b := okProv("b", "fallback")
		reg := llmpool.NewRegistry(nil, nil)
		reg.Trip(1, "prior transient error", false)

		p := llmpool.New([]*llmpool.Member{member(1, "a", 10, provA), member(2, "b", 5, b)}, reg)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			<-blocking
			cancel()
		}()

		_, err := drain(p.Stream(ctx, llm.CompletionRequest{
			Messages: []llm.Message{llm.UserText("ping")},
		}))
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if errors.Is(err, agent.ErrLLMStreamIdleTimeout) {
			t.Fatalf("err = %v, must not be idle timeout", err)
		}
		if b.calls != 0 {
			t.Fatalf("caller cancel must not fail over: b.calls=%d", b.calls)
		}
		if st := reg.Get(1); st.Fails != 1 || st.Trips != 0 || st.LastError != "prior transient error" {
			t.Fatalf("profile 1 state = %+v, want prior failure neither cleared nor incremented", st)
		}
	})

	t.Run("normal EOF controls succeed and clear prior failure", func(t *testing.T) {
		t.Setenv("ARTEX_LLM_RESPONSE_HEADER_TIMEOUT", "5s")
		t.Setenv("ARTEX_LLM_STREAM_IDLE_TIMEOUT", "5s")

		for _, tc := range []struct {
			name  string
			reads []poolScriptedRead
		}{
			{
				name:  "n > 0 with io.EOF",
				reads: []poolScriptedRead{{data: []byte(sseOK), err: io.EOF}},
			},
			{
				name: "0 with io.EOF",
				reads: []poolScriptedRead{
					{data: []byte(sseOK), err: nil},
					{data: nil, err: io.EOF},
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				provA := newPoolCustomTransportProvider(t, poolRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
						Body:       &poolScriptedBody{reads: tc.reads},
						Request:    req,
					}, nil
				}))
				b := okProv("b", "fallback")
				reg := llmpool.NewRegistry(nil, nil)
				reg.Trip(1, "prior transient error", false)

				p := llmpool.New([]*llmpool.Member{member(1, "a", 10, provA), member(2, "b", 5, b)}, reg)
				got, err := drain(p.Stream(context.Background(), llm.CompletionRequest{
					Messages: []llm.Message{llm.UserText("ping")},
				}))
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got != "ok" || b.calls != 0 {
					t.Fatalf("got=%q b.calls=%d, want ok / 0", got, b.calls)
				}
				if st := reg.Get(1); st.Fails != 0 || st.Trips != 0 {
					t.Fatalf("profile 1 state = %+v, want cleared after normal EOF success", st)
				}
			})
		}
	})
}
