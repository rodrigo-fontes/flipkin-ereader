package main

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"
)

var (
	jumpPageMode    = image.Rect(margin, 216, 624, 328)
	jumpPercentMode = image.Rect(640, 216, right, 328)
	jumpInput       = image.Rect(margin, 344, right, 464)
	jumpInputRegion = jumpInput
	jumpConfirm     = image.Rect(margin, 1024, right, 1144)
	jumpChapters    = image.Rect(margin, 1224, 432, 1336)
	jumpFolds       = image.Rect(448, 1224, 816, 1336)
	jumpNotebook    = image.Rect(832, 1224, right, 1336)
	jumpExtras      = image.Rect(margin, 1352, 556, 1464)
	jumpReminder    = image.Rect(572, 1352, 888, 1464)
	jumpFocus       = image.Rect(904, 1352, right, 1464)
	jumpCancel      = footerArea
	jumpReturn      = image.Rect(724, 1504, right, 1624)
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
		y := 488 + i/3*132
		visit(key, image.Rect(x, y, x+column, y+120))
	}
}

func (r *reader) paintJumpInput(canvas *image.Gray) {
	form, style := r.readingJump, r.style
	rect(canvas, jumpInputRegion, white)
	shade := muted
	if form.invalid {
		shade = ink
	}
	roundedAction(canvas, jumpInput, 12, ink)
	roundedAction(canvas, jumpInput.Inset(3), 9, white)
	value := form.value
	if form.percent && r.language != "en" {
		value = strings.ReplaceAll(value, ".", ",")
	}
	x, baseline := jumpInput.Min.X+30, centeredBaseline(style.action, jumpInput)
	write(canvas, style.action, x, baseline, value, ink)
	x += measure(style.action, value) + 5
	rect(canvas, image.Rect(x, 376, x+4, 432), ink)
	hint := fmt.Sprintf(r.pairingText("De 1 a %d", "1 to %d", "De 1 a %d"), len(r.pages))
	if form.percent {
		write(canvas, style.action, x+16, baseline, "%", ink)
		hint = r.pairingText("De 0 a 100%", "0 to 100%", "De 0 a 100%")
	}
	if form.invalid {
		hint = r.pairingText("Valor inválido · ", "Invalid value · ", "Valor no válido · ") + hint
	}
	write(canvas, style.detail, right-measure(style.detail, hint)-32, centeredBaseline(style.detail, jumpInput), hint, shade)
}

func (r *reader) jumpCanvas() *image.Gray {
	canvas := blank()
	style := r.style
	paintSettingsHeader(canvas, style, jumpLabel(r.labels))
	mode := func(area image.Rectangle, label string, selected bool) {
		if selected {
			selectedButton(canvas, style.ui, area, label, false)
		} else {
			centeredButton(canvas, style.ui, area, label, false)
		}
	}
	mode(jumpPageMode, r.pairingText("Tela", "Screen", "Pantalla"), !r.readingJump.percent)
	mode(jumpPercentMode, r.pairingText("Porcentagem", "Percentage", "Porcentaje"), r.readingJump.percent)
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
	primaryButton(canvas, style.action, jumpConfirm, jumpLabel(r.labels), false)
	write(canvas, style.groupLabel, margin, 1200, r.pairingText("ATALHOS", "SHORTCUTS", "ATAJOS"), muted)
	shortcut := func(area image.Rectangle, label string, small bool) {
		face := style.ui
		if small {
			face = style.settingsDetail
		}
		shade := lightButtons.paint(canvas, area, buttonReady)
		write(canvas, face, area.Min.X+20, centeredBaseline(face, area), ellipsis(face, label, area.Dx()-72), shade)
		arrow(canvas, area.Max.X-42, area.Min.Y+area.Dy()/2-10, false, shade, 3)
	}
	shortcut(jumpChapters, r.pairingText("Sumário", "Contents", "Índice"), false)
	shortcut(jumpFolds, r.pairingText("Dobras", "Bookmarks", "Marcadores"), false)
	shortcut(jumpNotebook, r.notebookLabel(), false)
	if r.bookPath != "" {
		if !isPlainTextBook(r.bookPath) {
			shortcut(jumpExtras, r.epubExtrasLabel(), true)
		}
		shortcut(jumpReminder, r.pairingText("Lembrete", "Reminder", "Recordatorio"), true)
	}
	shortcut(jumpFocus, r.focusLabel(), true)
	footer(canvas, style, r.labels.cancel, false)
	if r.jumpOrigin != nil {
		centeredButton(canvas, style.ui, jumpReturn, r.pairingText("Voltar ao trecho", "Return to passage", "Volver al pasaje"), false)
	}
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
