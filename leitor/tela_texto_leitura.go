package main

import (
	"context"
	"fmt"
	"image"
	"slices"
)

type typographyTab uint8

const (
	textFonts typographyTab = iota
	textWeight
	textPage
	textComposition
)

type readingWords struct {
	title, fonts, sizeWeight, page, size, intensity, alignment, spacing, margins         string
	left, right, justified, compact, normal, wide, narrow, large                         string
	done, cancel, reset, failed, preview                                                 string
	device, deviceDesc, dark, clearScreen, reverse, orientation, clock, cover, lockTouch string
}

var readingTranslations = map[string]readingWords{
	"pt": {
		"Texto da leitura", "Fonte", "Tamanho", "Página", "Tamanho", "Espessura", "Alinhamento", "Entrelinha", "Margens",
		"À esquerda", "À direita", "Justificado", "Compacta", "Padrão", "Ampla", "Estreitas", "Largas",
		"Concluir", "Cancelar", "Restaurar padrão", "Não foi possível aplicar o ajuste de leitura.", "A manhã.",
		"Leitura e tela", "Ajuste os botões, o contraste e o refresco da tela.", "Modo escuro", "Limpar tela", "Inverter botões de página", "Bloquear orientação", "Relógio na leitura", "Capa no descanso", "Bloquear toque até despertar",
	},
	"en": {
		"Reading text", "Font", "Size", "Page", "Size", "Weight", "Alignment", "Line spacing", "Margins",
		"Left", "Right", "Justified", "Compact", "Standard", "Wide", "Narrow", "Wide",
		"Done", "Cancel", "Restore defaults", "Could not apply the reading setting.", "Morning.",
		"Reading and display", "Adjust buttons, contrast, and display refresh.", "Dark mode", "Clear screen", "Reverse page buttons", "Lock orientation", "Clock while reading", "Cover on sleep screen", "Lock touch until wake",
	},
	"es": {
		"Texto de lectura", "Fuente", "Tamaño", "Página", "Tamaño", "Grosor", "Alineación", "Interlineado", "Márgenes",
		"A la izquierda", "A la derecha", "Justificado", "Compacto", "Estándar", "Amplio", "Estrechos", "Anchos",
		"Listo", "Cancelar", "Restaurar valores", "No se pudo aplicar el ajuste de lectura.", "Amaneció.",
		"Lectura y pantalla", "Ajusta los botones, el contraste y el refresco de pantalla.", "Modo oscuro", "Limpiar pantalla", "Invertir botones de página", "Bloquear orientación", "Reloj en lectura", "Portada en reposo", "Bloquear el tacto hasta despertar",
	},
}

var (
	textPanel    = image.Rect(0, 704, width, height)
	textDone     = image.Rect(760, 1504, right, 1624)
	textProfiles = image.Rect(526, 728, 744, 834)
	textReset    = image.Rect(760, 728, right, 834)
	textCancel   = image.Rect(margin, 1504, 424, 1624)
	textFooter   = image.Rect(margin, 1488, right, height)
)

func textTabArea(index int) image.Rectangle {
	left := margin + index*286
	return image.Rect(left, 858, left+278, 970)
}

func textFontArea(index int) image.Rectangle {
	column := (right - margin - 32) / 3
	x, y := margin+(index%3)*(column+16), 982+index/3*168
	return image.Rect(x, y, x+column, y+160)
}

func textSizeArea(row, col int) image.Rectangle {
	x, y := 360+col*280, 998+row*144
	return image.Rect(x, y, x+280, y+120)
}

func textOptionArea(row, col, count int) image.Rectangle {
	start := margin + 277
	w := (right - start - (count-1)*12) / count
	x, y := start+col*(w+12), 1010+row*153
	return image.Rect(x, y, x+w, y+110)
}

func textCompositionArea(row, col, count int) image.Rectangle {
	area := textOptionArea(0, col, count).Add(image.Pt(0, row*118))
	area.Max.Y -= 6
	return area
}

