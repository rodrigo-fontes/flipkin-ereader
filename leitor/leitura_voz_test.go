package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestAudioSoSelecionaSaidaBluetoothUnica(t *testing.T) {
	local := "1 alsa.example module IDLE\n"
	fones := "2 bluez_sink.example.a2dp_sink module SUSPENDED\n"
	if got, err := readBluetoothSink(local + fones); err != nil || got != "bluez_sink.example.a2dp_sink" {
		t.Fatalf("saída válida: %q, %v", got, err)
	}
	for _, output := range []string{local, local + fones + "3 bluez_output.second module IDLE\n"} {
		if got, err := readBluetoothSink(output); got != "" || !errors.Is(err, errVoiceSink) {
			t.Fatalf("saída não confirmada: %q, %v", got, err)
		}
	}
}

func TestLeituraEmVozAltaUsaPaginaVisivelSemMudarPosicao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	paragraph := "Antes depois novamente."
	section := chapter{href: "cap", language: "pt-BR", paragraphs: []string{paragraph}}
	r := reader{style: style, labels: translations["pt"], reading: true, panel: &testDisplay{}}
	r.book = &book{chapters: []chapter{section}}
	first := anchor{Chapter: "cap"}
	second := anchor{Chapter: "cap", Byte: len("Antes ")}
	r.pages = []page{{
		chapter: 0,
		start:   first,
		lines:   []line{{at: first, sourceEnd: len("Antes")}, {at: second, sourceEnd: len(paragraph)}},
	}}
	ctx := context.Background()
	spoken := make(chan string, 1)
	r.voice.backend = &voiceBackend{
		ready: func(context.Context) error { return nil },
		speak: func(_ context.Context, text, lang string) error {
			spoken <- strings.Join([]string{lang, text}, " ")
			return nil
		},
	}
	if err := r.openReadingVoice(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.touchReadingVoice(ctx, voicePlay.Min); err != nil || r.voice.playing {
		t.Fatal("a reprodução deve aguardar a confirmação de áudio")
	}
	if err := r.finishReadingVoice(ctx, <-r.voice.work, true); err != nil {
		t.Fatal(err)
	}
	if err := r.touchReadingVoice(ctx, voicePlay.Min); err != nil {
		t.Fatal(err)
	}
	if got := <-spoken; got != "pt-br "+paragraph {
		t.Fatalf("texto para a voz: %q", got)
	}
	if err := r.finishReadingVoice(ctx, <-r.voice.work, true); err != nil {
		t.Fatal(err)
	}
	if err := r.touchReadingVoice(ctx, footerArea.Min); err != nil {
		t.Fatal(err)
	}
	if r.activeAnchor() != first || r.settings != settingsClosed {
		t.Fatal("o áudio deve preservar a posição e voltar ao livro")
	}
}
