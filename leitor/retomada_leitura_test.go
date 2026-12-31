package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"
)

const retomadaTestBoot = "boot-retomada"

func retomadaTestNow() time.Time {
	return time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
}

func retomadaTestOffset(offset int64) *int64 { return &offset }

func retomadaTestClock() deviceClock {
	return deviceClock{BootID: retomadaTestBoot, Offset: retomadaTestOffset(0)}
}

func useRetomadaTestBoot(t *testing.T) {
	t.Helper()
	previous := retomadaBootID
	retomadaBootID = func() string { return retomadaTestBoot }
	t.Cleanup(func() { retomadaBootID = previous })
}

func retomadaTestPages(total int) []page {
	pages := make([]page, total)
	for i := range pages {
		href := "cap1"
		chapter := 0
		if i >= 3 {
			href, chapter = "cap2", 1
		}
		pages[i] = page{
			chapter:  chapter,
			progress: readingProgress((i + 1) * 1000),
			start:    anchor{Chapter: href, Paragraph: i, Byte: 0},
		}
	}
	return pages
}

func retomadaTestReader(t *testing.T, lang string) *reader {
	t.Helper()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bookPath := filepath.Join(dir, "livro.epub")
	position := filepath.Join(dir, "livro.json")
	offset := int64(0)
	r := &reader{
		style:     style,
		language:  lang,
		labels:    translations[lang],
		data:      dir,
		reading:   true,
		automatic: true,
		book:      &book{key: "livro", title: "Título secreto", author: "Autora secreta", chapters: []chapter{{href: "cap1", paragraphs: []string{"texto"}}, {href: "cap2", paragraphs: []string{"outro"}}}},
		bookPath:  bookPath,
		pages:     retomadaTestPages(6),
		current:   4,
		saved:     4,
		position:  position,
		panel:     &testDisplay{},
		retomada:  retomadaLeituraEstado{},
		shelf:     &shelf{dir: dir, data: dir, selected: 0, books: []shelfBook{{path: bookPath, key: "livro", readAt: retomadaTestNow().Add(-73 * time.Hour)}}},
		integrationSync: &integrationSync{device: pairedDevice{deviceClock: deviceClock{
			BootID: retomadaTestBoot,
			Offset: &offset,
		}}},
	}
	if err := storeAnchor(r.position, r.pages[r.current].start); err != nil {
		t.Fatal(err)
	}
	return r
}

func retomadaTestPrepareAndShow(t *testing.T, r *reader, now time.Time) {
	t.Helper()
	ctx := context.Background()
	if !r.prepararRetomadaLeitura(now) {
		t.Fatal("a retomada deveria ser preparada")
	}
	if err := r.show(ctx, true); err != nil {
		t.Fatal(err)
	}
	if !r.retomada.ativa {
		t.Fatal("a retomada deveria continuar ativa depois de exibir")
	}
}

func retomadaTestPoint(area image.Rectangle) image.Point {
	return image.Pt((area.Min.X+area.Max.X)/2, (area.Min.Y+area.Max.Y)/2)
}

func TestRetomadaLeituraRegraDeTresDias(t *testing.T) {
	now := retomadaTestNow()
	clock := retomadaTestClock()
	for _, tc := range []struct {
		name string
		ref  time.Time
		want bool
	}{
		{"imediatamente antes", now.Add(-(retomadaAusenciaMinima - time.Second)), false},
		{"no limite", now.Add(-retomadaAusenciaMinima), true},
		{"depois", now.Add(-retomadaAusenciaMinima - time.Second), true},
		{"data futura", now.Add(time.Second), false},
		{"referencia zero", time.Time{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := retomadaLeituraDevida(tc.ref, now, clock, retomadaTestBoot, retomadaLeituraRegistro{}); got != tc.want {
				t.Fatalf("devida = %t, esperado %t", got, tc.want)
			}
		})
	}
	if retomadaLeituraDevida(now.Add(-retomadaAusenciaMinima), time.Time{}, clock, retomadaTestBoot, retomadaLeituraRegistro{}) {
		t.Fatal("instante zero não pode disparar a retomada")
	}
}

