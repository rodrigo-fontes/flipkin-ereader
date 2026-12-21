package main

import (
	"strings"
	"testing"
)

func TestHifenizacaoLimitaLetrasAcentuadasEmRunas(t *testing.T) {
	word := strings.Repeat("computação", 10)
	if len(word) <= 100 || len(hyphenDictionaries["pt"]().breaks(word)) == 0 {
		t.Fatal("a palavra de 100 letras deve ser hifenizável mesmo com mais de 100 bytes")
	}
	if cuts := hyphenDictionaries["pt"]().breaks(word + "a"); len(cuts) != 0 {
		t.Fatal("uma palavra com mais de 100 letras não deve ser hifenizada")
	}
}
