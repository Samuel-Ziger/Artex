package db

import "testing"

func TestNormalizeTaskRequiredHeaders(t *testing.T) {
	headers, err := NormalizeTaskRequiredHeaders([]TaskRequiredHeader{{Name: "x-correlation-id", Value: "bc-ziger"}})
	if err != nil || len(headers) != 1 || headers[0].Name != "X-Correlation-Id" || headers[0].Value != "bc-ziger" {
		t.Fatalf("normalização: headers=%+v err=%v", headers, err)
	}
	for _, tc := range []struct {
		name string
		list []TaskRequiredHeader
	}{
		{"host", []TaskRequiredHeader{{Name: "Host", Value: "example.test"}}},
		{"quebra de linha", []TaskRequiredHeader{{Name: "X-Correlation-Id", Value: "bc-ziger\r\nX-Evil: 1"}}},
		{"duplicado", []TaskRequiredHeader{{Name: "x-test", Value: "1"}, {Name: "X-Test", Value: "2"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NormalizeTaskRequiredHeaders(tc.list); err == nil {
				t.Fatal("cabeçalho inválido aceito")
			}
		})
	}
}
