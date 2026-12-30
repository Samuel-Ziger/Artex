package agent

import (
	"encoding/json"
	"testing"
	"unicode"
)

func TestBuiltinToolDescriptionsInPortuguese(t *testing.T) {
	check := func(label, value string) {
		for _, r := range value {
			if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hangul, r) {
				t.Errorf("%s contém texto asiático: %q", label, value)
				return
			}
		}
	}
	for _, seed := range BuiltinToolSeeds() {
		check(seed.Key, seed.Desc)
		data, err := json.Marshal(seed.Schema)
		if err != nil {
			t.Fatal(err)
		}
		check(seed.Key+"/schema", string(data))
	}
}
