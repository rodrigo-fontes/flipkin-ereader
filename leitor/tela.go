package main

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	resize "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

const (
	width      = 1264
	height     = 1680
	margin     = 94
	right      = width - margin
	footerTop  = 1519
	lineHeight = 63

	deviceHeaderCenterY = 124
	deviceHeaderLabelY  = deviceHeaderCenterY + 14
)

var (
	pageBack   = image.Rect(margin, 1394, margin+295, 1497)
	pageNext   = image.Rect(right-295, 1394, right, 1497)
	bodyArea   = image.Rect(margin, 109, right, 1480)
	resumeArea = image.Rect(margin, 1000, right, 1132)
	footerArea = image.Rect(margin, footerTop+2, margin+380, footerTop+118)
	ink        = color.Gray{Y: 17}
	muted      = color.Gray{Y: 68}
	rule       = color.Gray{Y: 153}
	white      = color.Gray{Y: 255}
)

//go:embed recursos/*.ttf recursos/marca.png
var resources embed.FS

type words struct {
	resumeTitle, startTitle, progress                     string
	resume, start, exit, home                             string
	chapter, chapterCount, fresh, resumeFailed            string
	saveFailed, library                                   string
	emptyShelf, shelfFailed, bookFailed                   string
	previousPage, nextPage                                string
	pageTotal, onePage, pagesUnavailable                  string
	shelfPosition, shelfRead, shelfLocalPages, shelfRoute string
	shelfOpening, shelfFirst, shelfLast                   string
	sleepReading, sleepPosition                           string
	settingsWords
	audio           [3]string
	readingControls readingWords
}

type settingsWords struct {
	settingsTitle, restart, restartQuestion, restartConfirm, cancel string
	restarting, restartFailed, restartUnavailable                   string
	sync, syncing, syncEmpty, syncResult, syncFailed                string
	syncQuotaFull, syncQuotaRetry, syncQuotaNear                    string
	lighting                                                        lightingWords
	network                                                         networkWords
	controls                                                        controlWords
}

