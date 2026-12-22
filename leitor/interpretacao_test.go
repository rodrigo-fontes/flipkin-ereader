package main

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
					var payload struct {
						Passage string `json:"trecho"`
						Consent bool   `json:"aceite_gemini_gratuito"`
					}
					if test.err != nil || json.Unmarshal(body, &payload) != nil || payload.Passage != passage || !payload.Consent {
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
			ctx, token := context.Background(), strings.Repeat("A", 43)
			route := selectionAIRoute(false)
			err = api.checkSelectionAI(ctx, route, token)
			var explanation string
			if err == nil {
				explanation, err = api.requestSelectionAI(ctx, route, token, passage, "pt")
			}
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

func TestAvisoDaInterpretacaoPodeSerCanceladoSemEnviarTrecho(t *testing.T) {
	r := readerForPositionTest(t)
	r.reading, r.settings = true, settingsHighlight
	device := pairedDevice{DeviceID: "K7MQ3TW4XA", Token: "fkd_" + strings.Repeat("A", 43)}
	statePath := filepath.Join(r.data, "pareamento.json")
	if err := storePairedDevice(statePath, device); err != nil {
		t.Fatal(err)
	}
	api, err := newDeviceAPI("https://reader.invalid")
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = translationTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet || req.Body != nil || req.URL.RawQuery != "" {
			t.Error("a verificação de disponibilidade não pode receber o trecho")
		}
		res := httptest.NewRecorder()
		_ = json.NewEncoder(res).Encode(map[string]any{"situacao": "disponivel", "hora_servidor": time.Now().UTC()})
		return res.Result(), nil
	})
	r.integrationSync = &integrationSync{api: api, device: device, statePath: statePath}
	r.network = &deviceNetwork{state: [2]int{1, 1}, connected: 1}
	r.highlightDraft.value = readingHighlight{Start: r.pages[0].start, End: anchor{r.pages[0].start.Chapter, 0, 2}}
	ctx := context.Background()
	if err := r.openInterpretation(ctx); err != nil {
		t.Fatal(err)
	}
	if !r.dictionary.confirmSelectionAI || r.dictionaryWork != nil {
		t.Fatal("o aceite fica disponível depois da consulta sem trecho")
	}
	if err := r.touchDictionary(ctx, footerArea.Min.Add(image.Pt(1, 1))); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsHighlight || r.dictionaryWork != nil {
		t.Fatal("cancelar deve voltar ao trecho sem enviar o texto")
	}
}
