package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestInterpretacaoSoEnviaTrechoDepoisDoAceite(t *testing.T) {
	const passage = "A chuva passava pelas janelas."
	for _, test := range []struct {
		state string
		err   error
	}{
		{"aceite_ia", errInterpretConsent},
		{"indisponivel", errInterpretUnavailable},
		{"disponivel", nil},
	} {
		t.Run(test.state, func(t *testing.T) {
			posted := make(chan struct{}, 1)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				body, err := io.ReadAll(req.Body)
				if err != nil || req.URL.Path != "/leitura/interpretacao" {
					t.Errorf("requisição inesperada: %s, %v", req.URL.Path, err)
				}
				response := map[string]any{"hora_servidor": time.Now().UTC()}
				switch req.Method {
				case http.MethodGet:
					if len(body) != 0 || req.URL.RawQuery != "" {
						t.Error("a consulta de disponibilidade precisa ficar sem o trecho")
					}
					response["situacao"] = test.state
				case http.MethodPost:
					posted <- struct{}{}
					if test.err != nil || !strings.Contains(string(body), passage) {
						t.Error("o texto só pode seguir depois da autorização do serviço")
					}
					response["situacao"] = "ok"
					response["explicacao"] = "Estava chovendo."
				default:
					t.Errorf("método inesperado: %s", req.Method)
				}
				_ = json.NewEncoder(w).Encode(response)
			}))
			defer server.Close()
			api, err := newDeviceAPI(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			api.client.Transport = server.Client().Transport
			explanation, err := api.interpretSelection(context.Background(), strings.Repeat("A", 43), passage, "pt")
			if !errors.Is(err, test.err) {
				t.Fatalf("interpretação: %v, esperado %v", err, test.err)
			}
			if test.err == nil && (len(posted) != 1 || explanation != "Estava chovendo.") {
				t.Fatal("após o aceite, a explicação precisa ficar disponível")
			}
			if test.err != nil && len(posted) != 0 {
				t.Fatal("o texto foi enviado sem autorização")
			}
		})
	}
}