var translations = map[string]words{
	"pt": {"Continuar leitura", "Começar leitura", "Progresso local", "Retomar leitura", "Ler do início", "Sair do leitor", "Início", "Capítulo %d", "Capítulo %d de %d", "Nenhuma posição salva", "Posição anterior indisponível. Leia do início.", "Não foi possível salvar a posição.", "Biblioteca", "Nenhum livro no aparelho", "Não foi possível abrir a biblioteca.", "Não foi possível abrir este EPUB.", "Anterior", "Próximo", "%d páginas", "1 página", "Páginas indisponíveis", "Página %d de %d no Wing", "Ler livro", "%s no Wing", "No roteiro: %s", "Abrindo livro…", "Primeiro livro", "Último livro", "Leitura atual", "Página %d de %d", settingsWords{"Configurações", "Reiniciar aparelho", "Reiniciar agora?", "Confirmar reinício", "Cancelar", "Reiniciando…", "Não foi possível reiniciar. Tente de novo.", "Reinício disponível no aparelho.", "Sincronizar", "Sincronizando…", "Nenhum progresso pendente.", "%d confirmados · %d pendentes · %d rejeitados", "A sincronização falhou. A fila foi preservada.", "Cota diária atingida. A fila foi preservada.", "Cota diária atingida. Tente de novo em %d min.", "Cota diária perto do limite.", lightingWords{"Iluminação", "Luz frontal", "Brilho automático", "Ligado", "Desligado", "Indisponível", "Não foi possível confirmar o ajuste.", "Voltar"}, networkWords{"Conectividade", "Wi-Fi", "Modo avião", "Modo avião ligado", "Não foi possível confirmar o ajuste de rede."}, controlTranslations["pt"]}, audioWords["pt"], readingTranslations["pt"]},
	"en": {"Continue reading", "Start reading", "Local progress", "Resume reading", "Read from the beginning", "Exit reader", "Home", "Chapter %d", "Chapter %d of %d", "No saved position", "Previous position unavailable. Start from the beginning.", "Could not save your position.", "Library", "No books on this device", "Could not open the library.", "Could not open this EPUB.", "Previous", "Next", "%d pages", "1 page", "Page count unavailable", "Page %d of %d on Wing", "Read book", "%s on Wing", "Reading plan: %s", "Opening book…", "First book", "Last book", "Current reading", "Page %d of %d", settingsWords{"Settings", "Restart device", "Restart now?", "Confirm restart", "Cancel", "Restarting…", "Could not restart. Try again.", "Restart is available on the device.", "Sync", "Syncing…", "No pending progress.", "%d confirmed · %d pending · %d rejected", "Sync failed. The queue was preserved.", "Daily quota reached. The queue was preserved.", "Daily quota reached. Try again in %d min.", "Daily quota nearly reached.", lightingWords{"Lighting", "Frontlight", "Automatic brightness", "On", "Off", "Unavailable", "Could not confirm the setting.", "Back"}, networkWords{"Connectivity", "Wi-Fi", "Airplane mode", "Airplane mode on", "Could not confirm the network setting."}, controlTranslations["en"]}, audioWords["en"], readingTranslations["en"]},
	"es": {"Continuar la lectura", "Empezar a leer", "Progreso local", "Retomar la lectura", "Leer desde el principio", "Salir del lector", "Inicio", "Capítulo %d", "Capítulo %d de %d", "Sin posición guardada", "Posición anterior no disponible. Empieza desde el principio.", "No se pudo guardar la posición.", "Biblioteca", "No hay libros en el dispositivo", "No se pudo abrir la biblioteca.", "No se pudo abrir este EPUB.", "Anterior", "Siguiente", "%d páginas", "1 página", "Páginas no disponibles", "Página %d de %d en Wing", "Leer libro", "%s en Wing", "En el plan de lectura: %s", "Abriendo libro…", "Primer libro", "Último libro", "Lectura actual", "Página %d de %d", settingsWords{"Configuración", "Reiniciar dispositivo", "¿Reiniciar ahora?", "Confirmar reinicio", "Cancelar", "Reiniciando…", "No se pudo reiniciar. Inténtalo de nuevo.", "El reinicio está disponible en el dispositivo.", "Sincronizar", "Sincronizando…", "No hay progreso pendiente.", "%d confirmados · %d pendientes · %d rechazados", "Falló la sincronización. Se conservó la cola.", "Se alcanzó la cuota diaria. Se conservó la cola.", "Cuota diaria alcanzada. Reintenta en %d min.", "La cuota diaria está cerca del límite.", lightingWords{"Iluminación", "Luz frontal", "Brillo automático", "Activado", "Desactivado", "No disponible", "No se pudo confirmar el ajuste.", "Volver"}, networkWords{"Conectividad", "Wi-Fi", "Modo avión", "Modo avión activado", "No se pudo confirmar el ajuste de red."}, controlTranslations["es"]}, audioWords["es"], readingTranslations["es"]},
}

type typography struct {
	book, title, chapter, detail, ui, action, label, shelfTitle, shelfHeading, settingsDetail font.Face
	mark                                                                                      image.Image
	bookFont                                                                                  *opentype.Font
}

func newTypography() (*typography, error) {
	result := new(typography)
	for _, setting := range []struct {
		dest *font.Face
		file string
		size float64
	}{
		{&result.book, "Inter-Regular", 44},
		{&result.title, "Inter-Bold", 104},
		{&result.chapter, "Inter-Bold", 77},
		{&result.detail, "Inter-Regular", 38},
		{&result.settingsDetail, "Inter-Regular", 32},
		{&result.ui, "Inter-SemiBold", 36},
		{&result.action, "Inter-SemiBold", 45},
		{&result.shelfTitle, "Inter-SemiBold", 36},
		{&result.shelfHeading, "Inter-Bold", 52},
		{&result.label, "Silkscreen-Regular", 35},
	} {
		data, err := resources.ReadFile("recursos/" + setting.file + ".ttf")
		if err != nil {
			return nil, err
		}
		parsed, err := opentype.Parse(data)
		if err != nil {
			return nil, err
		}
		face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: setting.size, DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			return nil, err
		}
		*setting.dest = face
		if setting.dest == &result.book {
			result.bookFont = parsed
		}
	}
	logo, err := resources.ReadFile("recursos/marca.png")
	if err != nil {
		return nil, err
	}
	result.mark, err = png.Decode(bytes.NewReader(logo))
	return result, err
}

type line struct {
	text            string
	at              anchor
	y               int
	lastInParagraph bool
}

type page struct {
	chapter  int
	progress readingProgress
	start    anchor
	lines    []line
	heading  bool
}

