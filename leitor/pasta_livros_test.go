package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func novoVolumeTeste(t *testing.T, criarNova, criarLegada bool) (pri, leg, data string) {
	vol := t.TempDir()
	pri, leg, data = filepath.Join(vol, "FlipKin", "livros"), filepath.Join(vol, "extensions", "flipkin-reader", "livros"), filepath.Join(vol, "extensions", "flipkin-reader", "posicoes")
	_ = os.MkdirAll(data, 0755)
	if criarNova {
		_ = os.MkdirAll(pri, 0755)
	}
	if criarLegada {
		_ = os.MkdirAll(leg, 0755)
	}
	return pri, leg, data
}

func TestPastaLivrosMigracaoPreservaPosicaoRecentesVinculoEExclusao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	pri, leg, data := novoVolumeTeste(t, false, true)
	legA, legB := filepath.Join(leg, "primeiro.epub"), filepath.Join(leg, "segundo.epub")
	writeIntegrationEPUB(t, legA, "Primeiro Livro")
	writeIntegrationEPUB(t, legB, "Segundo Livro")
	volA, _ := openBook(legA)
	volB, _ := openBook(legB)
	infoA, _ := os.Stat(legA)
	infoB, _ := os.Stat(legB)

	sync := &integrationSync{device: pairedDevice{Name: "Oasis", BookSecret: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	linksBefore, err := sync.libraryLinks(&shelf{dir: leg, data: data, books: []shelfBook{{path: legA, info: infoA}, {path: legB, info: infoB}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	app := reader{style: style, labels: translations["pt"], data: data, saved: -1}
	pagesB := paginateWithOptions(volB, style, app.layoutFace(), readingOptions{}.normalized())
	_ = storeAnchor(filepath.Join(data, volB.key+".json"), pagesB[min(1, len(pagesB)-1)].start)
	rawRecent, _ := json.Marshal(map[string]recentShelfBook{
		legA: {Size: infoA.Size(), Modified: infoA.ModTime(), ReadAt: now.Add(-2 * time.Hour), Progress: 1200, Key: volA.key},
		legB: {Size: infoB.Size(), Modified: infoB.ModTime(), ReadAt: now.Add(-10 * time.Minute), Progress: 4500, Key: volB.key},
	})
	_ = os.WriteFile(filepath.Join(data, recentShelfFile), rawRecent, 0600)
	rawLast, _ := json.Marshal(lastBook{Path: legB, Key: volB.key, Title: volB.title})
	_ = os.WriteFile(filepath.Join(data, "ultimo-livro.json"), rawLast, 0600)

	app.shelf = &shelf{dir: leg, data: data}
	app.restoreLibrary()
	if len(app.shelf.books) != 2 || app.shelf.books[0].title != "Segundo Livro" || app.shelf.books[0].path != filepath.Join(pri, "segundo.epub") {
		t.Fatalf("ordem ou caminho incorretos: %+v", app.shelf.books)
	}
	if _, err := os.Stat(legA); err != nil || app.book == nil || app.book.key != volB.key || app.saved < 0 || !app.shelfShowsReadingDetails() {
		t.Fatalf("legado ou retomada falhou: err=%v book=%v saved=%d", err, app.book, app.saved)
	}
	if linksAfter, err := sync.libraryLinks(app.shelf, now); err != nil || linksAfter.Hash != linksBefore.Hash {
		t.Fatalf("vínculos mudaram: antes=%s depois=%s err=%v", linksBefore.Hash, linksAfter.Hash, err)
	}
	// Apagar na nova remove da Biblioteca sem recopiar; apagar só o legado mantém a cópia na nova.
	_ = os.Remove(filepath.Join(pri, "primeiro.epub"))
	_ = os.Remove(legB)
	if err := app.shelf.refresh(); err != nil || len(app.shelf.books) != 1 || app.shelf.books[0].title != "Segundo Livro" {
		t.Fatalf("exclusão pós-migração falhou: err=%v books=%+v", err, app.shelf.books)
	}
	if _, err := os.Stat(filepath.Join(pri, "primeiro.epub")); !os.IsNotExist(err) {
		t.Fatal("livro apagado de FlipKin/livros/ não pode voltar no refresh")
	}
}

func TestPastaLivrosBordasRepetidoInterrompidoPermissoesEErro(t *testing.T) {
	pri, leg, data := novoVolumeTeste(t, true, true)
	writeIntegrationEPUB(t, filepath.Join(pri, "novo.epub"), "Livro Novo")
	writeIntegrationEPUB(t, filepath.Join(leg, "antigo.epub"), "Livro Repetido")
	rawRep, _ := os.ReadFile(filepath.Join(leg, "antigo.epub"))
	_ = os.WriteFile(filepath.Join(pri, "repetido-renomeado.epub"), rawRep, 0644)
	writeIntegrationEPUB(t, filepath.Join(leg, "so-antigo.epub"), "Livro So Antigo")
	tmpStale := filepath.Join(pri, booksMigrationTempPrefix+"so-antigo.epub"+booksMigrationTempSuffix)
	_ = os.WriteFile(tmpStale, []byte("truncado"), 0644)

	s := &shelf{dir: leg, data: data}
	if err := s.refresh(); err != nil || len(s.books) != 3 {
		t.Fatalf("duas pastas/repetido: err=%v n=%d", err, len(s.books))
	}
	if _, err := os.Stat(tmpStale); !os.IsNotExist(err) {
		t.Fatal("temporário interrompido não foi removido")
	}
	if _, err := os.Stat(filepath.Join(pri, "antigo.epub")); !os.IsNotExist(err) {
		t.Fatal("EPUB repetido com outro nome não deve ser duplicado")
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	roPri, roLeg, roData := novoVolumeTeste(t, true, true)
	writeIntegrationEPUB(t, filepath.Join(roPri, "nova.epub"), "Ja Na Nova")
	writeIntegrationEPUB(t, filepath.Join(roLeg, "legada.epub"), "So Na Antiga")
	_ = os.Chmod(roPri, 0500)
	t.Cleanup(func() { _ = os.Chmod(roPri, 0755) })
	roShelf := &shelf{dir: roLeg, data: roData}
	if err := roShelf.refresh(); err != nil || len(roShelf.books) != 2 {
		t.Fatalf("pasta somente leitura: err=%v n=%d", err, len(roShelf.books))
	}
	_ = os.Chmod(roLeg, 0000)
	t.Cleanup(func() { _ = os.Chmod(roLeg, 0755) })
	if err := roShelf.refresh(); err == nil || len(roShelf.books) != 2 {
		t.Fatalf("legada ilegível devia retornar erro e manter lista: err=%v n=%d", err, len(roShelf.books))
	}
	errPri, errLeg, errData := novoVolumeTeste(t, true, false)
	_ = os.Chmod(errPri, 0000)
	t.Cleanup(func() { _ = os.Chmod(errPri, 0755) })
	errShelf := &shelf{dir: errLeg, data: errData, books: []shelfBook{{title: "Mantido"}}}
	if err := errShelf.refresh(); err == nil || len(errShelf.books) != 1 {
		t.Fatalf("nova ilegível com legada ausente devia retornar erro e manter lista: err=%v n=%d", err, len(errShelf.books))
	}
}

func TestPastaLivrosMesmoEPUBNasDuasApagadoNaoVolta(t *testing.T) {
	for caso, nomeNovo := range map[string]string{"mesmo nome": "livro.epub", "outro nome": "renomeado.epub"} {
		t.Run(caso, func(t *testing.T) {
			pri, leg, data := novoVolumeTeste(t, true, true)
			writeIntegrationEPUB(t, filepath.Join(leg, "livro.epub"), "Nas Duas")
			raw, _ := os.ReadFile(filepath.Join(leg, "livro.epub"))
			nova := filepath.Join(pri, nomeNovo)
			_ = os.WriteFile(nova, raw, 0644)
			s := &shelf{dir: leg, data: data}
			if err := s.refresh(); err != nil || len(s.books) != 1 || s.books[0].path != nova {
				t.Fatalf("união: err=%v books=%+v", err, s.books)
			}
			_ = os.Remove(nova)
			if err := s.refresh(); err != nil || len(s.books) != 0 {
				t.Fatalf("apagado voltou: err=%v books=%+v", err, s.books)
			}
			if _, err := os.Stat(filepath.Join(leg, "livro.epub")); err != nil {
				t.Fatalf("cópia antiga sumiu: %v", err)
			}
		})
	}
}

func TestPastaLivrosQuedaAntesDoMarcadorConcluiNoRefresh(t *testing.T) {
	pri, leg, data := novoVolumeTeste(t, true, true)
	writeIntegrationEPUB(t, filepath.Join(leg, "um.epub"), "Um")
	writeIntegrationEPUB(t, filepath.Join(leg, "dois.epub"), "Dois")
	// Queda no meio: um livro copiado, o outro só no temporário, sem marcador.
	raw, _ := os.ReadFile(filepath.Join(leg, "um.epub"))
	_ = os.WriteFile(filepath.Join(pri, "um.epub"), raw, 0644)
	_ = os.WriteFile(filepath.Join(pri, booksMigrationTempPrefix+"dois.epub"+booksMigrationTempSuffix), []byte("truncado"), 0644)

	s := &shelf{dir: leg, data: data}
	if err := s.refresh(); err != nil || len(s.books) != 2 {
		t.Fatalf("conclusão: err=%v books=%+v", err, s.books)
	}
	if info, err := os.Stat(filepath.Join(data, booksMigratedMarker)); err != nil || info.Size() != 0 {
		t.Fatalf("marcador vazio não gravado: %v", err)
	}
	_ = os.Remove(filepath.Join(pri, "um.epub"))
	_ = os.Remove(filepath.Join(pri, "dois.epub"))
	if err := s.refresh(); err != nil || len(s.books) != 0 {
		t.Fatalf("apagado voltou: err=%v books=%+v", err, s.books)
	}
}

func TestPastaLivrosNomeRepetidoComOutroConteudoNaoSobrescreve(t *testing.T) {
	pri, leg, data := novoVolumeTeste(t, true, true)
	writeIntegrationEPUB(t, filepath.Join(pri, "livro.epub"), "Novo")
	writeIntegrationEPUB(t, filepath.Join(leg, "livro.epub"), "Antigo")
	antes, _ := fileSHA256(filepath.Join(pri, "livro.epub"))
	s := &shelf{dir: leg, data: data}
	if err := s.refresh(); err != nil || len(s.books) != 2 {
		t.Fatalf("err=%v books=%+v", err, s.books)
	}
	depois, _ := fileSHA256(filepath.Join(pri, "livro.epub"))
	copia, _ := fileSHA256(filepath.Join(pri, "livro (2).epub"))
	antiga, _ := fileSHA256(filepath.Join(leg, "livro.epub"))
	if antes != depois || copia != antiga {
		t.Fatal("o livro novo foi alterado ou o antigo não foi copiado")
	}
}

func TestPastaLivrosNovaSomenteLeituraListaAntigaSemMarcador(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissões não se aplicam")
	}
	pri, leg, data := novoVolumeTeste(t, true, true)
	writeIntegrationEPUB(t, filepath.Join(leg, "antigo.epub"), "So Na Antiga")
	_ = os.Chmod(pri, 0500)
	t.Cleanup(func() { _ = os.Chmod(pri, 0755) })
	s := &shelf{dir: leg, data: data}
	if err := s.refresh(); err != nil || len(s.books) != 1 || s.books[0].path != filepath.Join(leg, "antigo.epub") {
		t.Fatalf("err=%v books=%+v", err, s.books)
	}
	if _, err := os.Stat(filepath.Join(data, booksMigratedMarker)); !os.IsNotExist(err) {
		t.Fatalf("marcador não devia existir: %v", err)
	}
}