func textPageOptionArea(row, col, count int) image.Rectangle {
	if readerFeatureLandscape {
		return textCompositionArea(row, col, count)
	}
	return textOptionArea(row, col, count)
}

func (r *reader) typographyCanvas(pressed image.Rectangle) *image.Gray {
	canvas := r.typographyPreview()
	style, words := r.style, r.labels.readingControls
	rect(canvas, textPanel, white)
	rect(canvas, image.Rect(0, textPanel.Min.Y, width, textPanel.Min.Y+6), ink)
	write(canvas, style.shelfHeading, margin, 787, words.title, ink)
	centeredButton(canvas, style.ui, textProfiles, r.pairingText("Temas", "Themes", "Temas"), pressed == textProfiles)
	paintIconAction(canvas, style, textReset, words.reset, iconRestore, pressed == textReset)
	for i, label := range []string{words.fonts, words.sizeWeight, words.page, shelfText(r.labels, "Composição", "Layout", "Composición")} {
		area := textTabArea(i)
		paintTextChoice(canvas, style, area, label, typographyTab(i) == r.textTab, pressed)
	}
	p := r.typographyOptions()
	switch r.textTab {
	case textFonts:
		for i, entry := range bookFaces {
			area := textFontArea(i)
			fill, shade := white, ink
			if i == p.Family || area == pressed {
				fill, shade = ink, white
			}
			rect(canvas, area, ink)
			rect(canvas, area.Inset(3), fill)
			for row, label := range clippedLines(style.settingsDetail, entry.name, area.Dx()-30) {
				write(canvas, style.settingsDetail, area.Min.X+15, area.Min.Y+44+row*35, label, shade)
			}
			face := style.detail
			if i < len(r.fontSamples) && r.fontSamples[i] != nil {
				face = r.fontSamples[i]
			}
			write(canvas, face, area.Min.X+15, area.Min.Y+126, ellipsis(face, words.preview, area.Dx()-30), shade)
		}
	case textWeight:
		for i, row := range []struct{ label, value, minus, plus string }{
			{words.size, fmt.Sprintf("%d", p.Size), "A−", "A+"},
			{words.intensity, fmt.Sprintf("%d / 5", p.Intensity+1), "−", "+"},
		} {
			y := textSizeArea(i, 0).Min.Y + 73
			write(canvas, style.ui, margin, y, row.label, ink)
			centeredButton(canvas, style.shelfHeading, textSizeArea(i, 0), row.minus, pressed == textSizeArea(i, 0))
			centeredText(canvas, style.action, textSizeArea(i, 1), row.value, y, ink)
			centeredButton(canvas, style.shelfHeading, textSizeArea(i, 2), row.plus, pressed == textSizeArea(i, 2))
		}
	case textPage:
		rows := []struct {
			label    string
			options  [3]string
			selected int
		}{
			{words.alignment, [3]string{words.left, words.right, words.justified}, p.Align},
			{words.spacing, [3]string{words.compact, words.normal, words.wide}, p.Spacing},
			{words.margins, [3]string{words.narrow, words.normal, words.large}, p.Margins},
		}
		for i, row := range rows {
			write(canvas, style.ui, margin, textPageOptionArea(i, 0, 3).Min.Y+67, row.label, ink)
			for j, label := range row.options {
				paintTextChoice(canvas, style, textPageOptionArea(i, j, 3), label, j == row.selected, pressed)
			}
		}
		if readerFeatureLandscape {
			orientation := textCompositionArea(3, 0, 2)
			write(canvas, style.settingsDetail, margin, orientation.Min.Y+63, r.pairingText("Orientação", "Orientation", "Orientación"), ink)
			paintTextChoice(canvas, style, orientation, r.pairingText("Retrato", "Portrait", "Vertical"), !p.Landscape, pressed)
			paintTextChoice(canvas, style, textCompositionArea(3, 1, 2), r.pairingText("Paisagem", "Landscape", "Horizontal"), p.Landscape, pressed)
		}
	case textComposition:
		label := func(pt, en, es string) string { return shelfText(r.labels, pt, en, es) }
		spacing := [3]string{label("Compacto", "Compact", "Compacto"), words.normal, label("Amplo", "Wide", "Amplio")}
		rows := []struct {
			title    string
			labels   [3]string
			selected int
		}{
			{label("Espaço entre palavras", "Word spacing", "Espacio entre palabras"), spacing, spacingChoice(p.WordSpacing)},
			{label("Espaço entre parágrafos", "Paragraph spacing", "Espacio entre párrafos"), spacing, spacingChoice(p.ParagraphGap)},
			{label("Recuo da 1ª linha", "First-line indent", "Sangría inicial"), [3]string{label("Sem recuo", "None", "Sin sangría"), label("Curto", "Short", "Corta"), label("Longo", "Long", "Larga")}, p.ParagraphIndent},
		}
		for i, row := range rows {
			lines := clippedLines(style.settingsDetail, row.title, 260)
			center := textCompositionArea(i, 0, 3).Min.Y + 67 - (len(lines)-1)*17
			for line, text := range lines {
				write(canvas, style.settingsDetail, margin, center+line*34, text, ink)
			}
			for j, name := range row.labels {
				paintTextChoice(canvas, style, textCompositionArea(i, j, 3), name, j == row.selected, pressed)
			}
		}
		hyphenation := textCompositionArea(3, 0, 2)
		write(canvas, style.settingsDetail, margin, hyphenation.Min.Y+63, label("Hifenização", "Hyphenation", "Guiones"), ink)
		paintTextChoice(canvas, style, hyphenation, label("Automática", "Automatic", "Automática"), !p.NoHyphenation, pressed)
		paintTextChoice(canvas, style, textCompositionArea(3, 1, 2), label("Desligada", "Off", "Desactivada"), p.NoHyphenation, pressed)
	}
	if r.textTab == textWeight {
		paintControlIcon(canvas, image.Rect(64, 1306, 108, 1350), iconInfo, muted)
		hint := r.pairingText("Cancelar desfaz tudo, inclusive Restaurar padrão.", "Cancel undoes everything, including Restore defaults.", "Cancelar deshace todo, incluido Restaurar valores.")
		for i, line := range wrap(style.settingsDetail, hint, 1070) {
			write(canvas, style.settingsDetail, 124, 1330+i*38, line.text, muted)
		}
	}
	rect(canvas, image.Rect(margin, 1488, right, 1490), rule)
	if r.typographyWork != nil {
		primaryButton(canvas, style.action, textDone, shelfText(r.labels, "Aplicando…", "Applying…", "Aplicando…"), false)
	} else {
		shade := lightButtons.paintPrimary(canvas, textDone, buttonPressState(pressed == textDone))
		x := textDone.Min.X + (textDone.Dx()-measure(style.action, words.done)-64)/2
		paintControlIcon(canvas, image.Rect(x, 1536, x+56, 1592), iconCheck, shade)
		write(canvas, style.action, x+64, centeredBaseline(style.action, textDone), words.done, shade)
	}
	centeredButton(canvas, style.action, textCancel, words.cancel, pressed == textCancel)
	notice := r.settingsNotice
	if notice == "" && readerFeatureLandscape && p.Landscape && r.textTab == textPage {
		notice = r.pairingText("Ao concluir, gire o aparelho para a direita. Os menus ficam em retrato.", "Turn the device clockwise when done. Menus stay in portrait.", "Al terminar, gira el dispositivo a la derecha. Los menús siguen en vertical.")
	}
	write(canvas, style.settingsDetail, margin, 1662, ellipsis(style.settingsDetail, notice, right-margin), ink)
	return canvas
}

