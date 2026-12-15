package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLibraryLinksOnlyUploadWhenRequested(t *testing.T) {
	dir := t.TempDir()
	library := filepath.Join(dir, "livros")
	if err := os.Mkdir(library, 0700); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(library, "nome-privado-A.epub")
	second := filepath.Join(library, "nome-privado-B.epub")
	duplicate := filepath.Join(library, "nome-privado-C.epub")
	writeIntegrationEPUB(t, first, "Um livro")
	writeIntegrationEPUB(t, second, "Outro livro")
	data, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(duplicate, data, 0600); err != nil {
		t.Fatal(err)
	}
	writeIntegrationEPUB(t, filepath.Join(library, "nome-privado-sem-titulo.epub"), "")

	state := filepath.Join(dir, "estado.json")
	device := pairedDevice{
		DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef",
		Token: "fkd_teste", BookSecret: strings.Repeat("cd", 32), Name: "Leitor da sala",
	}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	var lastHash string
	var summaries, uploads int
	var expectedCount = 2
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+device.Token {
			t.Error("token do aparelho ausente")
		}
		stamp := time.Date(2026, 12, 15, 14, summaries, 0, 0, time.UTC).Format(time.RFC3339)
		reply := map[string]any{"hora_servidor": stamp}
		switch r.URL.Path {
		case "/aparelho/verificar":
			reply["aparelho_id"] = device.DeviceID
		case "/pet":
			reply["versao"], reply["sem_pet"], reply["png_bytes"] = "sem_pet", true, 0
		case "/vinculos/resumo":
			var body struct {
				Hash  string `json:"hash_vinculos"`
				Count int    `json:"quantidade"`
			}
			if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&body) != nil ||
				body.Count != expectedCount || !strings.HasPrefix(body.Hash, "sha256:") {
				t.Error("resumo inválido")
			}
			summaries++
			if body.Hash == lastHash {
				reply["lista"] = "igual"
			} else {
				lastHash, reply["lista"] = body.Hash, "mande"
			}
		case "/vinculos/lista":
			raw, err := io.ReadAll(r.Body)
			var list deviceLinkList
			if r.Method != http.MethodPut || err != nil || json.Unmarshal(raw, &list) != nil ||
				list.Hash != lastHash || list.Name != device.Name || list.Books == nil || len(list.Books) != expectedCount ||
				strings.Contains(string(raw), "nome-privado") || strings.Contains(string(raw), library) ||
				strings.Contains(string(raw), "md5p:") {
				t.Error("lista inválida ou contendo dados locais")
			}
			uploads++
			if len(list.Books) == 2 {
				a, b := list.Books[0], list.Books[1]
				if a.Key >= b.Key || a.State != "no_aparelho" || b.State != "no_aparelho" || a.LastSync == "" {
					t.Error("metadados ou ordem de vínculos inválidos")
				}
			}
			reply["gravados"] = len(list.Books)
		default:
			t.Errorf("rota inesperada: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		json.NewEncoder(w).Encode(reply)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	sync, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	shelf := &shelf{dir: library, data: dir}
	synchronize := func() {
		t.Helper()
		if _, err := sync.send(context.Background(), shelf); err != nil {
			t.Fatal(err)
		}
	}
	synchronize()
	synchronize()
	if summaries != 2 || uploads != 1 {
		t.Fatalf("Biblioteca estável: %d resumos, %d listas", summaries, uploads)
	}
	for _, path := range []string{first, second, duplicate} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	expectedCount = 0
	synchronize()
	if summaries != 3 || uploads != 2 {
		t.Fatalf("Biblioteca vazia: %d resumos, %d listas", summaries, uploads)
	}
}

func TestDeviceLinkHashMatchesContract(t *testing.T) {
	books := []deviceLink{
		{Key: "k1:3f2a9c0b508b41aaab32f820d24685fa", State: "no_aparelho", Title: "Livro",
			Author: optionalLinkText("Autora"), Format: "epub", LastSync: "2026-12-15T14:00:00Z"},
		{Key: "k1:4f2a9c0b508b41aaab32f820d24685fb", State: "no_aparelho", Title: "Água",
			Format: "epub", LastSync: "2026-12-15T14:00:01Z"},
	}
	const expected = "sha256:71dc2d8e11390a9e93b79a715e5ba9df4141aa0fb5d681b85b974a0070b6fb1a"
	if got := linkHash(books); got != expected {
		t.Fatalf("hash = %s, esperado %s", got, expected)
	}
}
