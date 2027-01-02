package main

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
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
	margin     = 64
	right      = width - margin
	footerTop  = 1488
	lineHeight = 63

	deviceHeaderCenterY = 116
	deviceHeaderLabelY  = deviceHeaderCenterY + 14
	deviceHeaderRuleY   = 184
	actionHeight        = 120
	footerActionY       = 1504
	navigationY         = 1490
)

var (
	pageBack       = image.Rect(margin, navigationY, margin+320, navigationY+actionHeight)
	pageNext       = image.Rect(right-320, navigationY, right, navigationY+actionHeight)
	bodyArea       = image.Rect(margin, 109, right, readingFooterTop-8)
	resumeArea     = image.Rect(margin, 1000, right, 1000+actionHeight)
	footerArea     = image.Rect(margin, footerActionY, margin+424, footerActionY+actionHeight)
	exitFooterArea = image.Rect(margin, footerActionY, margin+488, footerActionY+actionHeight)
	ink            = color.Gray{Y: 17}
	readingInk     = color.Gray{Y: 0}
	muted          = color.Gray{Y: 68}
	rule           = color.Gray{Y: 153}
	white          = color.Gray{Y: 255}
)

//go:embed recursos/*.ttf recursos/marca.png recursos/descanso.png recursos/tela-usb.png
var resources embed.FS

type words struct {
	resumeTitle, startTitle, progress                     string
	resume, start, exit, home                             string
	section, sectionCount, fresh, resumeFailed            string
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
	sync, syncing, syncEmpty, syncFailed                            string
	syncQuotaFull, syncQuotaRetry, syncQuotaNear                    string
	lighting                                                        lightingWords
	network                                                         networkWords
	controls                                                        controlWords
}

var translations = map[string]words{
	"pt": {"Continuar leitura", "Começar leitura", "Progresso local", "Retomar leitura", "Ler do início", "Sair do FlipKin Reader", "Início", "Trecho %d", "Trecho %d de %d", "Nenhuma posição salva", "Posição anterior indisponível. Leia do início.", "Não foi possível salvar a posição.", "Biblioteca", "Nenhum livro no aparelho", "Não foi possível abrir a biblioteca.", "Não foi possível abrir este EPUB.", "Anterior", "Próximo", "%d páginas", "1 página", "Páginas indisponíveis", "Página %d de %d no FlipKin Reader", "Ler livro", "%s no FlipKin Reader", "No roteiro: %s", "Abrindo livro…", "Primeiro livro", "Último livro", "Leitura atual", "Página %d de %d", settingsWords{"Ajustes", "Reiniciar aparelho", "Reiniciar agora?", "Confirmar reinício", "Cancelar", "Reiniciando…", "Não foi possível reiniciar. Tente de novo.", "Reinício disponível no aparelho.", "Sincronizar", "Sincronizando…", "Nenhum progresso pendente.", "A sincronização falhou. A fila foi preservada.", "Cota diária atingida. A fila foi preservada.", "Cota diária atingida. Tente de novo em %d min.", "Cota diária perto do limite.", lightingWords{"Iluminação", "Luz frontal", "Brilho automático", "Ligado", "Desligado", "Indisponível", "Não foi possível confirmar o ajuste.", "Voltar"}, networkWords{"Conexão", "Wi-Fi", "Modo avião", "Modo avião ligado", "Não foi possível confirmar o ajuste de rede."}, controlTranslations["pt"]}, audioWords["pt"], readingTranslations["pt"]},
	"en": {"Continue reading", "Start reading", "Local progress", "Resume reading", "Read from the beginning", "Exit FlipKin Reader", "Home", "Section %d", "Section %d of %d", "No saved position", "Previous position unavailable. Start from the beginning.", "Could not save your position.", "Library", "No books on this device", "Could not open the library.", "Could not open this EPUB.", "Previous", "Next", "%d pages", "1 page", "Page count unavailable", "Page %d of %d on FlipKin Reader", "Read book", "%s on FlipKin Reader", "Reading plan: %s", "Opening book…", "First book", "Last book", "Current reading", "Page %d of %d", settingsWords{"Settings", "Restart device", "Restart now?", "Confirm restart", "Cancel", "Restarting…", "Could not restart. Try again.", "Restart is available on the device.", "Sync", "Syncing…", "No pending progress.", "Sync failed. The queue was preserved.", "Daily quota reached. The queue was preserved.", "Daily quota reached. Try again in %d min.", "Daily quota nearly reached.", lightingWords{"Lighting", "Frontlight", "Automatic brightness", "On", "Off", "Unavailable", "Could not confirm the setting.", "Back"}, networkWords{"Connection", "Wi-Fi", "Airplane mode", "Airplane mode on", "Could not confirm the network setting."}, controlTranslations["en"]}, audioWords["en"], readingTranslations["en"]},
	"es": {"Continuar la lectura", "Empezar a leer", "Progreso local", "Retomar la lectura", "Leer desde el principio", "Salir de FlipKin Reader", "Inicio", "Sección %d", "Sección %d de %d", "Sin posición guardada", "Posición anterior no disponible. Empieza desde el principio.", "No se pudo guardar la posición.", "Biblioteca", "No hay libros en el dispositivo", "No se pudo abrir la biblioteca.", "No se pudo abrir este EPUB.", "Anterior", "Siguiente", "%d páginas", "1 página", "Páginas no disponibles", "Página %d de %d en FlipKin Reader", "Leer libro", "%s en FlipKin Reader", "En el plan de lectura: %s", "Abriendo libro…", "Primer libro", "Último libro", "Lectura actual", "Página %d de %d", settingsWords{"Ajustes", "Reiniciar dispositivo", "¿Reiniciar ahora?", "Confirmar reinicio", "Cancelar", "Reiniciando…", "No se pudo reiniciar. Inténtalo de nuevo.", "El reinicio está disponible en el dispositivo.", "Sincronizar", "Sincronizando…", "No hay progreso pendiente.", "Falló la sincronización. Se conservó la cola.", "Se alcanzó la cuota diaria. Se conservó la cola.", "Cuota diaria alcanzada. Reintenta en %d min.", "La cuota diaria está cerca del límite.", lightingWords{"Iluminación", "Luz frontal", "Brillo automático", "Activado", "Desactivado", "No disponible", "No se pudo confirmar el ajuste.", "Volver"}, networkWords{"Conexión", "Wi-Fi", "Modo avión", "Modo avión activado", "No se pudo confirmar el ajuste de red."}, controlTranslations["es"]}, audioWords["es"], readingTranslations["es"]},
}

