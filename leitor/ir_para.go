package main

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"
)

var (
	jumpPageMode    = image.Rect(margin, 245, 336, 354)
	jumpPercentMode = image.Rect(352, 245, 616, 354)
	jumpChapters    = image.Rect(632, 245, 896, 354)
	jumpFolds       = image.Rect(912, 245, right, 354)
	jumpExtras      = image.Rect(margin+10, 361, 600, 428)
	jumpVoice       = image.Rect(margin, 1312, right, 1372)
	jumpReminder    = image.Rect(616, 361, right-10, 428)
	jumpNotebook    = image.Rect(832, 1512, right, 1632)
	jumpReturn      = image.Rect(margin, 1512, 432, 1632)
	jumpInput       = image.Rect(margin, 435, right, 566)
	jumpInputRegion = image.Rect(margin, 435, right, 672)
	jumpCancel      = image.Rect(margin, 1378, width/2-12, 1492)
	jumpConfirm     = image.Rect(width/2+12, 1378, right, 1492)
)

type jumpForm struct {
	percent bool
	value   string
	invalid bool
}

func jumpLabel(labels words) string {
	return shelfText(labels, "Ir para", "Go to", "Ir a")
}

func jumpKeys(visit func(string, image.Rectangle)) {
	keys := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", ".", "0", "⌫"}
	column := (right - margin - 32) / 3
	for i, key := range keys {
		x := margin + i%3*(column+16)
		y := 695 + i/3*158
		visit(key, image.Rect(x, y, x+column, y+138))
	}
}

func (r *reader) paintJumpInput(canvas *image.Gray) {
	form, style := r.readingJump, r.style
	rect(canvas, jumpInputRegion, white)
	rect(canvas, jumpInput, ink)
	rect(canvas, jumpInput.Inset(3), white)
	value := form.value
	if form.percent && r.language != "en" {
		value = strings.ReplaceAll(value, ".", ",")
	}
	write(canvas, style.action, jumpInput.Min.X+32, 519, value+"|", ink)
	if form.percent {
		write(canvas, style.action, jumpInput.Max.X-76, 519, "%", muted)
	}
	if form.invalid {
		hint := fmt.Sprintf(shelfText(r.labels, "Digite uma página de 1 a %d.", "Enter a page from 1 to %d.", "Escribe una página del 1 al %d."), len(r.pages))
		if form.percent {
			hint = shelfText(r.labels, "Digite uma porcentagem de 0 a 100.", "Enter a percentage from 0 to 100.", "Escribe un porcentaje del 0 al 100.")
		}
		write(canvas, style.ui, jumpInput.Min.X, 634, hint, ink)
	}
}

func (r *reader) jumpCanvas() *image.Gray {
	canvas := blank()
	style := r.style
	paintSettingsHeader(canvas, style, jumpLabel(r.labels))
	paintTextChoice(canvas, style, jumpPageMode, shelfText(r.labels, "Página", "Page", "Página"), !r.readingJump.percent, image.Rectangle{})
	paintTextChoice(canvas, style, jumpPercentMode, shelfText(r.labels, "Porcentagem", "Percentage", "Porcentaje"), r.readingJump.percent, image.Rectangle{})
	centeredButton(canvas, style.ui, jumpChapters, r.pairingText("Sumário", "Contents", "Índice"), false)
	centeredButton(canvas, style.ui, jumpFolds, r.pairingText("Dobras", "Bookmarks", "Marcadores"), false)
	if r.bookPath != "" {
		if !isPlainTextBook(r.bookPath) {
			centeredButton(canvas, style.settingsDetail, jumpExtras, r.epubExtrasLabel(), false)
		}
		centeredButton(canvas, style.settingsDetail, jumpReminder, r.reminderLabel(), false)
	}
	r.paintJumpInput(canvas)
	jumpKeys(func(key string, area image.Rectangle) {
		if key == "⌫" {
			key = shelfText(r.labels, "Apagar", "Delete", "Borrar")
		}
		if key == "." {
			if !r.readingJump.percent {
				return
			}
			if r.language != "en" {
				key = ","
			}
		}
		centeredButton(canvas, style.action, area, key, false)
	})
	if r.voice.backend != nil && r.reading && r.book != nil {
		centeredButton(canvas, style.settingsDetail, jumpVoice, r.readingVoiceLabel(), false)
	}
	centeredButton(canvas, style.action, jumpCancel, r.labels.cancel, false)
	primaryButton(canvas, style.action, jumpConfirm, jumpLabel(r.labels), false)
	if r.jumpOrigin != nil {
		centeredButton(canvas, style.ui, jumpReturn, r.pairingText("Voltar ao trecho", "Return to passage", "Volver al pasaje"), false)
	}
	centeredButton(canvas, style.ui, jumpFocus, r.focusLabel(), false)
	centeredButton(canvas, style.ui, jumpNotebook, r.notebookLabel(), false)
	return canvas
}