func wrap(face font.Face, text string, limit int) []line {
	var lines []line
	for start := 0; start < len(text); {
		last, end := 0, start
		var used fixed.Int26_6
		var previous rune
		for end < len(text) {
			character, size := utf8.DecodeRuneInString(text[end:])
			if text[end] == ' ' {
				last = end
			}
			advance, _ := face.GlyphAdvance(character)
			if end > start {
				used += face.Kern(previous, character)
				if (used + advance).Ceil() > limit {
					break
				}
			}
			used += advance
			previous = character
			end += size
		}
		if end < len(text) && last > start {
			end = last
		}
		lines = append(lines, line{text: text[start:end], at: anchor{Byte: start}})
		start = end
		for start < len(text) && text[start] == ' ' {
			start++
		}
	}
	if len(lines) > 0 {
		lines[len(lines)-1].lastInParagraph = true
	}
	return lines
}

func paginate(book *book, style *typography) []page {
	return paginateWithOptions(book, style, style.book, defaultReadingOptions)
}

func paginateWithOptions(book *book, style *typography, face font.Face, options readingOptions) []page {
	options = options.normalized()
	bookWidth := width - 2*options.margin() - options.Intensity
	spacing := options.lineSpacing()
	var pages []page
	for index, chapter := range book.chapters {
		current := page{chapter: index, heading: true}
		y := 275
		if chapter.title != "" {
			y += 84 * len(clippedLines(style.chapter, chapter.title, right-margin))
		}
		offset := chapter.offset
		for p, paragraph := range chapter.paragraphs {
			for _, next := range wrap(face, paragraph, bookWidth) {
				if y > bodyArea.Max.Y-max(options.Size/5-9, 0) && len(current.lines) > 0 {
					pages = append(pages, current)
					current = page{chapter: index}
					y = bodyArea.Min.Y + max(40, options.Size-4)
				}
				next.at.Chapter, next.at.Paragraph, next.y = chapter.href, p, y
				if len(current.lines) == 0 {
					current.start = next.at
					current.progress = progressAt(offset+next.at.Byte, book.length)
				}
				current.lines = append(current.lines, next)
				y += spacing
			}
			y += (options.Size*28 + 22) / 44
			offset += len(paragraph) + 1
		}
		pages = append(pages, current)
	}
	return pages
}

func findPage(pages []page, chapters []chapter, position anchor) int {
	for index, section := range chapters {
		if section.href != position.Chapter {
			continue
		}
		if !section.containsAnchor(position) {
			return -1
		}
		return findPageInChapter(pages, index, position)
	}
	return -1
}

func findPageInChapter(pages []page, chapterIndex int, position anchor) int {
	first := sort.Search(len(pages), func(i int) bool {
		return pages[i].chapter >= chapterIndex
	})
	for index := first; index < len(pages) && pages[index].chapter == chapterIndex; index++ {
		if index+1 == len(pages) || pages[index+1].chapter != chapterIndex {
			return index
		}
		next := pages[index+1].start
		if next.Paragraph > position.Paragraph || (next.Paragraph == position.Paragraph && next.Byte > position.Byte) {
			return index
		}
	}
	return -1
}

func paintMark(canvas *image.Gray, style *typography) {
	const markWidth = 448
	paintMarkAt(canvas, style, image.Pt(margin+markWidth/2, deviceHeaderCenterY), markWidth)
}

func (r *reader) sleepCanvas() *image.Gray {
	if r.deviceOptions.CoverSleep && r.reading && r.book != nil {
		if cover := loadCover(r.bookPath, r.book.coverPath, image.Pt(width, height)); cover != nil {
			canvas := blank()
			at := image.Pt((width-cover.Bounds().Dx())/2, (height-cover.Bounds().Dy())/2)
			draw.Draw(canvas, cover.Bounds().Add(at), cover, cover.Bounds().Min, draw.Src)
			return canvas
		}
	}
	if r.integrationSync != nil {
		if canvas := r.integrationSync.petCanvas(); canvas != nil {
			return canvas
		}
	}
	const markWidth = 838
	canvas := blank()
	if !r.reading {
		paintMarkAt(canvas, r.style, image.Pt(width/2, height/2), markWidth)
		return canvas
	}

	style := r.style
	paintMarkAt(canvas, style, image.Pt(width/2, 320), markWidth)
	label := r.labels.sleepReading
	write(canvas, style.label, (width-measure(style.label, label))/2, 713, label, muted)
	title := clippedLines(style.chapter, r.book.title, right-margin)
	for i, row := range title {
		write(canvas, style.chapter, (width-measure(style.chapter, row))/2, 830+i*92, row, ink)
	}
	author := ellipsis(style.detail, r.book.author, right-margin)
	write(canvas, style.detail, (width-measure(style.detail, author))/2, 812+len(title)*92, author, muted)

	const trackWidth = 838
	track := image.Rect((width-trackWidth)/2, 1162, (width+trackWidth)/2, 1171)
	percent := r.pages[r.current].progress.percent()
	percentLabel := fmt.Sprintf("%d%%", percent)
	progress := track.Dx() * percent / 100
	if percent == 0 && r.current > 0 {
		percentLabel, progress = "<1%", track.Dx()/200
	}
	rect(canvas, track, rule)
	rect(canvas, image.Rect(track.Min.X, track.Min.Y, track.Min.X+progress, track.Max.Y), ink)
	pageLabel := fmt.Sprintf(r.labels.sleepPosition, r.current+1, len(r.pages))
	write(canvas, style.ui, track.Min.X, 1236, pageLabel, ink)
	write(canvas, style.ui, track.Max.X-measure(style.ui, percentLabel), 1236, percentLabel, ink)
	return canvas
}

