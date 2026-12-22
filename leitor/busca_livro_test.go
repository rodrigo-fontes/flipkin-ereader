package main

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestBuscaNoLivroConservaAsAncorasDoEPUB(t *testing.T) {
	first := "Pedra, CAFÉ e cafe\u0301 no cais."
	second := "Já saiu outro café depois."
	volume := &book{chapters: []chapter{
		{href: "um.xhtml", paragraphs: []string{first}},
		{href: "dois.xhtml", paragraphs: []string{"Sem resultado.", second}},
	}}
	want := []bookSearchHit{
		{anchor{"um.xhtml", 0, len("Pedra, ")}, 0},
		{anchor{"um.xhtml", 0, len("Pedra, CAFÉ e ")}, 0},
		{anchor{"dois.xhtml", 1, len("Já saiu outro ")}, 1},
	}
	hits := func(query string) []bookSearchHit {
		return searchBookPage(context.Background(), volume, query, bookSearchCursor{}).hits
	}
	if got := hits("  cafe "); !reflect.DeepEqual(got, want) {
		t.Fatalf("ocorrências = %+v; esperado %+v", got, want)
	}
	if got := hits("CAFÉ e CAFÉ"); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("busca por expressão = %+v", got)
	}
	if got := hits(" "); len(got) != 0 {
		t.Fatalf("busca vazia encontrou %+v", got)
	}
}

func TestBuscaNoLivroPaginaParagrafoLongoEPodeCancelar(t *testing.T) {
	volume := &book{chapters: []chapter{{href: "c.xhtml", paragraphs: []string{strings.Repeat("á", 1<<20)}}}}
	ctx := context.Background()
	first := searchBookPage(ctx, volume, "a", bookSearchCursor{})
	if len(first.hits) != bookSearchPerScreen || first.next == nil {
		t.Fatalf("a primeira página deve guardar só seis ocorrências: %+v", first)
	}
	second := searchBookPage(ctx, volume, "a", *first.next)
	if len(second.hits) != bookSearchPerScreen || second.hits[0].position.Byte != bookSearchPerScreen*len("á") {
		t.Fatal("o cursor repetiu ou pulou ocorrências")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if got := searchBookPage(cancelled, volume, "zzz", bookSearchCursor{}); len(got.hits) != 0 || got.next != nil {
		t.Fatal("uma busca já cancelada não deve produzir resultados")
	}
}

func TestBuscaIgnoraHifenOpcionalSemDeslocarAncoras(t *testing.T) {
	const word = "compo\u00adsição"
	volume := &book{chapters: []chapter{{href: "c.xhtml", paragraphs: []string{strings.Repeat(word+" ", bookSearchPerScreen+1) + "compo-sição"}}}}
	for _, query := range []string{"composicao", word} {
		first := searchBookPage(t.Context(), volume, query, bookSearchCursor{})
		if len(first.hits) != bookSearchPerScreen || first.next == nil {
			t.Fatal("a busca não encontrou todas as ocorrências")
		}
		second := searchBookPage(t.Context(), volume, query, *first.next)
		if len(second.hits) != 1 || second.hits[0].position.Byte != bookSearchPerScreen*len(word+" ") {
			t.Fatalf("âncora incorreta ou hífen visível ignorado: %+v", second)
		}
	}
}
