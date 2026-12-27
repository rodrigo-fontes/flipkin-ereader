package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const fixtureContratoFicha = `{
  "chave_livro": "k1:e0b8a82007a909fa9b78bb0ef99853ff",
  "titulo": "Livro teste",
  "autor": "Autora teste",
  "formato": "epub",
  "total_paginas_estimado": 1,
  "total_estimado": true
}`

const fixtureContratoLoteProgresso = `{
  "lote_id": "ACDEFGHJK7-b-000001",
  "registros": [
    {
      "relogio_incerto": true,
      "id": "ACDEFGHJK7-000001",
      "tipo": "progresso",
      "chave_livro": "k1:e0b8a82007a909fa9b78bb0ef99853ff",
      "criado_em": "2026-12-14T16:00:00.987Z",
      "pos_bp": 4231
    }
  ]
}`

const fixtureContratoLoteSessao = `{
  "lote_id": "ACDEFGHJK7-b-000001",
  "registros": [
    {
      "id": "ACDEFGHJK7-000001",
      "tipo": "sessao",
      "chave_livro": "k1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "criado_em": "2026-12-23T16:02:00Z",
      "inicio": "2026-12-23T16:00:00Z",
      "fim": "2026-12-23T16:02:00Z",
      "pos_ini_bp": 3980,
      "pos_fim_bp": 4231
    },
    {
      "relogio_incerto": true,
      "id": "ACDEFGHJK7-000002",
      "tipo": "sessao",
      "chave_livro": "k1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "criado_em": "2026-12-23T18:02:00Z",
      "inicio": "2026-12-23T18:00:00Z",
      "fim": "2026-12-23T18:02:00Z",
      "pos_ini_bp": 4231,
      "pos_fim_bp": 4300
    }
  ]
}`

const fixtureContratoInterpretacao = `{
  "trecho": "A chuva passava pelas janelas.",
  "idioma": "pt",
  "aceite_gemini_gratuito": true
}`

func mesmoJSON(t *testing.T, nome, esperado string, recebido []byte) {
	t.Helper()
	var querido, enviado any
	if err := json.Unmarshal([]byte(esperado), &querido); err != nil {
		t.Fatalf("fixture %s inválida: %v", nome, err)
	}
	if err := json.Unmarshal(recebido, &enviado); err != nil {
		t.Fatalf("pedido %s não é JSON: %v\n%s", nome, err, recebido)
	}
	if !reflect.DeepEqual(enviado, querido) {
		t.Fatalf("pedido %s divergente\nrecebido: %s\nesperado: %s", nome, recebido, esperado)
	}
}

func lerPedidoCapturado(t *testing.T, r *http.Request) []byte {
	t.Helper()
	corpo, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("ler corpo capturado: %v", err)
		return nil
	}
	return corpo
}

func servidorContrato(t *testing.T, responder func(http.ResponseWriter, *http.Request, []byte)) (*httptest.Server, map[string][]byte) {
	t.Helper()
	capturas := make(map[string][]byte)
	servidor := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corpo := lerPedidoCapturado(t, r)
		capturas[r.Method+" "+r.URL.Path] = corpo
		responder(w, r, corpo)
	}))
	t.Cleanup(servidor.Close)
	return servidor, capturas
}

