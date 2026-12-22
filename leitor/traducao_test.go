package main

import (
	"context"
	"encoding/json"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type translationTransport func(*http.Request) (*http.Response, error)

func (f translationTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestTraducaoDaSelecaoExigeIdiomaEAceite(t *testing.T) {
	for _, state := range []string{"disponivel", "aceite_ia", "indisponivel", "rota_antiga"} {
		t.Run(state, func(t *testing.T) {
			r := readerForPositionTest(t)
			r.reading, r.settings = true, settingsHighlight
			start := r.pages[0].start
			sel := readingHighlight{Start: start, End: anchor{start.Chapter, 0, len("Um parágrafo.")}}
			r.highlightDraft.value = sel
			device := pairedDevice{DeviceID: "K7MQ3TW4XA", Token: "fkd_" + strings.Repeat("A", 43)}
			api, err := newDeviceAPI("https://reader.invalid")
			if err != nil {
				t.Fatal(err)
			}
			calls := make(chan string, 4)
			api.client.Transport = translationTransport(func(req *http.Request) (*http.Response, error) {
				calls <- req.Method
				if req.URL.Path != "/leitura/traducao" || req.URL.RawQuery != "" || req.Header.Get("Authorization") != "Bearer "+device.Token {
					t.Errorf("requisição inesperada: %s", req.URL)
				}
				res := httptest.NewRecorder()
				body := map[string]any{"hora_servidor": time.Now().UTC()}
				switch req.Method {
				case http.MethodGet:
					if req.Body != nil && req.Body != http.NoBody {
						data, _ := io.ReadAll(req.Body)
						if len(data) != 0 {
							t.Error("a disponibilidade não deve receber o trecho")
						}
					}
					body["situacao"] = state
					if state == "rota_antiga" {
						res.WriteHeader(http.StatusNotFound)
						body["erro"] = "nao_encontrado"
					}
				case http.MethodPost:
					var payload map[string]any
					if json.NewDecoder(req.Body).Decode(&payload) != nil || len(payload) != 4 ||
						payload["trecho"] != "Um parágrafo." || payload["idioma"] != "en" ||
						payload["finalidade"] != "traducao" || payload["aceite_gemini_gratuito"] != true {
						t.Errorf("pedido de tradução inválido: %v", payload)
					}
					body["situacao"], body["traducao"] = "ok", "One paragraph."
					body["explicacao"] = "Uma explicação."
				}
				_ = json.NewEncoder(res).Encode(body)
				return res.Result(), nil
			})
			statePath := filepath.Join(r.data, "pareamento.json")
			if err := storePairedDevice(statePath, device); err != nil {
				t.Fatal(err)
			}
			r.integrationSync = &integrationSync{api: api, device: device, statePath: statePath}
			r.network = &deviceNetwork{
				state: [2]int{1, 1}, connected: 1,
				read:       func(context.Context, networkRadio) (int, error) { return 1, nil },
				connection: func(context.Context) (bool, error) { return true, nil },
			}
			ctx := context.Background()
			tap := func(area image.Rectangle) {
				t.Helper()
				if err := r.touchDictionary(ctx, area.Min.Add(image.Pt(1, 1))); err != nil {
					t.Fatal(err)
				}
			}
			open := func() {
				t.Helper()
				if err := r.touchHighlight(ctx, translateSelectionButton.Min.Add(image.Pt(1, 1))); err != nil {
					t.Fatal(err)
				}
				if r.settings != settingsDictionary || (r.dictionary.confirmSelectionAI != (state == "disponivel")) || r.dictionary.translationLanguage != "" {
					t.Fatal("a tradução deve confirmar a disponibilidade antes de pedir aceite")
				}
				if len(calls) != 1 || <-calls != http.MethodGet {
					t.Fatal("a primeira requisição deve apenas verificar disponibilidade")
				}
			}
			open()
			if state == "disponivel" {
				tap(confirmTranslation)
				if len(calls) != 0 || r.dictionaryWork != nil {
					t.Fatal("é preciso escolher o idioma para confirmar")
				}
				tap(translationLanguages[1].button)
				tap(footerArea)
				if len(calls) != 0 || r.dictionaryWork != nil || r.settings != settingsHighlight || r.highlightDraft.value != sel {
					t.Fatal("cancelar o aviso deve manter a seleção e evitar o POST")
				}
				open()
				tap(translationLanguages[1].button)
				tap(confirmTranslation)
				select {
				case result := <-r.dictionaryWork:
					if err := r.finishDictionary(ctx, result, true); err != nil {
						t.Fatal(err)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("a confirmação precisa iniciar a requisição")
				}
				if len(calls) != 1 || <-calls != http.MethodPost || strings.Join(r.dictionary.lines, " ") != "One paragraph." {
					t.Fatal("a tradução deve aparecer após um único envio autorizado")
				}
			} else if len(calls) != 0 || len(r.dictionary.lines) != 0 || r.dictionary.notice == "" {
				t.Fatal("um serviço indisponível deve impedir o envio e mostrar um aviso")
			}
			tap(footerArea)
			if r.settings != settingsHighlight || r.highlightDraft.value != sel {
				t.Fatal("o fechamento deve voltar ao trecho intacto")
			}
		})
	}
}
