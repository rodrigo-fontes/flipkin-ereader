package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNotaEscapadaNaFila(t *testing.T) {
	d := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "conta"}
	q := offlineQueue{Notes: map[string]queuedNoteState{}}
	n := readingNote{ID: "local", Sync: &readingNoteSync{Account: d.Account, BookKey: "k1:" + strings.Repeat("a", 32), Changed: time.Now()}}
	for i, s := range []string{strings.Repeat("&", 700), strings.Repeat("<", 1000), strings.Repeat("🐙", 1000)} {
		n.Sync.Version++
		n.Text = s
		if ok, err := stageReadingNote(&q, d, n); !ok || err != nil {
			t.Fatalf("versão %d: %v", i, err)
		}
		if _, err := offlineItems(q.Records); err != nil {
			t.Fatal(err)
		}
		var r noteRecord
		if err := json.Unmarshal(q.Records[i], &r); err != nil {
			t.Fatal(err)
		}
		if i == 0 && r.Comment != s || i > 0 && r.Fields["comentario"] != s {
			t.Fatal("texto alterado")
		}
	}
	n.Sync.Version++
	n.Text = strings.Repeat("&", 1001)
	if ok, err := stageReadingNote(&q, d, n); ok || err == nil {
		t.Fatal("aceitou mais de 1000 caracteres")
	}
}

func TestNotaPendenteNaoImpedeSessao(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "livro.epub")
	if out, err := exec.Command("python3", "teste/gerar_epub.py", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	d := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("cd", 32)}
	state := filepath.Join(dir, "estado.json")
	must1926(t, storePairedDevice(state, d))
	key := petBookKey(path, d.BookSecret)
	now := time.Now().UTC().Truncate(time.Second)
	must1926(t, storePendingReadingSessions(readingSessionsPath(state, d), []pendingReadingSession{{ID: "sessao", BookKey: key, LinkRef: "ref", ReadingActivity: true, Started: now.Add(-2 * time.Minute), Ended: now}}))
	notes := []readingNote{}
	for i, size := range []int{1000, 1001} {
		notes = append(notes, readingNote{ID: fmt.Sprint(i), Text: strings.Repeat("&", size), Sync: &readingNoteSync{Account: d.Account, BookKey: key, Version: 1, Changed: now}})
	}
	must1926(t, storeReadingNotes(dir, &book{key: "livro"}, notes))
	sent := make(chan string, 3)
	recordStep := func(step string) {
		select {
		case sent <- step:
		default:
			t.Errorf("etapa extra: %s", step)
		}
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/aparelho/verificar":
			fmt.Fprintf(w, `{"aparelho_id":%q,"hora_servidor":"2026-12-15T03:00:00Z"}`, d.DeviceID)
		case "/livros/ficha":
			fmt.Fprint(w, `{"hora_servidor":"2026-12-15T03:00:00Z","ficha_id":"ficha","na_estante":true}`)
		case "/vinculos/resumo":
			fmt.Fprint(w, `{"hora_servidor":"2026-12-15T03:00:00Z","lista":"igual"}`)
		case "/pet":
			fmt.Fprint(w, `{"hora_servidor":"2026-12-15T03:00:00Z","versao":"sem_pet","sem_pet":true,"png_bytes":0}`)
		case "/progresso/consulta":
			recordStep("consulta")
			fmt.Fprintf(w, `{"hora_servidor":"2026-12-15T03:00:00Z","livros":[{"chave_livro":%q,"conhecido":true,"vinculado":true,"vinculo_ref":"ref","ficha_id":"ficha","na_estante":true,"pos_bp":0,"confirmacao_pendente":false}]}`, key)
		case "/lote":
			var b struct {
				Records []noteRecord `json:"registros"`
			}
			if json.NewDecoder(r.Body).Decode(&b) != nil || len(b.Records) != 1 {
				t.Error("lote inválido")
				w.WriteHeader(400)
				return
			}
			rec := b.Records[0]
			if rec.Type == "nota" && rec.Comment != notes[0].Text {
				t.Error("texto truncado")
			}
			recordStep(rec.Type)
			fmt.Fprintf(w, `{"hora_servidor":"2026-12-15T03:00:00Z","resultados":[{"id":%q,"situacao":"aplicado"}]}`, rec.ID)
		default:
			t.Errorf("rota %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	must1926(t, err)
	api.client.Transport = server.Client().Transport
	client, err := newIntegrationSync(api, state)
	must1926(t, err)
	_, _, err = client.sendManual(context.Background(), &shelf{dir: dir, data: dir})
	if err == nil || !strings.Contains(err.Error(), "trecho inválido") {
		t.Fatalf("aviso da nota pendente: %v", err)
	}
	if len(sent) != 3 || <-sent != "nota" || <-sent != "consulta" || <-sent != "sessao" {
		t.Fatalf("faltou nota, consulta ou sessão, restam %d", len(sent))
	}
}

func TestAvisoDeNotaNaoEncobreFalha(t *testing.T) {
	notice := pendingNoteNotice{errors.New("pendente")}
	for _, err := range []error{errDeviceStateChanged, errDeviceToken, errUpdateReader, errDevicePaused, errors.New("falha de gravação")} {
		if onlyPendingNote(errors.Join(nil, errors.Join(notice, err))) {
			t.Fatalf("ignorou %v", err)
		}
	}
}