func clienteContrato(t *testing.T, servidor *httptest.Server) *deviceAPI {
	t.Helper()
	api, err := newDeviceAPI(servidor.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = servidor.Client().Transport
	return api
}

func cotaContrato() map[string]any {
	return map[string]any{
		"bytes_usados": 0, "bytes_limite": 2097152,
		"registros_usados": 0, "registros_limite": 1000,
		"reinicia_em": "2026-12-15T03:00:00Z",
	}
}

func writeContratoEPUB(t *testing.T, epub, title string) {
	t.Helper()
	file, err := os.Create(epub)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entries := []struct{ nome, conteudo string }{
		{"META-INF/container.xml", `<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`},
		{"book.opf", `<package><metadata><title>` + title + `</title><creator>Autora teste</creator></metadata>
		<manifest><item id="chapter" href="chapter.xhtml" media-type="application/xhtml+xml"/></manifest>
		<spine><itemref idref="chapter"/></spine></package>`},
		{"chapter.xhtml", `<html><body><p>` + strings.Repeat("á", 1300) + `</p></body></html>`},
	}
	for _, entry := range entries {
		part, err := writer.CreateHeader(&zip.FileHeader{Name: entry.nome, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(entry.conteudo)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPedidosReaisDoReaderViramFixtures(t *testing.T) {
	t.Run("ficha e lote de progresso", func(t *testing.T) {
		dir := t.TempDir()
		epub := filepath.Join(dir, "local.epub")
		writeContratoEPUB(t, epub, "Livro teste")
		state := filepath.Join(dir, "estado.json")
		device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_" + strings.Repeat("a", 43), BookSecret: strings.Repeat("cd", 32), Account: "c_1234567890abcdef"}
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		servidor, capturas := servidorContrato(t, func(w http.ResponseWriter, r *http.Request, corpo []byte) {
			resposta := map[string]any{"hora_servidor": "2026-12-14T16:00:00Z"}
			switch r.URL.Path {
			case "/livros/ficha":
				resposta["ficha_id"], resposta["criada"], resposta["na_estante"] = "482b0cd4-b913-438b-b518-130f5cfa2a03", true, false
			case "/lote":
				var lote struct {
					Registros []struct {
						ID string `json:"id"`
					} `json:"registros"`
				}
				if err := json.Unmarshal(corpo, &lote); err != nil || len(lote.Registros) != 1 {
					t.Errorf("lote capturado inválido: %v", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				resposta["resultados"] = []map[string]string{{"id": lote.Registros[0].ID, "situacao": "aplicado"}}
				resposta["cota"] = cotaContrato()
			default:
				t.Errorf("rota inesperada: %s", r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(resposta)
		})
		api := clienteContrato(t, servidor)
		cliente, err := newIntegrationSync(api, state)
		if err != nil {
			t.Fatal(err)
		}
		arquivo, err := os.Open(epub)
		if err != nil {
			t.Fatal(err)
		}
		defer arquivo.Close()
		info, err := arquivo.Stat()
		if err != nil {
			t.Fatal(err)
		}
		partial, err := legacyBookKey(arquivo, info.Size())
		if err != nil {
			t.Fatal(err)
		}
		criado := time.Date(2026, 12, 14, 16, 0, 0, 987654321, time.UTC)
		if err := cliente.queue.store(partial, 4231, criado); err != nil {
			t.Fatal(err)
		}
		lote, err := nextOfflineBatch(cliente.queue.filename, device.Account)
		if err != nil {
			t.Fatal(err)
		}
		prateleira := &shelf{books: []shelfBook{{path: epub}}}
		var resultado syncResult
		if err := cliente.sendProgressBatch(context.Background(), prateleira, lote, &resultado, make(map[string]string)); err != nil {
			t.Fatal(err)
		}
		mesmoJSON(t, "livros/ficha", fixtureContratoFicha, capturas["POST /livros/ficha"])
		mesmoJSON(t, "lote de progresso", fixtureContratoLoteProgresso, capturas["POST /lote"])
	})

	t.Run("lote de sessão", func(t *testing.T) {
		state := filepath.Join(t.TempDir(), "estado.json")
		device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_" + strings.Repeat("a", 43), BookSecret: strings.Repeat("a", 64), Account: "c_1234567890abcdef"}
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		key := "k1:" + strings.Repeat("a", 32)
		inicio := time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC)
		incerto := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
		if err := storePendingReadingSessions(readingSessionsPath(state, device), []pendingReadingSession{{
			ID: "sessao-contrato", BookKey: key, LinkRef: "vinculo-contrato",
			Started: inicio, Ended: inicio.Add(2 * time.Minute),
			StartProgress: 3980, EndProgress: 4231, ReadingActivity: true,
		}, {
			ID: "sessao-incerta", BookKey: key, LinkRef: "vinculo-contrato",
			Started: incerto, Ended: incerto.Add(2 * time.Minute), StartProgress: 4231, EndProgress: 4300,
			ClockUncertain: true, ReadingActivity: true, BootID: "boot-anterior",
		}}); err != nil {
			t.Fatal(err)
		}
		servidor, capturas := servidorContrato(t, func(w http.ResponseWriter, r *http.Request, corpo []byte) {
			if r.URL.Path != "/lote" {
				t.Errorf("rota inesperada: %s", r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var lote struct {
				Registros []struct {
					ID string `json:"id"`
				} `json:"registros"`
			}
			if err := json.Unmarshal(corpo, &lote); err != nil || len(lote.Registros) != 2 {
				t.Errorf("lote de sessão capturado inválido: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			resultados := make([]map[string]string, 0, len(lote.Registros))
			for _, registro := range lote.Registros {
				resultados = append(resultados, map[string]string{"id": registro.ID, "situacao": "aplicado"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"hora_servidor": "2026-12-23T19:00:00Z",
				"resultados":    resultados,
				"cota":          cotaContrato(),
			})
		})
		cliente, err := newIntegrationSync(clienteContrato(t, servidor), state)
		if err != nil {
			t.Fatal(err)
		}
		cliente.replaceEditionLinks(map[string]bool{key: true}, map[string]string{key: "vinculo-contrato"})
		var resultado syncResult
		if err := cliente.sendReadingSessions(context.Background(), &resultado); err != nil {
			t.Fatal(err)
		}
		mesmoJSON(t, "lote de sessão", fixtureContratoLoteSessao, capturas["POST /lote"])
	})

	t.Run("interpretação", func(t *testing.T) {
		servidor, capturas := servidorContrato(t, func(w http.ResponseWriter, r *http.Request, _ []byte) {
			resposta := map[string]any{"hora_servidor": "2026-12-23T19:00:00Z"}
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/leitura/interpretacao":
				resposta["situacao"] = "disponivel"
			case r.Method == http.MethodPost && r.URL.Path == "/leitura/interpretacao":
				resposta["situacao"], resposta["explicacao"] = "ok", "Estava chovendo."
			default:
				t.Errorf("rota inesperada: %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(resposta)
		})
		texto, err := clienteContrato(t, servidor).interpretSelection(context.Background(), "fkd_"+strings.Repeat("a", 43), "A chuva passava pelas janelas.", "pt")
		if err != nil || texto != "Estava chovendo." {
			t.Fatalf("interpretação: %q, %v", texto, err)
		}
		mesmoJSON(t, "interpretação", fixtureContratoInterpretacao, capturas["POST /leitura/interpretacao"])
	})
}
