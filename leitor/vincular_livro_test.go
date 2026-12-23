package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestBookLinkQuickSettingsRecebeToquesSobreTelaDeVinculo(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	view := &bookLinkView{entry: shelfBook{title: "Livro de teste"}}
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, bookLink: view, shelf: &shelf{selected: -1}}
	start := image.Pt((quickHandle.Min.X+quickHandle.Max.X)/2, (quickHandle.Min.Y+quickHandle.Max.Y)/2)
	if consumed, err := r.settingsGesture(ctx, start, start.Add(image.Pt(0, 170))); !consumed || err != nil || r.settings != settingsQuick {
		t.Fatalf("o gesto deve abrir Ajustes rápidos sobre o vínculo: %t, %v", consumed, err)
	}
	if _, err := r.touch(ctx, footerArea.Min); err != nil || r.bookLink != view || r.settings != settingsClosed {
		t.Fatalf("o toque deveria fechar apenas os Ajustes rápidos: %v", err)
	}
	if _, err := r.touch(ctx, footerArea.Min); err != nil || r.bookLink != nil {
		t.Fatalf("com o painel fechado, Voltar deve fechar o vínculo: %v", err)
	}
}

func TestBookLinkOcultaAcaoParaLivroJaVinculado(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	epub := filepath.Join(dir, "livro.epub")
	writeIntegrationEPUB(t, epub, "Livro de teste")
	info, err := os.Stat(epub)
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(dir, "estado.json")
	device := pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "token-teste", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	api, err := newDeviceAPI("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	entry := shelfBook{title: "Livro de teste", path: epub, info: info}
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, integrationSync: client,
		shelf: &shelf{books: []shelfBook{entry}}}
	ctx := context.Background()
	if err := r.showBookLinkEntry(ctx, 0, false); err != nil || r.bookLink.key == "" {
		t.Fatalf("a entrada deve calcular a chave do EPUB uma vez: %v", err)
	}
	unlinked := r.bookLinkCanvas()
	client.replaceEditionLinks(map[string]bool{r.bookLink.key: true}, map[string]string{r.bookLink.key: "ref"})
	linked := r.bookLinkCanvas()
	if r.bookLinkActionAvailable(r.bookLink) || bytes.Equal(unlinked.Pix, linked.Pix) {
		t.Fatal("a ficha vinculada deve ocultar a ação de vínculo")
	}
	if _, err := r.touch(ctx, bookLinkAction.Min); err != nil || r.bookLink.work != nil {
		t.Fatalf("uma ação oculta não pode enviar pedido: %v", err)
	}
}

func TestBookLinkVoltarCancelaEsperaDoWorkGate(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{Account: "c_0123456789abcdef", DeviceID: "ACDEFGHJK7", Token: "token-teste", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	api, err := newDeviceAPI("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	release, err := client.acquireSend(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, integrationSync: client,
		bookLink: &bookLinkView{entry: shelfBook{title: "Livro de teste"}}, shelf: &shelf{selected: -1},
		network: &deviceNetwork{state: [2]int{1, 1}, connected: 1}}
	if err := r.requestBookLink(ctx, false); err != nil || r.bookLink.work == nil {
		t.Fatalf("a consulta deveria aguardar o sync: %v", err)
	}
	result := r.bookLink.work
	if _, err := r.touch(ctx, footerArea.Min); err != nil || r.bookLink != nil {
		t.Fatalf("Voltar deveria fechar a consulta em andamento: %v", err)
	}
	select {
	case done := <-result:
		if done.err != context.Canceled {
			t.Fatalf("a consulta deveria sair da espera por cancelamento: %v", done.err)
		}
	case <-time.After(time.Second):
		t.Fatal("Voltar não cancelou a espera pelo sync")
	}
}