func TestRetomadaLeituraDataConfiabilidade(t *testing.T) {
	now := retomadaTestNow()
	ref := now.Add(-73 * time.Hour)
	for _, tc := range []struct {
		name  string
		clock deviceClock
		boot  string
		ref   time.Time
		want  bool
	}{
		{"relogio valido", retomadaTestClock(), retomadaTestBoot, ref, true},
		{"desvio aplicado", deviceClock{BootID: retomadaTestBoot, Offset: retomadaTestOffset(-30)}, retomadaTestBoot, ref, true},
		{"boot desconhecido", retomadaTestClock(), "", ref, false},
		{"outro boot", retomadaTestClock(), "outro", ref, false},
		{"sem boot no estado", deviceClock{Offset: retomadaTestOffset(0)}, retomadaTestBoot, ref, false},
		{"sem desvio", deviceClock{BootID: retomadaTestBoot}, retomadaTestBoot, ref, false},
		{"ano anterior a 2026", deviceClock{BootID: retomadaTestBoot, Offset: retomadaTestOffset(-3600)}, retomadaTestBoot, time.Date(2026, 1, 1, 0, 30, 0, 0, time.UTC), false},
		{"data futura", retomadaTestClock(), retomadaTestBoot, now.Add(time.Minute), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := retomadaLeituraDevida(tc.ref, now, tc.clock, tc.boot, retomadaLeituraRegistro{}); got != tc.want {
				t.Fatalf("devida = %t, esperado %t", got, tc.want)
			}
		})
	}
}

func TestRetomadaLeituraUmaVezEDepoisNovaAusencia(t *testing.T) {
	now := retomadaTestNow()
	r := retomadaTestReader(t, "pt")
	ref := r.shelf.books[0].readAt
	mark := retomadaLeituraRegistro{Referencia: ref, ExibidaEm: now}
	clock := retomadaTestClock()
	if retomadaLeituraDevida(ref, now.Add(time.Minute), clock, retomadaTestBoot, mark) {
		t.Fatal("descanso curto não pode repetir a retomada")
	}
	if retomadaLeituraDevida(ref, now.Add(retomadaAusenciaMinima), clock, retomadaTestBoot, mark) {
		t.Fatal("a mesma referência não pode repetir a retomada após 72 h")
	}
	if retomadaLeituraDevida(ref, now.Add(4*24*time.Hour), clock, retomadaTestBoot, mark) {
		t.Fatal("a mesma referência não pode repetir a retomada dias depois")
	}
	newRef := ref.Add(time.Hour)
	if !retomadaLeituraDevida(newRef, newRef.Add(retomadaAusenciaMinima), clock, retomadaTestBoot, mark) {
		t.Fatal("nova atividade seguida de ausência longa deve mostrar de novo")
	}
	if retomadaLeituraDevida(newRef, newRef.Add(retomadaAusenciaMinima-time.Second), clock, retomadaTestBoot, mark) {
		t.Fatal("nova atividade antes do limite não pode mostrar")
	}
}

func TestRetomadaLeituraUsaUltimaAtividadeLocal(t *testing.T) {
	now := retomadaTestNow()
	r := retomadaTestReader(t, "pt")
	older := now.Add(-100 * time.Hour)
	newer := now.Add(-73 * time.Hour)
	r.shelf.books = []shelfBook{
		{path: "a.epub", readAt: older},
		{path: "b.epub", readAt: newer},
		{path: "c.epub"},
	}
	useRetomadaTestBoot(t)
	if !r.prepararRetomadaLeitura(now) {
		t.Fatal("deveria preparar com a última atividade")
	}
	if !r.retomada.ref.Equal(newer) {
		t.Fatalf("referência = %s, esperada %s", r.retomada.ref, newer)
	}
}

