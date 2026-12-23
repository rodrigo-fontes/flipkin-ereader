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
	"sync/atomic"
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
		{"cota", errInterpretQuota},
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

func TestAvisoDaInterpretacaoPodeSerCanceladoAntesDeConsultar(t *testing.T) {
	r := readerForPositionTest(t)
	r.reading, r.settings = true, settingsHighlight
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests.Add(1)
		response := map[string]any{"hora_servidor": time.Now().UTC(), "situacao": "disponivel"}
		if req.Method == http.MethodPost {
			response["situacao"], response["explicacao"] = "ok", "Explicação de teste"
		}
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	state := filepath.Join(t.TempDir(), "pareamento.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_0123456789abcdef", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	r.integrationSync = &integrationSync{api: api, device: device, statePath: state}
	r.network = &deviceNetwork{
		state: [2]int{1, 1}, connected: 1,
		read:       func(context.Context, networkRadio) (int, error) { return 1, nil },
		connection: func(context.Context) (bool, error) { return true, nil },
	}
	r.highlightDraft.value = readingHighlight{Start: r.pages[0].start, End: anchor{r.pages[0].start.Chapter, 0, 2}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.openInterpretation(ctx); err != nil {
		t.Fatal(err)
	}
	if !r.dictionary.confirmInterpretation || r.dictionaryWork != nil {
		t.Fatal("o primeiro toque deve mostrar o aviso sem começar uma consulta")
	}
	if err := r.touchDictionary(ctx, footerArea.Min.Add(image.Pt(1, 1))); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsHighlight || r.dictionaryWork != nil || requests.Load() != 0 {
		t.Fatal("cancelar deve voltar ao trecho sem enviar a consulta")
	}
	if err := r.openInterpretation(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.touchDictionary(ctx, confirmInterpretation.Min.Add(image.Pt(1, 1))); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-r.dictionaryWork:
		if result.err != nil || requests.Load() != 2 {
			t.Fatalf("confirmar deve consultar e enviar o trecho: %v, %d requisições", result.err, requests.Load())
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestAvisoDaInterpretacaoCabeAcimaDoBotao(t *testing.T) {
	r := readerForPositionTest(t)
	for _, language := range []string{"pt", "en", "es"} {
		r.labels = translations[language]
		lines := r.interpretationNoticeLines()
		lastBaseline := interpretationNoticeTop + (len(lines)-1)*interpretationNoticeStep
		if lastBaseline+r.style.detail.Metrics().Descent.Ceil()+12 >= confirmInterpretation.Min.Y {
			t.Errorf("aviso em %s ocupa %d linhas e encosta no botão", language, len(lines))
		}
		for _, row := range lines {
			if measure(r.style.detail, row.text) > right-margin {
				t.Errorf("linha do aviso em %s ultrapassa a margem: %q", language, row.text)
			}
		}
	}
}
