package main

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestHifenizacaoEscolheIdiomaDoEPUB(t *testing.T) {
	volume := &book{language: "en-US"}
	for _, item := range []struct {
		chapterLanguage, word string
		expected              []int
	}{
		{"", "table", []int{2}},
		{"es-MX", "biblioteca", []int{2, 6, 8}},
		{"pt", "transparência", []int{5, 7, 11}},
	} {
		patterns := volume.hyphenation(chapter{language: item.chapterLanguage}, defaultReadingOptions)
		if patterns == nil {
			t.Fatalf("faltam padrões para o capítulo %q", item.chapterLanguage)
		}
		if got := patterns.breaks(item.word); !slices.Equal(got, item.expected) {
			t.Fatalf("%s: cortes %v; esperados %v", item.word, got, item.expected)
		}
	}
	if got := volume.hyphenation(chapter{language: "fr"}, defaultReadingOptions); got != nil {
		t.Fatal("um idioma sem padrões não deve herdar os padrões de outro idioma")
	}
}

func TestPreferenciaDeDesligarHifenizacao(t *testing.T) {
	volume := &book{language: "en"}
	options := defaultReadingOptions
	if err := json.Unmarshal([]byte(`{"tamanho":44,"sem_hifenizacao":true}`), &options); err != nil {
		t.Fatal(err)
	}
	if volume.hyphenation(chapter{}, options) != nil {
		t.Fatal("a preferência desligada não deve aplicar padrões")
	}
	if options.pageLayout() == defaultReadingOptions.pageLayout() {
		t.Fatal("mudar a preferência precisa recalcular a paginação")
	}
}