func TestRetomadaLeituraNaoPreparaForaDoFluxo(t *testing.T) {
	now := retomadaTestNow()
	for _, tc := range []struct {
		name string
		edit func(*reader)
	}{
		{"biblioteca", func(r *reader) { r.reading = false }},
		{"sem livro", func(r *reader) { r.book = nil }},
		{"sem paginas", func(r *reader) { r.pages = nil }},
		{"configuracoes abertas", func(r *reader) { r.settings = settingsQuick }},
		{"posicao em recuperacao", func(r *reader) { r.positionRecovery = true }},
		{"vinculo aberto", func(r *reader) { r.bookLink = &bookLinkView{} }},
		{"abertura pendente", func(r *reader) { r.bookOpen = make(chan bookOpenResult) }},
		{"toque bloqueado", func(r *reader) { r.touchLocked = true }},
		{"pagina fora", func(r *reader) { r.current = len(r.pages) }},
		{"pagina negativa", func(r *reader) { r.current = -1 }},
		{"sem estante", func(r *reader) { r.shelf = nil }},
		{"sem atividade", func(r *reader) { r.shelf.books[0].readAt = time.Time{} }},
		{"relogio incerto", func(r *reader) { r.integrationSync.device.BootID = "outro" }},
		{"sem integracao", func(r *reader) { r.integrationSync = nil }},
		{"atividade futura", func(r *reader) { r.shelf.books[0].readAt = now.Add(time.Second) }},
		{"atividade recente", func(r *reader) { r.shelf.books[0].readAt = now.Add(-time.Hour) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useRetomadaTestBoot(t)
			r := retomadaTestReader(t, "pt")
			tc.edit(r)
			if r.prepararRetomadaLeitura(now) {
				t.Fatal("não deveria preparar a retomada")
			}
			if r.retomada.ativa {
				t.Fatal("a retomada ficou ativa")
			}
			if _, err := os.Stat(r.retomadaLeituraPath()); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("marcador não deveria existir: %v", err)
			}
		})
	}
}

