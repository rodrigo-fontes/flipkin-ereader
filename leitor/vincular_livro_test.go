package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBookLinkUsesExplicitConfirmationAndPreservesPosition(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	epub := filepath.Join(dir, "livro.epub")
	writeIntegrationEPUB(t, epub, "Livro de teste")
	info, err := os.Stat(epub)
	if err != nil {
		t.Fatal(err)
	}
	entry := shelfBook{path: epub, info: info}
	var paths []string
	reply := `"situacao":"sugerido","candidato":{"ficha_id":"f_1","titulo":"Livro de teste"}`
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		paths = append(paths, req.URL.Path)
		var body bookLinkRequest
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		wantCard := ""
		if req.URL.Path == "/v1/vinculos/confirmar" {
			wantCard = "f_1"
		}
		if req.Method != http.MethodPost || req.Header.Get("Authorization") != "Bearer token-teste" ||
			body.Card != wantCard || body.Title != "Livro de teste" || body.Author != "Autora teste" ||
			body.Format != "epub" || !strings.HasPrefix(body.Key, "k1:") {
			t.Errorf("request inesperado: %s %+v", req.URL.Path, body)
		}
		fmt.Fprintf(w, `{"hora_servidor":"2026-12-23T12:00:00Z",%s}`, reply)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	client := &integrationSync{api: api, statePath: filepath.Join(dir, "pareamento.json"),
		device: pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "token-teste", BookSecret: strings.Repeat("a", 64)}}
	if err := storePairedDevice(client.statePath, client.device); err != nil {
		t.Fatal(err)
	}
	r := &reader{integrationSync: client, bookLink: &bookLinkView{}, current: 4, saved: 3}
	result := client.requestBookLink(ctx, entry, bookLinkRequest{})
	if result.err != nil || result.Status != "sugerido" || len(paths) != 1 || paths[0] != "/v1/vinculos/sugestao" {
		t.Fatalf("consulta deveria oferecer só a sugestão: %+v, rotas %v", result, paths)
	}
	if err := r.finishBookLink(ctx, result, false); err != nil || len(client.links.books) != 0 {
		t.Fatal("consulta não deve gravar vínculo", err)
	}
	confirmation := result.request
	confirmation.Card = result.Candidate.Card
	reply = `"situacao":"sugerido","repetido":false`
	result = client.requestBookLink(ctx, entry, confirmation)
	if result.err != nil || result.Status != "sugestao_alterada" {
		t.Fatalf("uma sugestão alterada deve pedir nova consulta: %+v", result)
	}
	reply = `"situacao":"confirmado","repetido":true,"vinculo_ref":"vinculo-teste"`
	result = client.requestBookLink(ctx, entry, confirmation)
	if result.err != nil || result.Status != "confirmado" {
		t.Fatalf("repetição idempotente deveria confirmar: %+v", result)
	}
	if err := r.finishBookLink(ctx, result, false); err != nil {
		t.Fatal(err)
	}
	if r.current != 4 || r.saved != 3 || loadEditionLinks(client.statePath, client.device).refs[confirmation.Key] != "vinculo-teste" {
		t.Fatal("confirmação deve gravar somente o vínculo e preservar a leitura")
	}
	writeIntegrationEPUB(t, epub, "Arquivo substituído por outra edição")
	before := len(paths)
	if result := client.requestBookLink(ctx, entry, confirmation); result.err == nil || len(paths) != before {
		t.Fatal("arquivo modificado não pode confirmar a sugestão antiga")
	}
}