type typography struct {
	book, title, chapter, detail, ui, action, label, groupLabel, shelfTitle, shelfHeading, settingsDetail font.Face
	shelfCoverTitle, shelfCardAuthor, shelfCardStatus                                                     font.Face
	finishTitle, finishBook                                                                               font.Face
	mark, sleepArt, usbArt                                                                                image.Image
	bookFont                                                                                              *opentype.Font
	marks                                                                                                 map[int]*image.Gray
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
		{&result.shelfCoverTitle, "fontes/sourceserif4-bold", 48},
		{&result.shelfCardAuthor, "Inter-Regular", 27},
		{&result.shelfCardStatus, "Inter-SemiBold", 31},
		{&result.label, "Silkscreen-Regular", 35},
		{&result.groupLabel, "Silkscreen-Regular", 28},
		{&result.finishTitle, "fontes/sourceserif4-bold", 96},
		{&result.finishBook, "fontes/sourceserif4", 65},
	} {
		files := resources
		if strings.HasPrefix(setting.file, "fontes/") {
			files = readingFonts
		}
		data, err := files.ReadFile("recursos/" + setting.file + ".ttf")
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
	if err != nil {
		return nil, err
	}
	sleepArt, err := resources.ReadFile("recursos/descanso.png")
	if err != nil {
		return nil, err
	}
	result.sleepArt, err = png.Decode(bytes.NewReader(sleepArt))
	if err != nil {
		return nil, err
	}
	usbArt, err := resources.ReadFile("recursos/tela-usb.png")
	if err != nil {
		return nil, err
	}
	result.usbArt, err = png.Decode(bytes.NewReader(usbArt))
	if err != nil {
		return nil, err
	}
	result.marks = make(map[int]*image.Gray)
	for _, size := range []int{428, 448, 449, 512, 838} {
		bounds := result.mark.Bounds()
		scaled := image.NewGray(image.Rect(0, 0, size, size*bounds.Dy()/bounds.Dx()))
		rect(scaled, scaled.Bounds(), white)
		resize.CatmullRom.Scale(scaled, scaled.Bounds(), result.mark, bounds, draw.Over, nil)
		result.marks[size] = scaled
	}
	return result, nil
}