func TestRetomadaLeituraMarcadorSoDepoisDeExibir(t *testing.T) {
	now := retomadaTestNow()
	useRetomadaTestBoot(t)
	r := retomadaTestReader(t, "pt")
	panel := r.panel.(*testDisplay)
	label := r.retomadaLeituraTextos()
	if label == (retomadaLeituraTextos{}) {
		t.Fatal("textos vazios")
	}
	if !r.prepararRetomadaLeitura(now) {
		t.Fatal("deveria preparar")
	}
	if _, err := os.Stat(r.retomadaLeituraPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("preparar não pode gravar o marcador: %v", err)
	}
	panel.err = errors.New("falha ao desenhar")
	if err := r.show(context.Background(), true); err == nil {
		t.Fatal("a falha de desenho deveria retornar")
	}
	if _, err := os.Stat(r.retomadaLeituraPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tela não exibida não pode gravar o marcador: %v", err)
	}
	if r.retomada.marcada {
		t.Fatal("marcador em memória não pode ser confirmado sem exibir")
	}
	panel.err = nil
	if err := r.show(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	registro := r.lerRetomadaLeitura()
	if registro.Referencia.IsZero() || !registro.ExibidaEm.Equal(now) || !r.retomada.marcada {
		t.Fatalf("marcador inesperado: %+v", registro)
	}
	if _, err := os.Stat(r.retomadaLeituraPath()); err != nil {
		t.Fatal(err)
	}
	// Depois de reabrir a memória, o mesmo marcador continua valendo.
	r.retomada = retomadaLeituraEstado{}
	if r.prepararRetomadaLeitura(now.Add(time.Hour)) {
		t.Fatal("o marcador persistido deveria impedir a repetição")
	}
	if r.prepararRetomadaLeitura(now.Add(24 * time.Hour)) {
		t.Fatal("o mesmo aviso não pode voltar no dia seguinte")
	}
	if r.prepararRetomadaLeitura(now.Add(4 * 24 * time.Hour)) {
		t.Fatal("o mesmo aviso não pode voltar após 72 h da exibição")
	}
	// Arquivo ilegível não bloqueia para sempre.
	if err := os.WriteFile(r.retomadaLeituraPath(), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if !r.prepararRetomadaLeitura(now.Add(time.Hour)) {
		t.Fatal("marcador inválido deveria ser ignorado")
	}
}

func TestRetomadaLeituraTextosETelaNosTresIdiomas(t *testing.T) {
	now := retomadaTestNow()
	for _, tc := range []struct {
		lang      string
		titulo    string
		continuar string
		voltar    string
	}{
		{"pt", "Que bom te ver", "Continuar", "Voltar duas páginas"},
		{"en", "Good to see you", "Continue", "Go back two pages"},
		{"es", "Qué bueno verte", "Continuar", "Volver dos páginas"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			r := retomadaTestReader(t, tc.lang)
			textos := r.retomadaLeituraTextos()
			if textos.titulo != tc.titulo || textos.continuar != tc.continuar || textos.voltar != tc.voltar {
				t.Fatalf("textos inesperados: %+v", textos)
			}
			if textos.mensagem == "" {
				t.Fatal("mensagem vazia")
			}
			all := textos.titulo + " " + textos.mensagem + " " + textos.continuar + " " + textos.voltar
			if strings.ContainsAny(all, "0123456789") {
				t.Fatalf("a tela não pode exibir contagem de dias: %q", all)
			}
			for _, word := range []string{"dias", "días", "days", "day", "día"} {
				if strings.Contains(strings.ToLower(all), word) {
					t.Fatalf("a tela não pode cobrar ausência (%q): %q", word, all)
				}
			}
			if measure(r.style.finishTitle, textos.titulo) > width-2*212 {
				t.Fatalf("título largo demais: %d", measure(r.style.finishTitle, textos.titulo))
			}
			if measure(r.style.action, textos.continuar) > retomadaLeituraContinuar.Dx()-48 {
				t.Fatal("rótulo Continuar não cabe")
			}
			if measure(r.style.action, textos.voltar) > retomadaLeituraVoltar.Dx()-48 {
				t.Fatal("rótulo Voltar duas páginas não cabe")
			}
			for _, rect := range []image.Rectangle{retomadaLeituraContinuar, retomadaLeituraVoltar} {
				if !rect.In(image.Rect(0, 0, width, height)) || rect.Empty() {
					t.Fatalf("alvo fora da tela: %v", rect)
				}
			}
			if retomadaLeituraContinuar.Overlaps(retomadaLeituraVoltar) {
				t.Fatal("os alvos não podem se sobrepor")
			}
			r.retomada = retomadaLeituraEstado{ativa: true, ref: now.Add(-73 * time.Hour), agora: now}
			canvas := r.screenCanvas()
			if !bytes.Equal(canvas.Pix, r.retomadaLeituraCanvas().Pix) {
				t.Fatal("a tela deve ser a retomada")
			}
			if canvas.Bounds() != image.Rect(0, 0, width, height) {
				t.Fatalf("tamanho inesperado: %v", canvas.Bounds())
			}
			r.deviceOptions.Dark = true
			dark := r.displayFrame(canvas)
			if dark.GrayAt(0, 0).Y != 255-canvas.GrayAt(0, 0).Y {
				t.Fatal("o modo escuro deve inverter a tela")
			}
		})
	}
}

func TestRetomadaLeituraNaoExpoeDadosDoLivro(t *testing.T) {
	a := retomadaTestReader(t, "pt")
	b := retomadaTestReader(t, "pt")
	b.book = &book{key: "outra-conta", title: "Outro livro privado", author: "Outra pessoa"}
	b.shelf.books[0].key = "outra-conta"
	b.shelf.books[0].path = b.bookPath
	now := retomadaTestNow()
	a.retomada = retomadaLeituraEstado{ativa: true, ref: now, agora: now}
	b.retomada = a.retomada
	if !bytes.Equal(a.baseCanvas().Pix, b.baseCanvas().Pix) {
		t.Fatal("a tela de retomada não deve mostrar dados do livro")
	}
}

func TestRetomadaLeituraContinuarMantemPosicao(t *testing.T) {
	now := retomadaTestNow()
	useRetomadaTestBoot(t)
	r := retomadaTestReader(t, "pt")
	ctx := context.Background()
	retomadaTestPrepareAndShow(t, r, now)
	if !r.session.started.IsZero() || !r.session.activity.IsZero() || r.session.pages != 0 {
		t.Fatalf("o aviso não pode creditar leitura ao acordar: %+v", r.session)
	}
	before, err := os.ReadFile(r.position)
	if err != nil {
		t.Fatal(err)
	}
	point := retomadaTestPoint(retomadaLeituraContinuar)
	// Sem o aviso, esse ponto estaria na área de avançar página.
	if point.Y < bodyArea.Min.Y || point.Y >= readingFooterTop || point.X < width/3 {
		t.Fatalf("ponto do botão fora da área de página: %v", point)
	}
	exit, err := r.touch(ctx, point)
	if err != nil || exit {
		t.Fatalf("toque em Continuar: saída=%t erro=%v", exit, err)
	}
	if r.retomada.ativa {
		t.Fatal("Continuar deve fechar o aviso")
	}
	if r.current != 4 || r.saved != 4 {
		t.Fatalf("posição alterada: atual=%d salva=%d", r.current, r.saved)
	}
	after, err := os.ReadFile(r.position)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("Continuar não deveria regravar a posição: %s", after)
	}
	if r.readingPending {
		t.Fatal("Continuar não deveria deixar salvamento pendente")
	}
	if r.session.started.IsZero() || r.session.book != r.book.key || r.session.pages != 0 ||
		r.session.first != r.pages[4].progress || r.session.latest != r.pages[4].progress {
		t.Fatalf("a sessão deveria começar na página retomada, sem creditar página pelo aviso: %+v", r.session)
	}
	started := r.session.started
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if !r.session.started.Equal(started) || r.session.first != r.pages[4].progress ||
		r.session.latest != r.pages[5].progress || r.session.pages != 1 {
		t.Fatalf("a primeira virada perdeu o início ou o avanço da sessão: %+v", r.session)
	}
	panel := r.panel.(*testDisplay)
	if len(panel.renders) != 3 || !panel.renders[1] {
		t.Fatalf("quadros inesperados: %v", panel.renders)
	}
}