func paintMarkAt(canvas *image.Gray, style *typography, center image.Point, width int) {
	markBounds := style.mark.Bounds()
	height := width * markBounds.Dy() / markBounds.Dx()
	topLeft := center.Sub(image.Pt(width/2, height/2))
	resize.CatmullRom.Scale(canvas, image.Rectangle{Min: topLeft, Max: topLeft.Add(image.Pt(width, height))}, style.mark, markBounds, draw.Over, nil)
}

type homeFeedback uint8

const (
	homeReady homeFeedback = iota
	homeOpening
	homeExiting
)

func paintHome(style *typography, labels words, book *book, progress *page, notice string, manual bool, feedback homeFeedback) *image.Gray {
	canvas := blank()
	paintMark(canvas, style)

	title, action, detail, percent := labels.startTitle, labels.start, labels.fresh, 0
	if progress != nil {
		title, action = labels.resumeTitle, labels.resume
		detail = fmt.Sprintf(labels.chapterCount, progress.chapter+1, len(book.chapters))
		if chapterTitle := book.chapters[progress.chapter].title; chapterTitle != "" {
			detail += " · " + chapterTitle
		}
		percent = progress.progress.percent()
	}
	if !manual {
		title = labels.library
	}
	write(canvas, style.label, margin, 449, title, muted)
	for i, row := range clippedLines(style.title, book.title, 830) {
		write(canvas, style.title, margin, 572+i*106, row, ink)
	}

	percentText := fmt.Sprintf("%d%%", percent)
	write(canvas, style.ui, margin, 815, labels.progress, ink)
	write(canvas, style.action, right-measure(style.action, percentText), 815, percentText, ink)
	track := image.Rect(margin, 840, right, 856)
	rect(canvas, track, rule)
	rect(canvas, track.Inset(2), white)
	rect(canvas, image.Rect(margin, 840, margin+track.Dx()*percent/100, 856), ink)
	write(canvas, style.detail, margin, 920, ellipsis(style.detail, detail, track.Dx()), muted)

	state := buttonReady
	if feedback == homeOpening {
		state = buttonPressed
	}
	shade := lightButtons.paint(canvas, resumeArea, state)
	write(canvas, style.action, margin+43, 1082, action, shade)
	arrow(canvas, right-84, 1045, false, shade, 4)
	if notice != "" {
		write(canvas, style.detail, margin, 1205, ellipsis(style.detail, notice, track.Dx()), muted)
	}

	if manual {
		footer(canvas, style, labels.exit, feedback == homeExiting)
	}
	return canvas
}

func paintPage(style *typography, labels words, book *book, pages []page, index int, pressed bool, face font.Face, options readingOptions, stroke int, at anchor) *image.Gray {
	canvas := blank()
	current := pages[index]
	if current.heading {
		write(canvas, style.label, margin, 148, fmt.Sprintf(labels.chapter, current.chapter+1), muted)
		for i, row := range clippedLines(style.chapter, book.chapters[current.chapter].title, right-margin) {
			write(canvas, style.chapter, margin, 243+i*84, row, ink)
		}
	}
	for i, line := range current.lines {
		writeReadingLine(canvas, face, line, options, stroke, ink)
		if at.Chapter != "" && at != current.start && line.at.Chapter == at.Chapter && line.at.Paragraph == at.Paragraph && line.at.Byte <= at.Byte &&
			(i+1 == len(current.lines) || current.lines[i+1].at.Paragraph != at.Paragraph || current.lines[i+1].at.Byte > at.Byte) {
			x := options.margin() - 21
			rect(canvas, image.Rect(x, line.y-options.Size/2, x+5, line.y+2), muted)
		}
	}

	footer(canvas, style, labels.home, pressed)
	pageText := fmt.Sprintf("%d/%d", index+1, len(pages))
	write(canvas, style.ui, (width-measure(style.ui, pageText))/2, 1591, pageText, muted)
	position := fmt.Sprintf(labels.chapterCount, current.chapter+1, len(book.chapters)) + fmt.Sprintf(" · %d%%", current.progress.percent())
	write(canvas, style.ui, right-measure(style.ui, position), 1591, position, muted)
	return canvas
}