func parseJumpPercent(value string) (readingProgress, bool) {
	if value == "" {
		return 0, false
	}
	integer, fraction, hasFraction := strings.Cut(value, ".")
	whole, err := strconv.Atoi(integer)
	if err != nil || whole < 0 || whole > 100 {
		return 0, false
	}
	progress := whole * 100
	if hasFraction {
		if len(fraction) == 0 || len(fraction) > 2 {
			return 0, false
		}
		hundredths, err := strconv.Atoi(fraction)
		if err != nil || hundredths < 0 {
			return 0, false
		}
		if len(fraction) == 1 {
			hundredths *= 10
		}
		progress += hundredths
	}
	return readingProgress(progress), progress <= fullReadingProgress
}

func (r *reader) jumpTarget(form jumpForm) (int, anchor, bool) {
	if form.percent {
		progress, ok := parseJumpPercent(form.value)
		if !ok {
			return 0, anchor{}, false
		}
		if progress == fullReadingProgress {
			last := len(r.pages) - 1
			return last, r.pages[last].start, true
		}
		chapter, at, _ := r.book.anchorForProgress(progress)
		next := findPageInChapter(r.pages, chapter, at)
		return next, at, next >= 0
	}
	number, err := strconv.Atoi(form.value)
	if err != nil || number < 1 || number > len(r.pages) {
		return 0, anchor{}, false
	}
	return number - 1, r.pages[number-1].start, true
}

func (r *reader) jumpToReadingAnchor(ctx context.Context, page int, at anchor) error {
	origin := r.activeAnchor()
	if origin != at {
		r.jumpOrigin = &origin
	}
	return r.finishReadingJump(ctx, page, at)
}

func (r *reader) finishReadingJump(ctx context.Context, page int, at anchor) error {
	r.readingAnchorPending = r.readingAnchorPending || r.activeAnchor() != at
	r.current, r.viewAnchor = page, at
	r.settings, r.readingJump = settingsClosed, jumpForm{}
	return r.showAndSave(ctx, true)
}

func (r *reader) touchJump(ctx context.Context, point image.Point) error {
	form := &r.readingJump
	switch {
	case point.In(jumpReturn) && r.jumpOrigin != nil && r.book != nil:
		at := *r.jumpOrigin
		page := findPage(r.pages, r.book.chapters, at)
		if page < 0 {
			r.jumpOrigin = nil
			return r.show(ctx, false)
		}
		r.jumpOrigin = nil
		return r.finishReadingJump(ctx, page, at)
	case point.In(jumpExtras) && r.book != nil && r.bookPath != "" && !isPlainTextBook(r.bookPath):
		return r.openEPUBExtras(ctx)
	case point.In(jumpVoice) && r.voice.backend != nil && r.reading && r.book != nil:
		return r.openReadingVoice(ctx)
	case point.In(jumpReminder) && r.book != nil:
		return r.openReminder(ctx)
	case point.In(jumpNotebook) && r.book != nil:
		return r.openNotebook(ctx)
	case point.In(jumpFocus) && r.reading && r.book != nil:
		r.settings = settingsFocus
		return r.show(ctx, true)
	case point.In(jumpCancel):
		r.settings = settingsClosed
		r.readingJump = jumpForm{}
		return r.show(ctx, false)
	case point.In(jumpFolds) && r.book != nil:
		r.foldsScreen = 0
		r.settings = settingsFolds
		return r.show(ctx, true)
	case point.In(jumpChapters) && len(r.pages) > 0:
		r.chaptersScreen = r.pages[r.current].chapter / r.chaptersPerPage()
		r.settings = settingsChapters
		return r.show(ctx, true)
	case point.In(jumpPageMode), point.In(jumpPercentMode):
		percent := point.In(jumpPercentMode)
		if form.percent == percent {
			return nil
		}
		*form = jumpForm{percent: percent}
		return r.show(ctx, false)
	case point.In(jumpConfirm):
		next, at, ok := r.jumpTarget(*form)
		if !ok {
			form.invalid = true
			return r.redrawJumpInput(ctx)
		}
		return r.jumpToReadingAnchor(ctx, next, at)
	}
	key := ""
	jumpKeys(func(digit string, area image.Rectangle) {
		if point.In(area) {
			key = digit
		}
	})
	switch key {
	case "":
		return nil
	case "⌫":
		if form.value != "" {
			form.value = form.value[:len(form.value)-1]
		}
	case ".":
		if !form.percent || strings.Contains(form.value, ".") {
			return nil
		}
		if form.value == "" {
			form.value = "0"
		}
		form.value += "."
	default:
		if form.percent {
			before, after, decimal := strings.Cut(form.value, ".")
			if decimal && len(after) >= 2 || !decimal && len(before) >= 3 {
				return nil
			}
		} else if len(form.value) >= len(strconv.Itoa(len(r.pages))) {
			return nil
		}
		form.value += key
	}
	form.invalid = false
	return r.redrawJumpInput(ctx)
}

func (r *reader) redrawJumpInput(ctx context.Context) error {
	if panel, ok := r.panel.(regionDisplay); ok && r.refreshes < partialRefreshLimit {
		frame := image.NewGray(jumpInputRegion)
		r.paintJumpInput(frame)
		return r.presentRegion(ctx, panel, frame, jumpInputRegion)
	}
	return r.show(ctx, false)
}