func TestRetomadaLeituraVoltarDuasPaginas(t *testing.T) {
	now := retomadaTestNow()
	ctx := context.Background()
	t.Run("volta_duas_e_salva", func(t *testing.T) {
		useRetomadaTestBoot(t)
		r := retomadaTestReader(t, "pt")
		retomadaTestPrepareAndShow(t, r, now)
		if !r.session.started.IsZero() {
			t.Fatalf("o aviso não pode creditar leitura ao acordar: %+v", r.session)
		}
		point := retomadaTestPoint(retomadaLeituraVoltar)
		if point.Y < bodyArea.Min.Y || point.Y >= readingFooterTop || point.X < width/3 {
			t.Fatalf("ponto do botão fora da área de página: %v", point)
		}
		exit, err := r.touch(ctx, point)
		if err != nil || exit {
			t.Fatalf("toque em Voltar: saída=%t erro=%v", exit, err)
		}
		if r.retomada.ativa {
			t.Fatal("o aviso deveria fechar")
		}
		if r.current != 2 || r.saved != 2 {
			t.Fatalf("página = %d (salva %d), esperado 2", r.current, r.saved)
		}
		if r.viewAnchor != r.pages[2].start || r.activeAnchor() != r.pages[2].start {
			t.Fatalf("âncora inesperada: %+v", r.activeAnchor())
		}
		anchorOnDisk, err := loadAnchor(r.position)
		if err != nil {
			t.Fatal(err)
		}
		if anchorOnDisk != r.pages[2].start {
			t.Fatalf("posição salva = %+v, esperada %+v", anchorOnDisk, r.pages[2].start)
		}
		if r.readingPending {
			t.Fatal("o salvamento normal deveria concluir")
		}
		if r.session.started.IsZero() || r.session.pages != 0 ||
			r.session.first != r.pages[2].progress || r.session.latest != r.pages[2].progress {
			t.Fatalf("a sessão deveria começar na página escolhida, sem creditar página pelo aviso: %+v", r.session)
		}
		panel := r.panel.(*testDisplay)
		if len(panel.renders) != 2 || !panel.renders[1] {
			t.Fatalf("quadros inesperados: %v", panel.renders)
		}
	})
	t.Run("primeira_pagina", func(t *testing.T) {
		useRetomadaTestBoot(t)
		r := retomadaTestReader(t, "pt")
		r.current, r.saved = 0, 0
		if err := storeAnchor(r.position, r.pages[0].start); err != nil {
			t.Fatal(err)
		}
		retomadaTestPrepareAndShow(t, r, now)
		before, _ := os.ReadFile(r.position)
		if _, err := r.touch(ctx, retomadaTestPoint(retomadaLeituraVoltar)); err != nil {
			t.Fatal(err)
		}
		if r.current != 0 || r.saved != 0 || r.retomada.ativa {
			t.Fatalf("primeira página: atual=%d salva=%d ativa=%t", r.current, r.saved, r.retomada.ativa)
		}
		after, _ := os.ReadFile(r.position)
		if !bytes.Equal(before, after) {
			t.Fatal("primeira página não deveria mudar a posição")
		}
	})
	t.Run("segunda_pagina", func(t *testing.T) {
		useRetomadaTestBoot(t)
		r := retomadaTestReader(t, "pt")
		r.current, r.saved = 1, 1
		retomadaTestPrepareAndShow(t, r, now)
		if _, err := r.touch(ctx, retomadaTestPoint(retomadaLeituraVoltar)); err != nil {
			t.Fatal(err)
		}
		if r.current != 0 || r.saved != 0 {
			t.Fatalf("segunda página: atual=%d salva=%d", r.current, r.saved)
		}
	})
	t.Run("livro_de_uma_pagina", func(t *testing.T) {
		useRetomadaTestBoot(t)
		r := retomadaTestReader(t, "pt")
		r.pages = retomadaTestPages(1)
		r.current, r.saved = 0, 0
		if err := storeAnchor(r.position, r.pages[0].start); err != nil {
			t.Fatal(err)
		}
		retomadaTestPrepareAndShow(t, r, now)
		if _, err := r.touch(ctx, retomadaTestPoint(retomadaLeituraVoltar)); err != nil {
			t.Fatal(err)
		}
		if r.current != 0 || r.current < 0 || r.retomada.ativa {
			t.Fatalf("uma página: atual=%d ativa=%t", r.current, r.retomada.ativa)
		}
		if r.session.started.IsZero() || r.session.first != r.pages[0].progress || r.session.pages != 0 {
			t.Fatalf("uma página deve iniciar a sessão sem crédito de página: %+v", r.session)
		}
	})
	t.Run("mudanca_de_capitulo", func(t *testing.T) {
		useRetomadaTestBoot(t)
		r := retomadaTestReader(t, "pt")
		if r.pages[4].chapter == r.pages[2].chapter {
			t.Fatal("o caso deveria cruzar capítulo")
		}
		retomadaTestPrepareAndShow(t, r, now)
		if _, err := r.touch(ctx, retomadaTestPoint(retomadaLeituraVoltar)); err != nil {
			t.Fatal(err)
		}
		if r.current != 2 || r.pages[r.current].chapter != r.pages[2].chapter {
			t.Fatalf("página/capítulo inesperado: %d (%d)", r.current, r.pages[r.current].chapter)
		}
		got, err := loadAnchor(r.position)
		if err != nil || got != r.pages[2].start {
			t.Fatalf("âncora após capítulo: %+v, erro %v", got, err)
		}
	})
	t.Run("repaginacao_usa_paginas_atuais", func(t *testing.T) {
		useRetomadaTestBoot(t)
		r := retomadaTestReader(t, "pt")
		retomadaTestPrepareAndShow(t, r, now)
		newPages := retomadaTestPages(9)
		for i := range newPages {
			newPages[i].start = anchor{Chapter: "novo", Paragraph: i, Byte: 7}
			newPages[i].chapter = i / 3
		}
		r.pages = newPages
		r.current, r.saved = 5, 5
		if err := storeAnchor(r.position, newPages[5].start); err != nil {
			t.Fatal(err)
		}
		if _, err := r.touch(ctx, retomadaTestPoint(retomadaLeituraVoltar)); err != nil {
			t.Fatal(err)
		}
		if r.current != 3 || r.saved != 3 || r.pages[3].start != newPages[3].start {
			t.Fatalf("repaginação: atual=%d salva=%d âncora=%+v", r.current, r.saved, r.viewAnchor)
		}
		got, err := loadAnchor(r.position)
		if err != nil || got != newPages[3].start {
			t.Fatalf("posição salva após repaginação = %+v, erro %v", got, err)
		}
	})
}

