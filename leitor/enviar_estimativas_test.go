package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestBookCardErrorsDuringSync(t *testing.T) {
	for _, status := range []int{http.StatusUnprocessableEntity, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			dir := t.TempDir()
			writeIntegrationEPUB(t, filepath.Join(dir, "livro.epub"), "Noites Brancas")
			library := &shelf{dir: dir, data: dir}
			if err := library.refresh(); err != nil || len(library.books) != 1 {
				t.Fatalf("estante de teste: %v", err)
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path != "/livros/ficha" {
					t.Errorf("rota inesperada: %s", req.URL.Path)
				}
				w.WriteHeader(status)
				if status == http.StatusForbidden {
					fmt.Fprint(w, `{"erro":"conta_pausada"}`)
				}
			}))
			defer server.Close()
			api, err := newDeviceAPI(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			api.client.Transport = server.Client().Transport
			client := &integrationSync{
				api: api, statePath: filepath.Join(dir, "pareamento.json"),
				device: pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "token-teste", BookSecret: strings.Repeat("a", 64)},
			}
			if err := storePairedDevice(client.statePath, client.device); err != nil {
				t.Fatal(err)
			}
			key, _, err := client.bookMetadata(library.books[0], nil)
			if err != nil || key == "" {
				t.Fatalf("chave do livro: %v", err)
			}
			if status == http.StatusForbidden {
				err = client.sendMissingPageEstimates(context.Background(), []consultedBook{{Key: key, Card: "f_1"}}, map[string][]shelfBook{key: library.books})
				if !errors.Is(err, errDevicePaused) {
					t.Fatalf("a estimativa ocultou a pausa: %v", err)
				}
				return
			}
			needed := map[string]bool{key: true}
			err = client.ensureBookCards(context.Background(), library, needed)
			var invalid *bookMetadataError
			if !needed[key] || !errors.As(err, &invalid) || invalid.title != "Noites Brancas" || !errors.Is(err, deviceHTTPError(status)) {
				t.Fatalf("a ficha recusada perdeu o título, a pendência ou o código HTTP: %v", err)
			}
		})
	}
}

func TestMissingPageEstimatesOnlyFillExplicitNullAndLimitEachSync(t *testing.T) {
	dir := t.TempDir()
	library := &shelf{dir: dir, data: dir}
	for i := range 7 {
		writeIntegrationEPUB(t, filepath.Join(dir, fmt.Sprintf("livro%d.epub", i)), fmt.Sprintf("Livro %d", i))
	}
	if err := library.refresh(); err != nil || len(library.books) != 7 {
		t.Fatalf("estante de teste: %v", err)
	}
	type bookCase struct {
		title, card, total string
		onShelf            bool
	}
	cases := make(map[string]bookCase)
	var mu sync.Mutex
	sent := make(map[string]int)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch req.URL.Path {
		case "/v1/progresso/consulta":
			var input struct {
				Keys []string `json:"chaves"`
			}
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			rows := make([]map[string]any, 0, len(input.Keys))
			for _, key := range input.Keys {
				c := cases[key]
				row := map[string]any{"chave_livro": key, "conhecido": true, "ficha_id": c.card, "na_estante": c.onShelf, "confirmacao_pendente": false}
				if c.total != "" {
					row["total_paginas"] = json.RawMessage(c.total)
				}
				rows = append(rows, row)
			}
			json.NewEncoder(w).Encode(map[string]any{"hora_servidor": "2026-12-23T12:00:00Z", "livros": rows})
		case "/v1/livros/ficha":
			var input struct {
				Key   string `json:"chave_livro"`
				Title string `json:"titulo"`
				Pages int    `json:"total_paginas_estimado"`
			}
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			c := cases[input.Key]
			if c.title != input.Title || !c.onShelf || c.total != "null" || input.Pages < 1 {
				t.Errorf("ficha não elegível ou estimativa inválida: %+v", input)
			}
			sent[input.Key]++
			fmt.Fprintf(w, `{"hora_servidor":"2026-12-23T12:00:00Z","ficha_id":%q,"na_estante":true}`, c.card)
		default:
			t.Errorf("rota inesperada: %s", req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	client := &integrationSync{
		api: api, statePath: filepath.Join(dir, "pareamento.json"),
		device: pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "token-teste", BookSecret: strings.Repeat("a", 64)},
	}
	if err := storePairedDevice(client.statePath, client.device); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	for i, entry := range library.books {
		key, metadata, err := client.bookMetadata(entry, nil)
		if err != nil || key == "" {
			mu.Unlock()
			t.Fatalf("ficha de teste: %v", err)
		}
		cases[key] = bookCase{title: epubTitle(metadata), card: fmt.Sprintf("f_%d", i), total: []string{"null", "null", "null", "null", "", "120", "null"}[i], onShelf: i != 6}
	}
	mu.Unlock()
	for _, want := range []int{3, 4, 4} {
		// Discard the memory cache to prove the cooldown can survive reopening.
		client.bookCache = nil
		moves, _, err := client.readProgress(context.Background(), library)
		if err != nil || len(moves) != 0 {
			t.Fatalf("consultar progresso: movimentos %d, erro %v", len(moves), err)
		}
		mu.Lock()
		total := 0
		for _, n := range sent {
			total += n
		}
		mu.Unlock()
		if total != want {
			t.Fatalf("envios acumulados = %d, esperava %d", total, want)
		}
	}
	if _, err := os.Stat(pairingCachePath(client.statePath, client.device, "estimativas")); err != nil {
		t.Fatal(err)
	}
}
