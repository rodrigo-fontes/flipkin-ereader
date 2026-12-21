package main

import (
	"testing"
	"time"
)

func TestFocoMedeAlvoLocalEEncerraComSessao(t *testing.T) {
	start := time.Date(2026, time.December, 19, 1, 0, 0, 0, time.UTC)
	r := reader{labels: translations["pt"], focus: readingFocus{started: start, minutes: 10}}
	for _, tc := range []struct {
		elapsed time.Duration
		label   string
	}{
		{-time.Minute, "Foco · 0 / 10 min"},
		{5*time.Minute + 10*time.Second, "Foco · 5 / 10 min"},
		{11 * time.Minute, "Foco · Alvo atingido"},
	} {
		if got := r.focusFooter(start.Add(tc.elapsed)); got != tc.label {
			t.Errorf("rodapé com %v = %q; esperado %q", tc.elapsed, got, tc.label)
		}
	}
	r.finishReadingSession(start.Add(time.Minute))
	if r.focus.active() {
		t.Fatal("o modo Foco deve encerrar junto com a sessão local")
	}
}