func TestRetomadaLeituraConsomeEntrada(t *testing.T) {
	now := retomadaTestNow()
	useRetomadaTestBoot(t)
	r := retomadaTestReader(t, "pt")
	ctx := context.Background()
	retomadaTestPrepareAndShow(t, r, now)
	panel := r.panel.(*testDisplay)
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if err := r.turn(ctx, -1); err != nil {
		t.Fatal(err)
	}
	if r.current != 4 || len(panel.renders) != 1 {
		t.Fatalf("botões físicos mudaram a página: %d, quadros=%d", r.current, len(panel.renders))
	}
	if _, err := r.touch(ctx, image.Pt(width/2, 700)); err != nil {
		t.Fatal(err)
	}
	if r.current != 4 || !r.retomada.ativa || len(panel.renders) != 1 {
		t.Fatalf("toque fora dos botões deveria ser consumido: %d, ativa=%t, quadros=%d", r.current, r.retomada.ativa, len(panel.renders))
	}
	consumed, err := r.settingsGesture(ctx, image.Pt(900, 700), image.Pt(500, 700))
	if err != nil || !consumed {
		t.Fatalf("gesto horizontal deveria ser consumido: %t, %v", consumed, err)
	}
	if r.current != 4 || len(panel.renders) != 1 || !r.retomada.ativa {
		t.Fatalf("gesto horizontal mudou a página ou fechou o aviso: %d, %t", r.current, r.retomada.ativa)
	}
}

