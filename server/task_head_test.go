package server

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// trackingBody records whether Read was ever called and, if it is, yields a PII
// sentinel — so the test fails loudly both if the body is read at all and if any
// of its content reaches the tool result.
type trackingBody struct{ readCalled bool }

func (b *trackingBody) Read(p []byte) (int, error) {
	b.readCalled = true
	return copy(p, "SECRET-PII-CPF-12345678900"), io.EOF
}

func (b *trackingBody) Close() error { return nil }

// TestHeadOnlyResultNeverReadsOrReturnsBody locks in the whole point of the
// task_head tool: it proves the result builder never touches the response body and
// never emits anything outside the safe header allowlist, so LOCATE-NOT-EXTRACT is
// a structural property of the code, not just a prompt instruction.
func TestHeadOnlyResultNeverReadsOrReturnsBody(t *testing.T) {
	body := &trackingBody{}
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: body}
	resp.Header.Set("Content-Type", "application/pdf")
	resp.Header.Set("Content-Length", "2097152")
	resp.Header.Set("Last-Modified", "Wed, 21 Oct 2026 07:28:00 GMT")
	resp.Header.Set("Set-Cookie", "session=SECRET-SESSION") // sensitive: must not leak
	resp.Header.Set("Authorization", "Bearer SECRET-TOKEN") // sensitive: must not leak

	res, err := headOnlyResult(resp, 2)
	if err != nil {
		t.Fatal(err)
	}
	if body.readCalled {
		t.Fatal("response body was read: LOCATE-NOT-EXTRACT violated")
	}

	var text string
	for _, c := range res.Content {
		text += c.Text
	}
	if strings.Contains(text, "SECRET") {
		t.Fatalf("a secret leaked into the result: %s", text)
	}
	if !strings.Contains(text, "application/pdf") || !strings.Contains(text, "2097152") {
		t.Fatalf("expected safe headers (Content-Type/Content-Length) missing: %s", text)
	}
	if !strings.Contains(text, "Last-Modified") {
		t.Fatalf("expected Last-Modified header missing: %s", text)
	}
	lower := strings.ToLower(text)
	if strings.Contains(lower, "set-cookie") || strings.Contains(lower, "authorization") {
		t.Fatalf("a sensitive header leaked into the result: %s", text)
	}
}
