package main

import (
	"context"
	"errors"
	"image"
	"strings"
	"time"
)

var (
	voicePlay    = image.Rect(margin, 526, right, 646)
	voiceCheck   = image.Rect(margin, 670, right, 790)
	errVoiceSink = errors.New("Bluetooth audio sink unavailable")
)

type voiceBackend struct {
	ready func(context.Context) error
	speak func(context.Context, string, string) error
}

type readingVoice struct {
	backend          *voiceBackend
	work             <-chan readingVoiceResult
	cancel           context.CancelFunc
	checked, playing bool
	err              error
}

type readingVoiceResult struct {
	playing bool
	err     error
}

func (r *reader) readingVoiceLabel() string {
	return r.pairingText("Ouvir esta página", "Listen to this page", "Escuchar esta página")
}

func (r *reader) openReadingVoice(ctx context.Context) error {
	r.settings = settingsReadingVoice
	r.voice.checked, r.voice.err = false, nil
	return r.checkReadingVoice(ctx)
}

func (r *reader) checkReadingVoice(ctx context.Context) error {
	if r.voice.backend == nil {
		return r.show(ctx, false)
	}
	return r.startReadingVoice(ctx, false, r.voice.backend.ready)
}

func (r *reader) startReadingVoice(ctx context.Context, playing bool, action func(context.Context) error) error {
	r.cancelReadingVoice()
	// A primeira verificação também prepara o pacote de voz na RAM.
	duration := 15 * time.Second
	if playing {
		duration = 2 * time.Minute
	}
	background, cancel := context.WithTimeout(ctx, duration)
	results := make(chan readingVoiceResult, 1)
	r.voice.work, r.voice.cancel, r.voice.playing = results, cancel, playing
	if err := r.show(ctx, false); err != nil {
		r.cancelReadingVoice()
		return err
	}
	go func() {
		results <- readingVoiceResult{playing, action(background)}
	}()
	return nil
}

func (r *reader) cancelReadingVoice() {
	if r.voice.cancel != nil {
		r.voice.cancel()
	}
	r.voice.work, r.voice.cancel, r.voice.playing = nil, nil, false
}

func (r *reader) finishReadingVoice(ctx context.Context, result readingVoiceResult, redraw bool) error {
	r.cancelReadingVoice()
	if r.settings != settingsReadingVoice {
		return nil
	}
	r.voice.err = result.err
	r.voice.checked = result.err == nil || result.playing && !errors.Is(result.err, errVoiceSink)
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}

func (r *reader) visibleReadingText() string {
	if r.book == nil || r.current < 0 || r.current >= len(r.pages) {
		return ""
	}
	page := r.pages[r.current]
	chapter := r.book.chapters[page.chapter]
	var text strings.Builder
	lastParagraph, lastEnd := -1, 0
	for _, row := range page.lines {
		at := row.at
		if !chapter.containsAnchor(at) {
			continue
		}
		paragraph := chapter.paragraphs[at.Paragraph]
		start, end := at.Byte, min(row.sourceEnd, len(paragraph))
		if lastParagraph == at.Paragraph {
			start = lastEnd
		}
		if end <= start {
			continue
		}
		if lastParagraph != at.Paragraph && text.Len() != 0 {
			text.WriteByte('\n')
		}
		text.WriteString(paragraph[start:end])
		lastParagraph, lastEnd = at.Paragraph, end
	}
	return strings.TrimSpace(strings.ReplaceAll(text.String(), "\u00ad", ""))
}

func (r *reader) readingVoiceLanguage() string {
	chapter := r.book.chapters[r.pages[r.current].chapter]
	for _, value := range []string{chapter.language, r.book.language, r.language, "en"} {
		tag := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "_", "-"))
		base, region, _ := strings.Cut(tag, "-")
		if base == "pt" {
			if region == "pt" {
				return "pt"
			}
			return "pt-br"
		}
		if len(base) >= 2 && len(base) <= 3 && strings.Trim(base, "abcdefghijklmnopqrstuvwxyz") == "" {
			return base
		}
	}
	return "en"
}

func (r *reader) readingVoiceCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style := blank(), r.listTypography()
	text, voice := r.pairingText, r.voice
	paintSettingsHeader(canvas, style, r.readingVoiceLabel())
	status := text("O áudio usa a saída Bluetooth conectada.", "Audio uses the connected Bluetooth output.", "El audio usa la salida Bluetooth conectada.")
	switch {
	case voice.playing:
		status = text("Reproduzindo a página…", "Playing this page…", "Reproduciendo esta página…")
	case voice.work != nil:
		status = text("Verificando a saída de áudio…", "Checking audio output…", "Comprobando la salida de audio…")
	case voice.backend == nil:
		status = text("A voz offline não está disponível neste Reader.", "Offline voice is unavailable on this Reader.", "La voz sin conexión no está disponible en este Reader.")
	case errors.Is(voice.err, errVoiceSink):
		status = text("Conecte fones Bluetooth e verifique novamente.", "Connect Bluetooth headphones and check again.", "Conecta auriculares Bluetooth y vuelve a comprobar.")
	case voice.err != nil:
		status = text("Não foi possível reproduzir esta página.", "Couldn't play this page.", "No se pudo reproducir esta página.")
	case r.visibleReadingText() == "":
		status = text("Esta página não tem texto disponível para ouvir.", "There's no readable text on this page.", "No hay texto disponible para escuchar en esta página.")
	}
	for i, row := range clippedLines(style.detail, status, right-margin) {
		write(canvas, style.detail, margin, 284+i*52, row, ink)
	}
	if voice.playing {
		primaryButton(canvas, style.action, voicePlay, text("Parar", "Stop", "Detener"), pressed == voicePlay)
	} else if voice.checked && voice.work == nil && r.visibleReadingText() != "" {
		primaryButton(canvas, style.action, voicePlay, text("Reproduzir", "Play", "Reproducir"), pressed == voicePlay)
	}
	if voice.backend != nil && voice.work == nil {
		centeredButton(canvas, style.ui, voiceCheck, text("Verificar áudio", "Check audio", "Comprobar audio"), pressed == voiceCheck)
	}
	footer(canvas, style, text("Voltar ao livro", "Back to book", "Volver al libro"), pressed == footerArea)
	return canvas
}

func (r *reader) touchReadingVoice(ctx context.Context, point image.Point) error {
	voice := &r.voice
	switch {
	case point.In(footerArea):
		r.cancelReadingVoice()
		r.settings = settingsClosed
		return r.show(ctx, false)
	case point.In(voicePlay) && voice.playing:
		r.cancelReadingVoice()
		return r.show(ctx, false)
	case point.In(voicePlay) && voice.backend != nil && voice.checked && voice.work == nil:
		if page := r.visibleReadingText(); page != "" {
			lang, speak := r.readingVoiceLanguage(), voice.backend.speak
			return r.startReadingVoice(ctx, true, func(ctx context.Context) error {
				return speak(ctx, page, lang)
			})
		}
	case point.In(voiceCheck) && voice.backend != nil && voice.work == nil:
		return r.checkReadingVoice(ctx)
	}
	return nil
}

func readBluetoothSink(output string) (string, error) {
	var sink string
	for row := range strings.SplitSeq(output, "\n") {
		fields := strings.Fields(row)
		if len(fields) < 2 || !strings.HasPrefix(fields[1], "bluez_sink.") && !strings.HasPrefix(fields[1], "bluez_output.") {
			continue
		}
		if sink != "" {
			return "", errVoiceSink
		}
		sink = fields[1]
	}
	if sink == "" {
		return "", errVoiceSink
	}
	return sink, nil
}