func TestRetomadaLeituraBloqueiaRodapeBiblioteca(t *testing.T) {
	now := retomadaTestNow()
	useRetomadaTestBoot(t)
	r := retomadaTestReader(t, "pt")
	ctx := context.Background()
	point := retomadaTestPoint(readingHomeArea)
	if !point.In(readingHomeArea) {
		t.Fatalf("ponto fora do alvo da Biblioteca: %v em %v", point, readingHomeArea)
	}
	if !r.libraryFooterPress(point) {
		t.Fatal("sem o aviso, o rodapé da Biblioteca deve continuar normal")
	}
	retomadaTestPrepareAndShow(t, r, now)
	if r.libraryFooterPress(point) {
		t.Fatal("o aviso deve bloquear o botão Biblioteca do rodapé")
	}
	if _, err := r.touch(ctx, point); err != nil {
		t.Fatal(err)
	}
	if !r.reading || !r.retomada.ativa || r.current != 4 {
		t.Fatalf("o toque na Biblioteca passou por baixo do aviso: leitura=%t ativa=%t página=%d", r.reading, r.retomada.ativa, r.current)
	}
	r.encerrarRetomadaLeitura()
	if !r.libraryFooterPress(point) {
		t.Fatal("fechado o aviso, o rodapé da Biblioteca volta ao normal")
	}
}

func TestRetomadaLeituraClassificaDespertar(t *testing.T) {
	due := retomadaTestNow()
	for _, tc := range []struct {
		name        string
		armado      bool
		due, now    time.Time
		entrada     bool
		wantAlarm   bool
		wantRetomar bool
	}{
		{"limitrofe antes", true, due, due.Add(-retomadaJanelaAntesAlarme), false, true, false},
		{"fora antes", true, due, due.Add(-retomadaJanelaAntesAlarme - time.Second), false, false, true},
		{"no atraso", true, due, due.Add(10 * time.Second), false, true, false},
		{"limitrofe depois", true, due, due.Add(retomadaJanelaAposAlarme), false, true, false},
		{"fora depois", true, due, due.Add(retomadaJanelaAposAlarme + time.Second), false, false, true},
		{"pessoa presente", true, due, due.Add(10 * time.Second), true, false, true},
		{"nao armado", false, due, due, false, false, true},
		{"sem hora", true, time.Time{}, due, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			alarm := despertarPorAlarme(tc.armado, tc.due, tc.now, tc.entrada)
			if alarm != tc.wantAlarm {
				t.Fatalf("alarme = %t, esperado %t", alarm, tc.wantAlarm)
			}
			if retomada := despertarParaRetomada(false, false, alarm, tc.entrada); retomada != tc.wantRetomar {
				t.Fatalf("retomada = %t, esperado %t", retomada, tc.wantRetomar)
			}
		})
	}
	if despertarParaRetomada(true, false, false, true) {
		t.Fatal("retorno do USB não é retomada")
	}
	if despertarParaRetomada(false, true, false, true) {
		t.Fatal("ejeção do USB não é retomada")
	}
}

func TestRetomadaLeituraDoisSinaisDoMesmoDespertar(t *testing.T) {
	now := retomadaTestNow()
	due := now.Add(30 * time.Minute)
	// O RTC pode acordar antes de a pessoa tocar, ou a entrada da pessoa
	// pode chegar antes da saída efetiva do descanso.
	alarme := despertarPorAlarme(true, due, due.Add(2*time.Second), false)
	if !alarme {
		t.Fatal("o primeiro sinal sem entrada deve ser alarme")
	}
	if despertarParaRetomada(false, false, alarme, false) {
		t.Fatal("o alarme sozinho não pode abrir a retomada")
	}
	if despertarPorAlarme(true, due, due.Add(3*time.Second), true) {
		t.Fatal("a entrada da pessoa no mesmo despertar deve classificar como pessoa")
	}
	if !despertarParaRetomada(false, false, alarme, true) {
		t.Fatal("a pessoa presente no mesmo despertar deve abrir a retomada")
	}
	outBefore := despertarPorAlarme(true, due, due.Add(time.Second), true)
	if outBefore || !despertarParaRetomada(false, false, outBefore, true) {
		t.Fatal("a ordem inversa dos sinais também deve abrir a retomada quando há pessoa")
	}
}

