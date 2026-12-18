package main

import (
	"bytes"
	"testing"
	"time"
)

func TestSessionClockAndDiscreetSleep(t *testing.T) {
	now := time.Date(2026, 12, 18, 18, 0, 0, 0, time.UTC)
	r := reader{data: t.TempDir(), reading: true, book: &book{key: "teste", title: "Título privado"}}
	r.trackReadingSession(now)
	r.finishReadingSession(now.Add(40 * time.Second))
	if !r.session.last.Ended.IsZero() {
		t.Fatal("sessões de menos de um minuto precisam ser ignoradas")
	}
	r.trackReadingSession(now.Add(time.Minute))
	r.trackReadingSession(now.Add(3 * time.Minute))
	r.finishReadingSession(now.Add(4 * time.Minute))
	last := readSessionSummary(r.data)
	if last.Book != "teste" || last.Minutes != 3 || last.Account != "" || last.TodaySecs != 0 {
		t.Fatalf("sessão local inesperada: %+v", last)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r.style, r.language, r.labels = style, "pt", translations["pt"]
	r.deviceOptions.RestMode = restDiscrete
	if !bytes.Equal(r.sleepCanvas().Pix, r.standardSleepCanvas().Pix) {
		t.Fatal("o modo discreto deve mostrar o descanso sem dados da sessão")
	}
}