type line struct {
	text            string
	at              anchor
	sourceEnd       int
	y               int
	lastInParagraph bool
	emphasis        []emphasisSpan
	overhang        int
	indent          int
}

type page struct {
	chapter  int
	progress readingProgress
	start    anchor
	lines    []line
	heading  bool
}

// Layout repeatedly measures the same letters and pairs. Keep the exact font
// metrics in a cache local to one pagination.
type layoutMetrics struct {
	font.Face
	advances map[rune]glyphWidth
	kerns    map[[2]rune]fixed.Int26_6
}

type glyphWidth struct {
	advance fixed.Int26_6
	found   bool
}

func (m *layoutMetrics) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	if value, ok := m.advances[r]; ok {
		return value.advance, value.found
	}
	advance, found := m.Face.GlyphAdvance(r)
	if len(m.advances) < 4096 {
		m.advances[r] = glyphWidth{advance, found}
	}
	return advance, found
}

func (m *layoutMetrics) Kern(from, to rune) fixed.Int26_6 {
	pair := [2]rune{from, to}
	if value, ok := m.kerns[pair]; ok {
		return value
	}
	value := m.Face.Kern(from, to)
	if len(m.kerns) < 16384 {
		m.kerns[pair] = value
	}
	return value
}

func wrap(face font.Face, text string, limit int) []line {
	return wrapStyled(face, text, limit, 0, 0)
}

func wrapStyled(face font.Face, text string, limit, indent int, spaceDelta fixed.Int26_6) []line {
	return wrapParagraph(face, text, limit, indent, spaceDelta, paragraphFormat{})
}

type paragraphFormat struct {
	breaks      paragraphBreaks
	base        int
	hyphenation *hyphenDictionary
	justify     bool
}

