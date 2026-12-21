package main

import (
	"bytes"
	"context"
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
	last := r.session.last
	if last.Book != "teste" || last.Minutes != 3 || last.Account != "" || last.TodaySecs != 0 {
		t.Fatalf("sessão local inesperada: %+v", last)
	}
	if !readSessionSummary(r.data).Ended.IsZero() {
		t.Fatal("sessão sem vínculo foi persistida")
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

func TestSessionTimeoutPersistsAndCapsAfterInactivity(t *testing.T) {
	if (deviceOptions{}).sessionIdleLimit() != 5*time.Minute ||
		(deviceOptions{SessionIdleMin: 999}).sessionIdleLimit() != 5*time.Minute {
		t.Fatal("preferência ausente ou inválida deve usar cinco minutos")
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{data: t.TempDir(), style: style, labels: translations["pt"], language: "pt",
		panel: &testDisplay{}, reading: true, book: &book{key: "teste"}, settings: settingsReading}
	ctx := context.Background()
	if err := r.touchSettings(ctx, deviceControlArea(6).Min); err != nil || r.settings != settingsSessionIdle {
		t.Fatalf("o ajuste deve abrir a seleção de inatividade: %v", err)
	}
	if err := r.touchSettings(ctx, settingsRow(3).Min); err != nil || r.settings != settingsReading {
		t.Fatalf("a escolha deve salvar e voltar aos controles de leitura: %v", err)
	}
	if prefs := loadReaderPreferences(r.data); prefs.Device.sessionIdleLimit() != 10*time.Minute {
		t.Fatal("a escolha de dez minutos deve ser restaurada na próxima abertura")
	}

	start := time.Date(2026, 12, 18, 18, 0, 0, 0, time.UTC)
	r.trackReadingSession(start)
	r.expireReadingSession(start.Add(9 * time.Minute))
	if r.session.started.IsZero() {
		t.Fatal("a sessão ainda deve estar ativa com nove minutos")
	}
	r.finishReadingSession(start.Add(25 * time.Minute))
	last := r.session.last
	if last.Minutes != 10 || !last.Ended.Equal(start.Add(10*time.Minute)) {
		t.Fatalf("o término depois de uma suspensão deve respeitar o limite: %+v", last)
	}
}
