package server

import (
	"testing"
	"unicode"
)

func TestPortugueseErrorCatalogCoversLegacyMessages(t *testing.T) {
	for source := range errCatalog {
		translated, ok := ptErrCatalog[source]
		if !ok || translated == "" {
			t.Errorf("mensagem sem tradução: %q", source)
			continue
		}
		for _, r := range translated {
			if unicode.Is(unicode.Hangul, r) || unicode.Is(unicode.Han, r) {
				t.Errorf("texto asiático na tradução de %q", source)
				break
			}
		}
	}
}