func wrapParagraph(face font.Face, text string, limit, indent int, spaceDelta fixed.Int26_6, format paragraphFormat) []line {
	const softHyphen = '\u00ad'
	var lines []line
	hyphenatedLines := 0
	var shrink fixed.Int26_6
	if format.justify {
		space, _ := face.GlyphAdvance(' ')
		shrink = (space + spaceDelta) * 15 / 100
	}
	for start := 0; start < len(text); {
		end := start
		wordStart := start
		breakAt, nextStart := -1, -1
		var hyphen bool
		var forced bool
		var used fixed.Int26_6
		var gaps fixed.Int26_6
		var previous rune
		lineWidth := fixed.I(max(1, limit-indent))
		for end < len(text) {
			character, size := utf8.DecodeRuneInString(text[end:])
			if character == softHyphen {
				if previous != 0 && end+size < len(text) {
					width, _ := face.GlyphAdvance('-')
					if used+face.Kern(previous, '-')+width <= lineWidth {
						breakAt, nextStart, hyphen = end, end+size, true
					}
				}
				end += size
				continue
			}
			advance, _ := face.GlyphAdvance(character)
			if character == ' ' {
				wordStart = end + size
				if _, forced = slices.BinarySearch(format.breaks.forced, format.base+end); forced {
					break
				}
				_, glued := slices.BinarySearch(format.breaks.nonbreaking, format.base+end)
				next, _ := utf8.DecodeRuneInString(text[end+size:])
				if end > start && !glued && !strings.ContainsRune("—–([{«“‘", previous) && !strings.ContainsRune(")]}»”’.,;:!?", next) {
					breakAt, nextStart, hyphen = end, end+size, false
				}
				advance += spaceDelta
				gaps++
			}
			kern := fixed.Int26_6(0)
			if previous != 0 {
				kern = face.Kern(previous, character)
				if used+kern+advance > lineWidth+gaps*shrink && !unicode.IsMark(character) {
					break
				}
			}
			used += kern + advance
			previous = character
			end += size
		}
		resume := end
		showHyphen := false
		if !forced && format.hyphenation != nil && end < len(text) && wordStart < end && hyphenatedLines < 2 {
			if at := format.hyphenation.fitBreak(face, text, start, wordStart, end, lineWidth, spaceDelta); at > breakAt && at > start {
				breakAt, nextStart, hyphen = at, at, true
			}
		}
		if forced {
			resume++
		} else if end < len(text) && breakAt > start {
			end, resume, showHyphen = breakAt, nextStart, hyphen
		}
		content := strings.ReplaceAll(text[start:end], string(softHyphen), "")
		if showHyphen {
			content += "-"
			hyphenatedLines++
		} else {
			hyphenatedLines = 0
		}
		lines = append(lines, line{text: content, at: anchor{Byte: start}, sourceEnd: end, indent: indent, lastInParagraph: forced})
		indent = 0
		start = resume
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
	return buildPageMap(book, style, face, options, true)
}

// A Biblioteca e as consultas precisam dos limites da página, sem guardar as
// linhas que só o leitor desenha. Ambas usam as mesmas quebras de página.
func buildPageMap(book *book, style *typography, face font.Face, options readingOptions, keepLines bool) []page {
	pages, _ := buildPageMapContext(context.Background(), book, style, face, options, keepLines)
	return pages
}

func buildPageMapContext(ctx context.Context, book *book, style *typography, face font.Face, options readingOptions, keepLines bool) ([]page, error) {
	options = options.normalized()
	g := options.geometry()
	bookWidth := g.w - 2*options.margin() - options.strokeWidth()
	spacing := options.lineSpacing()
	lastBaseline := g.body().Max.Y - max(options.Size/5-9, 0)
	firstBaseline := bodyArea.Min.Y + max(40, options.Size-4)
	indent := options.firstLineIndent()
	var pages []page
	bottom := min(lastBaseline, g.footerTop()-28-face.Metrics().Descent.Ceil()-options.strokeWidth())
	appendContinuedPage := func(current page) {
		intervals := len(current.lines) - 1
		if intervals > 0 {
			// Distribute unused space without changing where any line or page breaks.
			room := bottom - current.lines[intervals].y
			spread := min(max(room, 0), intervals*(spacing/16))
			for i := range current.lines {
				current.lines[i].y += i * spread / intervals
			}
		}
		pages = append(pages, current)
	}
	metrics := &layoutMetrics{Face: face, advances: make(map[rune]glyphWidth), kerns: make(map[[2]rune]fixed.Int26_6)}
	spaceDelta := options.wordSpacingDelta(metrics)
	for index, chapter := range book.chapters {
		hyphenation := book.hyphenation(chapter, options)
		current := page{chapter: index, heading: true}
		hasLines := false
		y := 275
		if chapter.title != "" {
			y += 84 * len(clippedLines(style.chapter, chapter.title, g.w-2*margin))
		}
		offset := chapter.offset
		for p, paragraph := range chapter.paragraphs {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			format := paragraphFormat{breaks: chapter.layout[p], hyphenation: hyphenation, justify: options.Align == alignJustified}
			rows := composeParagraph(metrics, paragraph, bookWidth, indent, spaceDelta, format, chapter.emphasis[p], keepLines)
			for len(rows) > 0 {
				fits := 0
				if y <= lastBaseline {
					fits = 1 + (lastBaseline-y)/spacing
				}
				if hasLines && (fits == 0 || fits == 1 && len(rows) > 1 || len(rows) == 3 && fits == 2) {
					appendContinuedPage(current)
					current = page{chapter: index}
					hasLines = false
					y = firstBaseline
					continue
				}
				count := min(len(rows), max(1, fits))
				if count >= 3 && len(rows) > count && (len(rows)-count == 1 || strings.HasSuffix(rows[count-1].text, "-")) {
					count--
				}
				if !hasLines {
					current.start = anchor{Chapter: chapter.href, Paragraph: p, Byte: rows[0].at.Byte}
					current.progress = progressAt(offset+current.start.Byte, book.length)
					hasLines = true
				}
				if keepLines {
					for index, next := range rows[:count] {
						next.at.Chapter, next.at.Paragraph, next.y = chapter.href, p, y+index*spacing
						current.lines = append(current.lines, next)
					}
				}
				y += count * spacing
				rows = rows[count:]
				if len(rows) > 0 {
					appendContinuedPage(current)
					current = page{chapter: index}
					hasLines = false
					y = firstBaseline
				}
			}
			y += options.gapAfterParagraph()
			offset += len(paragraph) + 1
		}
		pages = append(pages, current)
	}
	return pages, nil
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
	const markWidth = 449
	paintMarkAt(canvas, style, image.Pt(margin+markWidth/2, deviceHeaderCenterY), markWidth)
}

// A posição de um salto pode estar no meio da página. Só a leitura ativa
// usa essa âncora, pois a Biblioteca mostra a última posição confirmada.
func (r *reader) restProgress(position int) readingProgress {
	if r.reading && position == r.current {
		return r.pages[position].displayProgress(r.book, r.activeAnchor())
	}
	if r.shelf != nil {
		if i := r.shelf.activeBook(); i >= 0 {
			item := &r.shelf.books[i]
			if item.positionKnown && item.savedPage == position && item.path == r.bookPath && r.book != nil && item.key == r.book.key {
				return item.progress
			}
		}
	}
	return r.pages[position].progress
}

func (p page) displayProgress(b *book, at anchor) readingProgress {
	if at != p.start && at.Chapter != "" && b != nil && b.length > 0 {
		if exact, ok := b.progressForAnchor(at); ok {
			return exact
		}
	}
	return p.progress
}

func (p readingProgress) percentLabel() string {
	if p > 0 && p < 100 {
		return "<1%"
	}
	return fmt.Sprintf("%d%%", p.percent())
}

func (r *reader) sleepBookPosition() (int, bool) {
	if r.settings == settingsPDF || r.book == nil {
		return 0, false
	}
	if r.reading && r.current >= 0 && r.current < len(r.pages) {
		return r.current, true
	}
	if r.shelf != nil {
		if active := r.shelf.activeBook(); active >= 0 {
			item := r.shelf.books[active]
			if r.bookPath == item.path && r.book.key == item.key && item.savedPage >= 0 && item.savedPage < len(r.pages) {
				return item.savedPage, true
			}
		}
	}
	return 0, false
}

func (r *reader) sleepCover() *image.Gray {
	source := sleepCoverSource{r.bookPath, r.book.coverPath}
	cover, ready := r.idleSleepCover.get(source)
	if !ready {
		cover = loadCover(source.path, source.ref, image.Pt(width, height))
	}
	return cover
}

func paintSleepCover(cover *image.Gray) *image.Gray {
	canvas := blank()
	at := image.Pt((width-cover.Bounds().Dx())/2, (height-cover.Bounds().Dy())/2)
	draw.Draw(canvas, cover.Bounds().Sub(cover.Bounds().Min).Add(at), cover, cover.Bounds().Min, draw.Src)
	return canvas
}

func (r *reader) sleepCanvas() *image.Gray {
	return r.paintSleepCanvas(r.sleepCover)
}

func (r *reader) paintSleepCanvas(loadCover func() *image.Gray) *image.Gray {
	mode := r.deviceOptions.restMode()
	if mode == restDiscrete || r.settings == settingsPDF {
		return r.standardSleepCanvas()
	}
	position, showBook := r.sleepBookPosition()
	unlinked := showBook && !r.sessionBookLinked()
	if mode == restCover && showBook {
		if cover := loadCover(); cover != nil {
			return paintSleepCover(cover)
		}
	}
	if mode == restCover {
		return r.standardSleepCanvas()
	}
	if mode == restPet && !unlinked && r.integrationSync != nil {
		if cache, canvas, key := r.integrationSync.restPet(r.bookPath, r.reading && showBook); canvas != nil {
			if r.style != nil && cache.Presentation != nil {
				now := time.Now()
				if summary, show := r.sessionRest(now); show {
					poses := []string{"dormindo", "parado"}
					if summary.Minutes >= 5 {
						poses = []string{"comer", "dormindo", "parado"}
					}
					if art := r.integrationSync.cachedPetArt(cache.Presentation, poses...); art != nil {
						canvas = art
					}
					return r.paintSessionRest(canvas, cache.Presentation, summary)
				}
				data := *cache.Presentation
				poses := []string{"dormindo", "parado"}
				switch {
				case data.Health == "doente" || data.Health == "fome":
					poses = []string{"parado", "dormindo"}
					// A leitura offline pode ter mudado o estado desde a última
					// sincronização. Preserve os totais, sem repetir alertas antigos.
					if data.Date != now.Format(time.DateOnly) {
						data.Health = ""
					}
				case showBook && now.Hour() >= 6 && now.Hour() < 21:
					poses = []string{"ler", "parado", "dormindo"}
				}
				// Dados de conta são do dia da sincronização; não reapresentar como atuais.
				if data.Date != now.Format(time.DateOnly) {
					data.Today = nil
					data.Goals = nil
					data.Week = nil
					data.Sequence = nil
					data.TimeOff = nil
				}
				if art := r.integrationSync.cachedPetArt(&data, poses...); art != nil {
					canvas = art
				}
				return r.paintPetRest(canvas, &data, key, showBook)
			}
			return canvas
		}
	}
	if !showBook {
		return r.standardSleepCanvas()
	}
	return r.paintBookRest(position, time.Now(), loadCover())
}

func (r *reader) standardSleepCanvas() *image.Gray {
	canvas := blank()
	style, art := r.style, r.style.sleepArt
	origin := image.Pt((width-art.Bounds().Dx())/2, 430)
	draw.Draw(canvas, art.Bounds().Add(origin), art, art.Bounds().Min, draw.Src)
	label := shelfText(r.labels, "Em descanso", "Resting", "En reposo")
	centeredText(canvas, style.chapter, canvas.Bounds(), label, 1127, ink)
	paintMarkAt(canvas, style, image.Pt(width/2, 1563), 428)
	return canvas
}

func paintMarkAt(canvas *image.Gray, style *typography, center image.Point, width int) {
	markBounds := style.mark.Bounds()
	height := width * markBounds.Dy() / markBounds.Dx()
	topLeft := center.Sub(image.Pt(width/2, height/2))
	area := image.Rectangle{Min: topLeft, Max: topLeft.Add(image.Pt(width, height))}
	if !area.Overlaps(canvas.Bounds()) {
		return
	}
	if mark := style.marks[width]; mark != nil && area.In(canvas.Bounds()) && whiteMarkBackground(canvas, area) {
		draw.Draw(canvas, area, mark, image.Point{}, draw.Src)
		return
	}
	resize.CatmullRom.Scale(canvas, area, style.mark, markBounds, draw.Over, nil)
}

func whiteMarkBackground(canvas *image.Gray, area image.Rectangle) bool {
	for y := area.Min.Y; y < area.Max.Y; y++ {
		offset := canvas.PixOffset(area.Min.X, y)
		for _, pixel := range canvas.Pix[offset : offset+area.Dx()] {
			if pixel != white.Y {
				return false
			}
		}
	}
	return true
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
		detail = book.chapters[progress.chapter].title
		if detail == "" {
			detail = fmt.Sprintf(labels.sectionCount, progress.chapter+1, len(book.chapters))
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
	shade := lightButtons.paintPrimary(canvas, resumeArea, state)
	write(canvas, style.action, margin+43, 1082, action, shade)
	arrow(canvas, right-84, 1045, false, shade, 4)
	if notice != "" {
		write(canvas, style.detail, margin, 1205, ellipsis(style.detail, notice, track.Dx()), muted)
	}

	if manual {
		paintFooter(canvas, style, exitFooterArea, labels.exit, feedback == homeExiting)
	}
	return canvas
}

func paintPage(style *typography, labels words, book *book, pages []page, index int, pressed bool, face font.Face, options readingOptions, stroke int, at anchor, minY int, locked bool, status string, warning bool, marks readingMarks) *image.Gray {
	g := options.geometry()
	canvas := image.NewGray(g.bounds())
	rect(canvas, canvas.Bounds(), white)
	current := pages[index]
	var section chapter
	if current.chapter < len(book.chapters) {
		section = book.chapters[current.chapter]
	}
	if current.heading && minY == 0 {
		for i, row := range clippedLines(style.chapter, section.title, g.w-2*margin) {
			write(canvas, style.chapter, margin, 243+i*84, row, readingInk)
		}
	}
	paintReadingLines(canvas, current, section, face, options, stroke, at, minY, marks)

	if status == "" || (locked && !warning) {
		status = fmt.Sprintf("%d / %d · %s", index+1, len(pages), current.displayProgress(book, at).percentLabel())
	}
	paintReadingFooter(canvas, style, labels, status, pressed, locked, warning)

	return canvas
}

func paintReadingLines(canvas *image.Gray, current page, section chapter, face font.Face, options readingOptions, stroke int, at anchor, minY int, marks readingMarks) {
	metrics := face.Metrics()
	lineTop, lineBottom := metrics.Ascent.Ceil()+stroke, metrics.Descent.Ceil()+stroke
	visible := func(row line) bool {
		return row.y-lineTop >= minY && row.y-lineTop < canvas.Bounds().Max.Y && row.y+lineBottom >= canvas.Bounds().Min.Y
	}
	if (len(marks.highlights) > 0 || len(marks.notes) > 0 || marks.selection.Start.Chapter != "") && len(section.paragraphs) > 0 {
		for _, row := range current.lines {
			if visible(row) {
				paintLineHighlights(canvas, face, options, stroke, row, section, marks)
			}
		}
	}
	for i, row := range current.lines {
		if !visible(row) {
			continue
		}
		writeReadingLine(canvas, face, row, options, stroke, readingInk)
		if at.Chapter != "" && at != current.start && row.at.Chapter == at.Chapter && row.at.Paragraph == at.Paragraph && row.at.Byte <= at.Byte &&
			(i+1 == len(current.lines) || current.lines[i+1].at.Paragraph != at.Paragraph || current.lines[i+1].at.Byte > at.Byte) {
			x := options.margin() - 21
			rect(canvas, image.Rect(x, row.y-options.Size/2, x+5, row.y+2), muted)
		}
	}
}

type buttonState uint8

const (
	buttonReady buttonState = iota
	buttonPressed
	buttonDisabled
	buttonSelected
)

const (
	buttonRadius  = 12
	buttonOutline = 3
	buttonIconGap = 16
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
	radius := min(buttonRadius, area.Dx()/2, area.Dy()/2)
	roundedAction(canvas, area, radius, foreground)
	if state == buttonPressed {
		return p.background
	}
	fill := p.background
	if state == buttonSelected {
		fill = color.Gray{Y: 238}
	}
	roundedAction(canvas, area.Inset(buttonOutline), max(0, radius-buttonOutline), fill)
	if state == buttonDisabled {
		return color.Gray{Y: 102}
	}
	return foreground
}

func (p buttonPalette) paintPrimary(canvas *image.Gray, area image.Rectangle, state buttonState) color.Gray {
	if state == buttonReady {
		roundedAction(canvas, area, min(buttonRadius, area.Dx()/2, area.Dy()/2), p.foreground)
		return p.background
	}
	if state == buttonPressed {
		return p.paint(canvas, area, buttonReady)
	}
	return p.paint(canvas, area, state)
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
	paintFooter(canvas, style, footerArea, label, pressed)
}

func paintFooter(canvas *image.Gray, style *typography, area image.Rectangle, label string, pressed bool) {
	rect(canvas, image.Rect(margin, footerTop, right, footerTop+2), rule)
	paintFooterButton(canvas, style, area, label, pressed)
}

func paintFooterButton(canvas *image.Gray, style *typography, area image.Rectangle, label string, pressed bool) {
	area = area.Inset(8)
	shade := plainAction(canvas, area, pressed)
	arrow(canvas, area.Min.X+5, area.Min.Y+(area.Dy()-21)/2, true, shade, 3)
	x := area.Min.X + 50
	write(canvas, style.ui, x, centeredBaseline(style.ui, area), ellipsis(style.ui, label, area.Max.X-x-8), shade)
}

func footerButtonRegion() image.Rectangle {
	return alignedFooterButtonRegion(footerArea)
}

func alignedFooterButtonRegion(area image.Rectangle) image.Rectangle {
	button := area.Inset(8)
	// Alinhe a região para o controlador e preserve a margem branca do botão.
	return image.Rect(button.Min.X&^7, button.Min.Y&^7, (button.Max.X+7)&^7, (button.Max.Y+7)&^7)
}

func (g pageGeometry) footerButtonFrame(style *typography, label string, pressed bool) *image.Gray {
	area := alignedFooterButtonRegion(g.home())
	canvas := image.NewGray(area)
	rect(canvas, area, white)
	paintFooterButton(canvas, style, g.home(), label, pressed)
	return canvas
}

func buttonPressState(pressed bool) buttonState {
	if pressed {
		return buttonPressed
	}
	return buttonReady
}

func centeredButton(canvas *image.Gray, face font.Face, area image.Rectangle, label string, pressed bool) {
	centeredButtonState(canvas, face, area, label, buttonPressState(pressed))
}

func centeredButtonState(canvas *image.Gray, face font.Face, area image.Rectangle, label string, state buttonState) {
	shade := lightButtons.paint(canvas, area, state)
	centeredText(canvas, face, area, ellipsis(face, label, area.Dx()-32), centeredBaseline(face, area), shade)
}

func selectedButton(canvas *image.Gray, face font.Face, area image.Rectangle, label string, pressed bool) {
	state := buttonSelected
	if pressed {
		state = buttonPressed
	}
	shade := lightButtons.paint(canvas, area, state)
	const iconSize = 32
	extra := iconSize + buttonIconGap
	label = ellipsis(face, label, area.Dx()-extra-32)
	x := area.Min.X + (area.Dx()-extra-measure(face, label))/2
	y := area.Min.Y + (area.Dy()-iconSize)/2
	paintControlIcon(canvas, image.Rect(x, y, x+iconSize, y+iconSize), iconCheck, shade)
	write(canvas, face, x+extra, centeredBaseline(face, area), label, shade)
}

func primaryButton(canvas *image.Gray, face font.Face, area image.Rectangle, label string, pressed bool) {
	primaryButtonState(canvas, face, area, label, buttonPressState(pressed))
}

func primaryButtonState(canvas *image.Gray, face font.Face, area image.Rectangle, label string, state buttonState) {
	shade := lightButtons.paintPrimary(canvas, area, state)
	centeredText(canvas, face, area, ellipsis(face, label, area.Dx()-32), centeredBaseline(face, area), shade)
}

func centeredBaseline(face font.Face, area image.Rectangle) int {
	return area.Min.Y + (area.Dy()+face.Metrics().CapHeight.Round())/2
}

func paintPageStatus(canvas *image.Gray, style *typography, status string, shade color.Gray) {
	write(canvas, style.ui, (width-measure(style.ui, status))/2, centeredBaseline(style.ui, pageBack), status, shade)
}

func paintNavigationButton(canvas *image.Gray, style *typography, area image.Rectangle, label string, backward, enabled, pressed bool) {
	state := buttonPressState(pressed)
	if !enabled {
		state = buttonDisabled
	}
	shade := lightButtons.paint(canvas, area, state)
	arrowShade := shade
	if !enabled {
		arrowShade = rule
	}
	textX, arrowX := area.Min.X+24, area.Max.X-54
	if backward {
		textX, arrowX = area.Min.X+71, area.Min.X+24
	}
	write(canvas, style.ui, textX, centeredBaseline(style.ui, area), label, shade)
	arrow(canvas, arrowX, area.Min.Y+(area.Dy()-21)/2, backward, arrowShade, 3)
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
	return clippedLinesMax(face, text, width, 2)
}

func clippedLinesMax(face font.Face, text string, width, maxRows int) []string {
	if maxRows < 1 {
		return nil
	}
	lines := wrap(face, text, width)
	rows := make([]string, 0, min(len(lines), maxRows))
	for i := 0; i < len(lines) && i < maxRows; i++ {
		rows = append(rows, lines[i].text)
	}
	if len(lines) > maxRows {
		rows[maxRows-1] = ellipsis(face, rows[maxRows-1]+"…", width)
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
