package main

import (
	"reflect"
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
	if got := searchBook(volume, "  cafe "); !reflect.DeepEqual(got, want) {
		t.Fatalf("ocorrências = %+v; esperado %+v", got, want)
	}
	if got := searchBook(volume, "CAFÉ e CAFÉ"); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("busca por expressão = %+v", got)
	}
	if got := searchBook(volume, " "); len(got) != 0 {
		t.Fatalf("busca vazia encontrou %+v", got)
	}
}