func spacingChoice(value int) int { return [...]int{1, 0, 2}[value] }

func paintTextChoice(canvas *image.Gray, style *typography, area image.Rectangle, label string, selected bool, pressed image.Rectangle) {
	state := buttonReady
	if selected {
		state = buttonSelected
	}
	if area == pressed {
		state = buttonPressed
	}
	shade := lightButtons.paint(canvas, area, state)
	if selected {
		const size = 28
		x, y := area.Min.X+12, area.Min.Y+(area.Dy()-size)/2
		paintControlIcon(canvas, image.Rect(x, y, x+size, y+size), iconCheck, shade)
		area.Min.X += size + 16
	}
	lines := clippedLines(style.settingsDetail, label, area.Dx()-24)
	base := area.Min.Y + area.Dy()/2 + 11 - (len(lines)-1)*16
	for row, line := range lines {
		centeredText(canvas, style.settingsDetail, area, line, base+row*32, shade)
	}
}

func (r *reader) touchTypography(ctx context.Context, point image.Point) error {
	if r.typographyWork != nil && !point.In(textCancel) {
		return nil
	}
	switch {
	case point.In(textDone):
		if err := r.confirmSetting(ctx, textDone); err != nil {
			return err
		}
		return r.finishTypography(ctx, true)
	case point.In(textCancel):
		return r.finishTypography(ctx, false)
	case point.In(textProfiles):
		r.settings = settingsTypographyProfiles
		return r.show(ctx, false)
	case point.In(textReset):
		return r.changeReadingOptions(ctx, defaultReaderProfile)
	}
	for i := range 4 {
		if point.In(textTabArea(i)) {
			r.textTab = typographyTab(i)
			return r.show(ctx, false)
		}
	}
	p := r.typographyOptions()
	switch r.textTab {
	case textFonts:
		for i := range bookFaces {
			if point.In(textFontArea(i)) {
				p.Family = i
				return r.changeReadingOptions(ctx, p)
			}
		}
	case textWeight:
		index := slices.Index(bookSizes, p.Size)
		switch {
		case point.In(textSizeArea(0, 0)):
			p.Size = bookSizes[max(index-1, 0)]
		case point.In(textSizeArea(0, 2)):
			p.Size = bookSizes[min(index+1, len(bookSizes)-1)]
		case point.In(textSizeArea(1, 0)):
			p.Intensity = max(p.Intensity-1, 0)
		case point.In(textSizeArea(1, 2)):
			p.Intensity = min(p.Intensity+1, 4)
		default:
			return nil
		}
		return r.changeReadingOptions(ctx, p)
	case textPage:
		if readerFeatureLandscape {
			portrait := point.In(textCompositionArea(3, 0, 2))
			if portrait || point.In(textCompositionArea(3, 1, 2)) {
				p.Landscape = !portrait
				return r.changeReadingOptions(ctx, p)
			}
		}
		for row := range 3 {
			for index := range 3 {
				if !point.In(textPageOptionArea(row, index, 3)) {
					continue
				}
				switch row {
				case 0:
					p.Align = index
				case 1:
					p.Spacing = index
				case 2:
					p.Margins = index
				}
				return r.changeReadingOptions(ctx, p)
			}
		}
	case textComposition:
		for row := range 3 {
			for index := range 3 {
				if !point.In(textCompositionArea(row, index, 3)) {
					continue
				}
				switch row {
				case 0:
					p.WordSpacing = spacingChoice(index)
				case 1:
					p.ParagraphGap = spacingChoice(index)
				case 2:
					p.ParagraphIndent = index
				}
				return r.changeReadingOptions(ctx, p)
			}
		}
		automatic := point.In(textCompositionArea(3, 0, 2))
		if automatic || point.In(textCompositionArea(3, 1, 2)) {
			p.NoHyphenation = !automatic
			return r.changeReadingOptions(ctx, p)
		}
	}
	return nil
}