type buttonState uint8

const (
	buttonReady buttonState = iota
	buttonPressed
	buttonDisabled
)

type buttonPalette struct {
	foreground, background color.Gray
}

var lightButtons = buttonPalette{foreground: ink, background: white}

func (p buttonPalette) paint(canvas *image.Gray, area image.Rectangle, state buttonState) color.Gray {
	foreground := p.foreground
	if state == buttonDisabled {
		foreground = rule
	}
	roundedAction(canvas, area, 8, foreground)
	if state == buttonPressed {
		return p.background
	}
	roundedAction(canvas, area.Inset(3), 5, p.background)
	return foreground
}

func roundedAction(canvas *image.Gray, area image.Rectangle, radius int, shade color.Gray) {
	rect(canvas, image.Rect(area.Min.X, area.Min.Y+radius, area.Max.X, area.Max.Y-radius), shade)
	for y := range radius {
		inset := radius
		for (radius-inset)*(radius-inset)+(radius-y)*(radius-y) <= radius*radius {
			inset--
		}
		rect(canvas, image.Rect(area.Min.X+inset, area.Min.Y+y, area.Max.X-inset, area.Min.Y+y+1), shade)
		rect(canvas, image.Rect(area.Min.X+inset, area.Max.Y-y-1, area.Max.X-inset, area.Max.Y-y), shade)
	}
}

func plainAction(canvas *image.Gray, area image.Rectangle, pressed bool) color.Gray {
	if pressed {
		rect(canvas, area, ink)
		return white
	}
	return ink
}

func footer(canvas *image.Gray, style *typography, label string, pressed bool) {
	rect(canvas, image.Rect(margin, footerTop, right, footerTop+2), rule)
	paintFooterButton(canvas, style, label, pressed)
}

func paintFooterButton(canvas *image.Gray, style *typography, label string, pressed bool) {
	area := footerArea.Inset(8)
	shade := plainAction(canvas, area, pressed)
	arrow(canvas, area.Min.X+18, 1564, true, shade, 3)
	x := area.Min.X + 65
	write(canvas, style.ui, x, 1591, ellipsis(style.ui, label, area.Max.X-x-16), shade)
}

func footerButtonRegion() image.Rectangle {
	button := footerArea.Inset(8)
	// Alinhe a região para o controlador e preserve a margem branca do botão.
	return image.Rect(button.Min.X&^7, button.Min.Y&^7, (button.Max.X+7)&^7, (button.Max.Y+7)&^7)
}

func footerButtonFrame(style *typography, label string, pressed bool) *image.Gray {
	area := footerButtonRegion()
	canvas := image.NewGray(area)
	rect(canvas, area, white)
	paintFooterButton(canvas, style, label, pressed)
	return canvas
}

func buttonPressState(pressed bool) buttonState {
	if pressed {
		return buttonPressed
	}
	return buttonReady
}

func centeredButton(canvas *image.Gray, face font.Face, area image.Rectangle, label string, pressed bool) {
	shade := lightButtons.paint(canvas, area, buttonPressState(pressed))
	label = ellipsis(face, label, area.Dx()-32)
	x := area.Min.X + (area.Dx()-measure(face, label))/2
	write(canvas, face, x, centeredBaseline(face, area), label, shade)
}

func centeredBaseline(face font.Face, area image.Rectangle) int {
	return area.Min.Y + (area.Dy()+face.Metrics().CapHeight.Round())/2
}

func paintPageStatus(canvas *image.Gray, style *typography, status string, shade color.Gray) {
	write(canvas, style.ui, (width-measure(style.ui, status))/2, 1458, status, shade)
}