type retomadaTimeRaw struct {
	wall uint64
	ext  int64
	loc  *time.Location
}

// Desloca só o relógio de parede, mantendo o mesmo relógio monotônico,
// como acontece no Linux quando o aparelho fica suspenso.
func retomadaWallOnly(t time.Time, delta time.Duration) time.Time {
	raw := *(*retomadaTimeRaw)(unsafe.Pointer(&t))
	const hasMonotonic = uint64(1) << 63
	if raw.wall&hasMonotonic == 0 {
		return t.Add(delta)
	}
	seconds := (raw.wall >> 30) & ((uint64(1) << 33) - 1)
	seconds = uint64(int64(seconds) + int64(delta/time.Second))
	raw.wall = hasMonotonic | (seconds << 30) | (raw.wall & ((uint64(1) << 30) - 1))
	var shifted time.Time
	*(*retomadaTimeRaw)(unsafe.Pointer(&shifted)) = raw
	return shifted
}

func TestRetomadaLeituraRelogioDeParede(t *testing.T) {
	alarmAt := time.Now()
	later := retomadaWallOnly(alarmAt, 72*time.Hour)
	if wall := later.Round(0).Sub(alarmAt.Round(0)); wall != 72*time.Hour {
		t.Fatalf("relógio de parede deslocado em %s, esperado 72h", wall)
	}
	if mono := later.Sub(alarmAt); mono >= time.Minute {
		t.Fatalf("o teste precisa dos relógios divergentes, monotônico = %s", mono)
	}
	if alarmeDoDespertar(alarmAt, later) {
		t.Fatal("o alarme suprimiu a retomada depois de 72h no relógio de parede")
	}
	clock := retomadaTestClock()
	if !retomadaLeituraDevida(alarmAt, later, clock, retomadaTestBoot, retomadaLeituraRegistro{}) {
		t.Fatal("72h de parede com o monotônico parado deveriam abrir a retomada")
	}
	before := retomadaWallOnly(alarmAt, retomadaAusenciaMinima-time.Second)
	if retomadaLeituraDevida(alarmAt, before, clock, retomadaTestBoot, retomadaLeituraRegistro{}) {
		t.Fatal("antes de 72h no relógio de parede não pode abrir a retomada")
	}
}

func TestRetomadaLeituraAlarmeNaoFicaPreso(t *testing.T) {
	now := retomadaTestNow()
	due := now.Add(30 * time.Minute)
	// Alarme isolado: sincroniza e o aparelho volta a dormir sem sair do
	// descanso. Dias depois a pessoa abre a capa, sem tecla nem toque.
	alarmAt := due.Add(2 * time.Second)
	if !despertarPorAlarme(true, due, alarmAt, false) {
		t.Fatal("o despertar do alarme deveria ser classificado como alarme")
	}
	restAlarmWake := alarmAt
	if !alarmeDoDespertar(restAlarmWake, alarmAt.Add(time.Second)) {
		t.Fatal("o próprio despertar do alarme continua suprimindo o aviso")
	}
	personNow := alarmAt.Add(72 * time.Hour)
	alarm := alarmeDoDespertar(restAlarmWake, personNow)
	if alarm {
		t.Fatal("o sinal do alarme ficou preso até o despertar da pessoa")
	}
	if !despertarParaRetomada(false, false, alarm, false) {
		t.Fatal("a pessoa que abre a capa dias depois deve receber a retomada")
	}
	if !alarmeDoDespertar(alarmAt, alarmAt.Add(retomadaJanelaAposAlarme)) {
		t.Fatal("o limite da janela do próprio alarme ainda vale")
	}
	if alarmeDoDespertar(alarmAt, alarmAt.Add(retomadaJanelaAposAlarme+time.Nanosecond)) {
		t.Fatal("fora da janela do próprio alarme não pode suprimir")
	}
	agora := alarmAt.Add(retomadaJanelaAposAlarme + time.Second)
	for _, stale := range []time.Time{
		{},
		alarmAt.Add(-time.Second),
		alarmAt.Add(-time.Nanosecond),
	} {
		if alarmeDoDespertar(stale, agora) {
			t.Fatalf("sinal de alarme vencido ou inválido ainda suprimiu: %s", stale)
		}
	}
}