func paintNavigationButton(canvas *image.Gray, style *typography, area image.Rectangle, label string, backward, enabled, pressed bool) {
	shade := ink
	switch {
	case pressed:
		roundedAction(canvas, area, 8, ink)
		shade = white
	case !enabled:
		shade = muted
	default:
		roundedAction(canvas, area, 8, muted)
		roundedAction(canvas, area.Inset(2), 6, white)
	}
	textX, arrowX := area.Min.X+24, area.Max.X-54
	if backward {
		textX, arrowX = area.Min.X+71, area.Min.X+24
	}
	write(canvas, style.ui, textX, 1458, label, shade)
	arrow(canvas, arrowX, 1435, backward, shade, 3)
}

func arrow(canvas *image.Gray, x, y int, backward bool, shade color.Gray, size int) {
	for row, pattern := range [7]string{".....#...", "......#..", ".......#.", "#########", ".......#.", "......#..", ".....#..."} {
		for column, pixel := range pattern {
			if pixel != '#' {
				continue
			}
			if backward {
				column = 8 - column
			}
			px, py := x+column*size, y+row*size
			rect(canvas, image.Rect(px, py, px+size, py+size), shade)
		}
	}
}

const settingsGearSize = 51

var settingsGearMask = rasterSettingsGear()

func rasterSettingsGear() *image.Alpha {
	const (
		teeth      = 8
		rootRadius = 19.7
		tipRadius  = 24.8
		holeRadius = 8.9
		center     = settingsGearSize / 2.0
	)
	mask := image.NewAlpha(image.Rect(0, 0, settingsGearSize, settingsGearSize))
	raster := vector.NewRasterizer(settingsGearSize, settingsGearSize)
	point := func(radius, angle float64) (float32, float32) {
		return float32(center + radius*math.Cos(angle)), float32(center + radius*math.Sin(angle))
	}
	const step = 2 * math.Pi / teeth
	outline := [...]struct{ offset, radius float64 }{
		{-0.50, rootRadius}, {-0.27, rootRadius}, {-0.19, tipRadius},
		{0.19, tipRadius}, {0.27, rootRadius},
	}
	raster.MoveTo(point(rootRadius, -math.Pi/2-0.50*step))
	for tooth := range teeth {
		angle := -math.Pi/2 + float64(tooth)*step
		for _, edge := range outline {
			raster.LineTo(point(edge.radius, angle+edge.offset*step))
		}
	}
	raster.ClosePath()
	// Draw the center in reverse so the background shows through the hole.
	const holeSegments = 48
	raster.MoveTo(point(holeRadius, 0))
	for segment := 1; segment < holeSegments; segment++ {
		raster.LineTo(point(holeRadius, -2*math.Pi*float64(segment)/holeSegments))
	}
	raster.ClosePath()
	raster.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	return mask
}

func paintSettingsGear(canvas *image.Gray, origin image.Point, shade color.Gray) {
	draw.DrawMask(canvas, settingsGearMask.Bounds().Add(origin), image.NewUniform(shade), image.Point{}, settingsGearMask, image.Point{}, draw.Over)
}

func clippedLines(face font.Face, text string, width int) []string {
	lines := wrap(face, text, width)
	rows := make([]string, 0, min(len(lines), 2))
	for i := 0; i < len(lines) && i < 2; i++ {
		rows = append(rows, lines[i].text)
	}
	if len(lines) > 2 {
		rows[1] = ellipsis(face, rows[1]+"…", width)
	}
	return rows
}

func ellipsis(face font.Face, text string, width int) string {
	if measure(face, text) <= width {
		return text
	}
	text = strings.TrimSuffix(text, "…")
	for measure(face, text+"…") > width && text != "" {
		_, size := utf8.DecodeLastRuneInString(text)
		text = text[:len(text)-size]
	}
	return strings.TrimRight(text, " ") + "…"
}

func measure(face font.Face, text string) int {
	return font.MeasureString(face, text).Ceil()
}

func write(canvas *image.Gray, face font.Face, x, y int, text string, shade color.Gray) {
	drawer := font.Drawer{Dst: canvas, Src: image.NewUniform(shade), Face: face, Dot: fixed.P(x, y)}
	drawer.DrawString(text)
}

func rect(canvas *image.Gray, region image.Rectangle, shade color.Gray) {
	draw.Draw(canvas, region, image.NewUniform(shade), image.Point{}, draw.Src)
}

func blank() *image.Gray {
	canvas := image.NewGray(image.Rect(0, 0, width, height))
	rect(canvas, canvas.Bounds(), white)
	return canvas
}
