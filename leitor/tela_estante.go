package main

import (
	"context"
	"fmt"
	"image"
	"image/draw"

	resize "golang.org/x/image/draw"
)

const (
	shelfCoverWidth      = 480
	shelfCoverHeight     = 704
	shelfGap             = 28
	shelfSlotWidth       = (right - margin - 2*shelfGap) / 3
	shelfSlotCoverWidth  = 236
	shelfCoverInset      = (shelfSlotWidth - shelfSlotCoverWidth) / 2
	shelfSlotCoverHeight = 346
)

type shelfFeedback uint8

const (
	shelfReady shelfFeedback = iota
	shelfOpening
	shelfPreviousPressed
	shelfNextPressed
	shelfSettingsPressed
	shelfHomePressed
)

var (
	shelfTotalsRead   = image.Rect(margin, footerTop, 688, footerTop+actionHeight)
	shelfTotalsBrowse = image.Rect(720, footerTop, right, footerTop+actionHeight)
	shelfRead         = image.Rect(232, 1210, 1032, 1330)
	shelfPanelCover   = image.Rect(392, 224, 392+shelfCoverWidth, 224+shelfCoverHeight)
	shelfSettings     = image.Rect(1080, 56, 1200, 176)
	shelfSearchButton = image.Rect(952, 56, 1072, 176)
	shelfBrowse       = image.Rect(232, 1354, 1032, 1474)
	shelfHome         = image.Rect(margin, 200, margin+300, 306)
	shelfClear        = image.Rect(820, 200, right, 306)
)

func shelfSlot(index int) image.Rectangle {
	x := margin + (index%3)*(shelfSlotWidth+shelfGap)
	y := 320 + (index/3)*568
	return image.Rect(x, y, x+shelfSlotWidth, y+556)
}

func shelfSlotCover(area image.Rectangle) image.Rectangle {
	topLeft := area.Min.Add(image.Pt(shelfCoverInset, 16))
	return image.Rectangle{Min: topLeft, Max: topLeft.Add(image.Pt(shelfSlotCoverWidth, shelfSlotCoverHeight))}
}

func (s *shelf) bookArea(slot int) image.Rectangle {
	if !s.largeRows {
		return shelfSlot(slot)
	}
	y := 310 + slot*385
	return image.Rect(margin, y, right, y+370)
}

func (s *shelf) coverArea(slot int) image.Rectangle {
	area := s.bookArea(slot)
	if !s.largeRows {
		return shelfSlotCover(area)
	}
	origin := area.Min.Add(image.Pt(16, 10))
	return image.Rectangle{Min: origin, Max: origin.Add(image.Pt(shelfSlotCoverWidth, shelfSlotCoverHeight))}
}

func shelfText(labels words, pt, en, es string) string {
	switch labels.resumeTitle {
	case translations["pt"].resumeTitle:
		return pt
	case translations["es"].resumeTitle:
		return es
	default:
		return en
	}
}

func (r *reader) shelfShowsReadingDetails() bool {
	i := r.shelf.activeBook()
	if !r.shelf.continueView || i < 0 || r.notice != "" || r.book == nil {
		return false
	}
	samePath := r.bookPath == r.shelf.books[i].path || movedBookCandidatePath(r.shelf.dir, r.bookPath) == r.shelf.books[i].path
	return samePath && sameEPUBFile(r.book.source, r.shelf.books[i].info)
}

func (r *reader) shelfReadingTotals() *readingTotals {
	if !r.shelfShowsReadingDetails() {
		return nil
	}
	return r.pairedReadingTotals()
}

func paintShelf(style *typography, labels words, shelf *shelf, notice string, feedback shelfFeedback, openingIndex int, dark, withTotals bool) *image.Gray {
	canvas := blank()
	paintMark(canvas, style)
	title := labels.library
	active := shelf.activeBook()
	detail := shelf.continueView && active >= 0
	if detail {
		title = shelfText(labels, "Início", "Home", "Inicio")
	}
	headerRight := 928
	write(canvas, style.ui, headerRight-measure(style.ui, title), deviceHeaderLabelY, title, ink)
	settingsShade := plainAction(canvas, shelfSettings, feedback == shelfSettingsPressed)
	gearInset := image.Pt((shelfSettings.Dx()-settingsGearSize)/2, (shelfSettings.Dy()-settingsGearSize)/2)
	paintSettingsGear(canvas, shelfSettings.Min.Add(gearInset), settingsShade)
	paintShelfSearchIcon(canvas, image.Pt(1007, 111))
	rect(canvas, image.Rect(margin, deviceHeaderRuleY, right, deviceHeaderRuleY+2), rule)
	if detail {
		read, browse := shelfRead, shelfBrowse
		if withTotals {
			read, browse = shelfTotalsRead, shelfTotalsBrowse
		}
		paintShelfPanel(canvas, style, labels, shelf.books[active], shelf.routeNames(shelf.books[active]), feedback == shelfOpening && openingIndex == active, dark, read)
		text := shelfText(labels, "Ver biblioteca", "View library", "Ver biblioteca")
		shade := lightButtons.paint(canvas, browse, buttonReady)
		if withTotals {
			x := browse.Min.X + (browse.Dx()-measure(style.ui, text)-56)/2
			write(canvas, style.ui, x, centeredBaseline(style.ui, browse), text, shade)
			arrow(canvas, x+measure(style.ui, text)+20, browse.Min.Y+50, false, shade, 3)
		} else {
			centeredText(canvas, style.action, browse, text, centeredBaseline(style.action, browse), shade)
			arrow(canvas, browse.Max.X-76, browse.Min.Y+50, false, shade, 3)
		}
	} else if len(shelf.books) == 0 {
		paintEmptyShelf(canvas, style, labels)
	} else {
		centeredButton(canvas, style.ui, shelfOrganize, shelf.organizationLabel(labels), false)
		if shelf.query == "" {
			centeredButton(canvas, style.settingsDetail, shelfSuggestions, shelfText(labels, "Sugestões", "Suggestions", "Sugerencias"), false)
			if active >= 0 {
				label := labels.home
				shade := plainAction(canvas, shelfHome, feedback == shelfHomePressed)
				arrow(canvas, shelfHome.Min.X+6, shelfHome.Min.Y+(shelfHome.Dy()-28)/2, true, shade, 4)
				write(canvas, style.ui, shelfHome.Min.X+58, centeredBaseline(style.ui, shelfHome), label, shade)
			}
			count := fmt.Sprintf(shelfText(labels, "%d livros", "%d books", "%d libros"), len(shelf.matchingBooks()))
			if len(shelf.matchingBooks()) == 1 {
				count = shelfText(labels, "1 livro", "1 book", "1 libro")
			}
			write(canvas, style.settingsDetail, right-measure(style.settingsDetail, count), 258, count, muted)
		} else {
			query := "“" + shelf.query + "”"
			paintShelfSearchIcon(canvas, image.Pt(margin+15, 250))
			write(canvas, style.ui, margin+52, 244, ellipsis(style.ui, query, shelfOrganize.Min.X-margin-72), ink)
			count := fmt.Sprintf(shelfText(labels, "%d resultados", "%d results", "%d resultados"), len(shelf.matchingBooks()))
			if len(shelf.matchingBooks()) == 1 {
				count = shelfText(labels, "1 resultado", "1 result", "1 resultado")
			}
			write(canvas, style.settingsDetail, margin+52, 286, count, muted)
			centeredButton(canvas, style.ui, shelfClear, shelfText(labels, "Limpar busca", "Clear search", "Borrar búsqueda"), false)
		}
		if shelf.pageCount() == 0 {
			message := shelfText(labels, "Nenhum livro com esse termo", "No books match this search", "Ningún libro coincide con la búsqueda")
			if shelf.query == "" {
				message = shelfText(labels, "Nenhum livro nesta seleção", "No books in this selection", "No hay libros en esta selección")
			}
			write(canvas, style.detail, margin, 380, message, ink)
		}
		for slot, index := range shelf.visibleBooks() {
			opening := feedback == shelfOpening && openingIndex == index
			area := shelf.bookArea(slot)
			if shelf.largeRows {
				paintLargeShelfRow(canvas, style, labels, shelf.books[index], area, shelf.coverArea(slot), index == active, opening, dark)
			} else {
				paintShelfSlot(canvas, style, labels, shelf.books[index], area, index == active, opening, dark)
			}
		}
		if shelf.pageCount() > 0 && (shelf.query == "" || shelf.pageCount() > 1) {
			paintShelfNavigation(canvas, style, labels, shelf, feedback)
		}
	}
	if notice != "" {
		baseline := 1478
		if detail || shelf.pageCount() == 0 {
			baseline = 1550
		}
		rect(canvas, image.Rect(margin, baseline-32, right, baseline+8), white)
		write(canvas, style.settingsDetail, margin, baseline, ellipsis(style.settingsDetail, notice, right-margin), muted)
	}
	return canvas
}

func paintShelfSearchIcon(canvas *image.Gray, center image.Point) {
	for y := -19; y <= 19; y++ {
		for x := -19; x <= 19; x++ {
			if d := x*x + y*y; d >= 14*14 && d <= 19*19 {
				canvas.SetGray(center.X+x, center.Y+y, ink)
			}
		}
	}
	for i := 11; i < 28; i++ {
		rect(canvas, image.Rect(center.X+i, center.Y+i, center.X+i+6, center.Y+i+6), ink)
	}
}

func paintEmptyShelf(canvas *image.Gray, style *typography, labels words) {
	art := image.Rect(452, 250, 812, 580)
	if style.sleepArt != nil {
		resize.NearestNeighbor.Scale(canvas, art, style.sleepArt, style.sleepArt.Bounds(), draw.Over, nil)
	}
	title := shelfText(labels, "Nenhum livro ainda", "No books yet", "Aún no hay libros")
	centeredText(canvas, style.shelfHeading, canvas.Bounds(), title, 670, ink)
	steps := [...]string{
		shelfText(labels, "Conecte o aparelho ao computador pelo cabo USB.", "Connect the device to a computer with the USB cable.", "Conecta el dispositivo al ordenador con el cable USB."),
		shelfText(labels, "Copie arquivos EPUB para FlipKin/livros.", "Copy EPUB files to FlipKin/livros.", "Copia archivos EPUB en FlipKin/livros."),
		shelfText(labels, "Ejete o aparelho no computador. Os livros aparecem aqui.", "Eject the device on the computer. Your books show up here.", "Expulsa el dispositivo en el ordenador. Los libros aparecen aquí."),
	}
	for i, step := range steps {
		y := 740 + i*136
		badge := image.Rect(104, y, 176, y+72)
		rect(canvas, badge, ink)
		rect(canvas, badge.Inset(3), white)
		centeredText(canvas, style.ui, badge, fmt.Sprint(i+1), centeredBaseline(style.ui, badge), ink)
		paintSettingsText(canvas, style, step, 204, y+28, 900)
	}
	write(canvas, style.groupLabel, 104, 1184, shelfText(labels, "Pasta no aparelho", "Folder on the device", "Carpeta en el dispositivo"), muted)
	folder := image.Rect(104, 1204, 1160, 1310)
	rect(canvas, folder, rule)
	rect(canvas, folder.Inset(2), white)
	write(canvas, style.ui, 128, centeredBaseline(style.ui, folder), "FlipKin/livros/", ink)
}

func paintShelfProgress(canvas *image.Gray, bar image.Rectangle, value int) {
	rect(canvas, bar, ink)
	rect(canvas, bar.Inset(2), white)
	rect(canvas, image.Rect(bar.Min.X, bar.Min.Y, bar.Min.X+bar.Dx()*value/100, bar.Max.Y), ink)
}

func paintShelfPanel(canvas *image.Gray, style *typography, labels words, book shelfBook, route string, opening, dark bool, read image.Rectangle) {
	paintShelfCover(canvas, style, book.title, book.panelCover, shelfPanelCover, dark)
	title := ellipsis(style.shelfHeading, book.title, right-margin)
	centeredText(canvas, style.shelfHeading, canvas.Bounds(), title, 1001, ink)
	author := ellipsis(style.detail, book.author, right-margin)
	centeredText(canvas, style.detail, canvas.Bounds(), author, 1057, muted)
	if route != "" {
		text := ellipsis(style.settingsDetail, fmt.Sprintf(labels.shelfRoute, route), right-margin)
		centeredText(canvas, style.settingsDetail, canvas.Bounds(), text, 1090, muted)
	}
	value := book.progress.percent()
	paintShelfProgress(canvas, image.Rect(332, 1102, 932, 1114), value)
	position := fmt.Sprintf(shelfText(labels, "Página %d de %d", "Page %d of %d", "Página %d de %d"), book.savedPage+1, book.pages)
	progress := fmt.Sprintf("%s · %d%%", position, value)
	centeredText(canvas, style.ui, canvas.Bounds(), progress, 1162, ink)
	state, label := buttonReady, labels.resumeTitle
	if opening {
		state, label = buttonPressed, labels.shelfOpening
	}
	shade := lightButtons.paintPrimary(canvas, read, state)
	centeredText(canvas, style.action, read, label, centeredBaseline(style.action, read), shade)
}

func paintShelfSlot(canvas *image.Gray, style *typography, labels words, book shelfBook, area image.Rectangle, reading, opening, dark bool) {
	card := image.Rect(area.Min.X+20, area.Min.Y+22, area.Max.X-20, area.Min.Y+443)
	badgeOrigin := card.Min
	if book.slotCover == nil {
		paintShelfTextCover(canvas, style, book, card, dark)
	} else {
		cover := shelfSlotCover(area)
		paintShelfCover(canvas, style, book.title, book.slotCover, cover, dark)
		badgeOrigin = cover.Min.Add(image.Pt(12, 12))
		baseline := area.Min.Y + 400
		for _, line := range clippedLines(style.shelfCardStatus, book.title, card.Dx()) {
			centeredText(canvas, style.shelfCardStatus, card, line, baseline, ink)
			baseline += 34
		}
		author := ellipsis(style.shelfCardAuthor, book.author, card.Dx())
		centeredText(canvas, style.shelfCardAuthor, card, author, baseline, ink)
	}
	if reading {
		tag := shelfText(labels, "LENDO", "READING", "LEYENDO")
		badgeWidth := measure(style.shelfCardStatus, tag) + 52
		badge := image.Rectangle{Min: badgeOrigin, Max: badgeOrigin.Add(image.Pt(badgeWidth, 52))}
		rect(canvas, badge, ink)
		centeredText(canvas, style.shelfCardStatus, badge, tag, centeredBaseline(style.shelfCardStatus, badge), white)
	}

	status := image.Rect(card.Min.X, area.Min.Y+485, card.Max.X, area.Min.Y+522)
	if opening {
		rect(canvas, status, ink)
		centeredText(canvas, style.shelfCardStatus, status, labels.shelfOpening, centeredBaseline(style.shelfCardStatus, status), white)
		return
	}
	baseline := centeredBaseline(style.shelfCardStatus, status)
	value := book.progress.percent()
	switch {
	case value >= 100:
		centeredText(canvas, style.shelfCardStatus, status, shelfText(labels, "Lido", "Read", "Leído"), baseline, ink)
	case value > 0 || book.positionKnown && book.savedPage >= 0:
		label := fmt.Sprintf("%d%%", value)
		progress := shelfSlotCover(area)
		x := progress.Max.X - measure(style.shelfCardStatus, label)
		y := (status.Min.Y + status.Max.Y) / 2
		paintShelfProgress(canvas, image.Rect(progress.Min.X, y-7, x-16, y+7), value)
		write(canvas, style.shelfCardStatus, x, baseline, label, ink)
	case book.readAt.IsZero():
		centeredText(canvas, style.shelfCardStatus, status, shelfText(labels, "Novo", "New", "Nuevo"), baseline, ink)
	}
}

func paintShelfTextCover(canvas *image.Gray, style *typography, book shelfBook, cover image.Rectangle, dark bool) {
	rect(canvas, cover, ink)
	rect(canvas, image.Rect(cover.Min.X+13, cover.Min.Y+3, cover.Max.X-3, cover.Max.Y-3), white)
	x := cover.Min.X + 32
	textWidth := cover.Max.X - x - 18
	titleLines := clippedLines(style.shelfCoverTitle, book.title, textWidth)
	baseline := cover.Min.Y + 128
	for i, line := range titleLines {
		write(canvas, style.shelfCoverTitle, x, baseline+i*55, line, ink)
	}
	author := ellipsis(style.shelfCardAuthor, book.author, textWidth)
	authorBaseline := baseline + (max(len(titleLines), 1)-1)*55 + 43
	write(canvas, style.shelfCardAuthor, x, authorBaseline, author, ink)
	if dark {
		invertCover(canvas, cover)
	}
}

func paintLargeShelfRow(canvas *image.Gray, style *typography, labels words, book shelfBook, area, cover image.Rectangle, reading, opening, dark bool) {
	paintShelfCover(canvas, style, book.title, book.slotCover, cover, dark)
	x := cover.Max.X + 44
	textWidth := area.Max.X - x - 24
	baseline := area.Min.Y + 94
	for _, line := range clippedLines(style.shelfHeading, book.title, textWidth) {
		write(canvas, style.shelfHeading, x, baseline, line, ink)
		baseline += 60
	}
	write(canvas, style.detail, x, baseline, ellipsis(style.detail, book.author, textWidth), muted)

	status := ""
	value := book.progress.percent()
	switch {
	case opening:
		status = labels.shelfOpening
	case value >= 100:
		status = shelfText(labels, "Lido", "Read", "Leído")
	case reading:
		status = fmt.Sprintf(shelfText(labels, "Lendo · %d%%", "Reading · %d%%", "Leyendo · %d%%"), value)
	case value > 0 || book.positionKnown && book.savedPage >= 0:
		status = fmt.Sprintf("%d%%", value)
	case book.readAt.IsZero():
		status = shelfText(labels, "Novo", "New", "Nuevo")
	}
	write(canvas, style.action, x, area.Min.Y+292, ellipsis(style.action, status, textWidth), ink)
	if !opening && value > 0 && value < 100 {
		paintShelfProgress(canvas, image.Rect(x, area.Min.Y+318, x+min(460, textWidth), area.Min.Y+334), value)
	}
	paintSettingsRowRule(canvas, area)
}

func paintShelfNavigation(canvas *image.Gray, style *typography, labels words, shelf *shelf, feedback shelfFeedback) {
	pages := shelf.pageCount()
	paintPageStatus(canvas, style, fmt.Sprintf(shelfText(labels, "Tela %d de %d", "Screen %d of %d", "Pantalla %d de %d"), shelf.page+1, pages), muted)
	paintNavigationButton(canvas, style, pageBack, labels.previousPage, true, shelf.page > 0, feedback == shelfPreviousPressed)
	paintNavigationButton(canvas, style, pageNext, labels.nextPage, false, shelf.page+1 < pages, feedback == shelfNextPressed)
}

func fitShelfCover(art *image.Gray, size image.Point) *image.Gray {
	if art == nil {
		return nil
	}
	source := art.Bounds().Size()
	if source.X*size.Y > source.Y*size.X {
		size.Y = max(1, size.X*source.Y/source.X)
	} else {
		size.X = max(1, size.Y*source.X/source.Y)
	}
	fitted := image.NewGray(image.Rectangle{Max: size})
	resize.CatmullRom.Scale(fitted, fitted.Bounds(), art, art.Bounds(), draw.Src, nil)
	return fitted
}

func invertCover(canvas *image.Gray, frame image.Rectangle) {
	frame = frame.Intersect(canvas.Bounds())
	for y := frame.Min.Y; y < frame.Max.Y; y++ {
		start := canvas.PixOffset(frame.Min.X, y)
		row := canvas.Pix[start : start+frame.Dx()]
		for i := range row {
			row[i] = 255 - row[i]
		}
	}
}

func paintShelfCover(canvas *image.Gray, style *typography, title string, art *image.Gray, bounds image.Rectangle, dark bool) {
	center := (bounds.Min.X + bounds.Max.X) / 2
	fallbackWidth := min(bounds.Dx(), bounds.Dy()*2/3)
	fallbackHeight := fallbackWidth * 3 / 2
	frame := image.Rect(center-fallbackWidth/2, bounds.Max.Y-fallbackHeight, center-fallbackWidth/2+fallbackWidth, bounds.Max.Y)
	if art != nil {
		size := art.Bounds().Size()
		frame = image.Rect(center-size.X/2, bounds.Max.Y-size.Y, center-size.X/2+size.X, bounds.Max.Y)
	}
	border := 2
	if dark {
		border = 3
		// Compensa a inversão global só onde a capa foi composta, antes
		// de sobrepor avisos. A imagem compartilhada do cache fica intacta.
		defer invertCover(canvas, frame)
	}
	rect(canvas, frame.Inset(-border), ink)
	if art != nil {
		draw.Draw(canvas, frame, art, art.Bounds().Min, draw.Src)
		return
	}
	rect(canvas, frame, white)
	rect(canvas, image.Rect(frame.Min.X+13, frame.Min.Y, frame.Min.X+17, frame.Max.Y), rule)
	rect(canvas, image.Rect(frame.Min.X+25, frame.Min.Y+48, frame.Max.X-15, frame.Min.Y+51), ink)
	if frame.Dx() < 225 {
		y := (frame.Min.Y + frame.Max.Y) / 2
		paintSettingsIcon(canvas, image.Rect(center-34, y-34, center+34, y+34), iconReading, ink)
		return
	}
	for i, line := range clippedLines(style.ui, title, frame.Dx()-40) {
		write(canvas, style.ui, frame.Min.X+25, frame.Min.Y+109+i*43, line, ink)
	}
}

func (r *reader) touchShelf(ctx context.Context, point image.Point) error {
	if r.shelfSearch != nil {
		return r.touchShelfSearch(ctx, point)
	}
	s := r.shelf
	switch {
	case point.In(shelfSettings):
		r.cancelBookOpen()
		if err := r.confirmButton(ctx, r.shelfCanvas(shelfSettingsPressed)); err != nil {
			return err
		}
		return r.openSettings(ctx)
	case point.In(shelfSearchButton):
		r.cancelBookOpen()
		query := s.query
		r.searchKeyboard = keyboard{}
		r.shelfSearch = &query
		return r.showShelf(ctx, shelfReady, false)
	}
	active := s.activeBook()
	if s.continueView && active >= 0 {
		read, browse := shelfRead, shelfBrowse
		totals := r.shelfReadingTotals()
		if totals != nil {
			read, browse = shelfTotalsRead, shelfTotalsBrowse
		}
		switch {
		case point.In(read) || point.In(shelfPanelCover):
			return r.openShelfBook(ctx, active)
		case point.In(browse):
			return r.navigateShelf(ctx, 1)
		case point.In(bookLinkHomeArea(totals)) && r.canLinkHomeBook():
			return r.showBookLinkEntry(ctx, active, true)
		}
		return nil
	}
	switch {
	case point.In(shelfSuggestions) && s.query == "" && len(s.books) > 0:
		r.cancelBookOpen()
		r.settings = settingsReadingSuggestions
		return r.show(ctx, true)
	case point.In(shelfOrganize) && len(s.books) > 0:
		return r.openShelfOrganization(ctx)
	case point.In(shelfHome) && active >= 0 && s.query == "":
		r.cancelBookOpen()
		if err := r.confirmButton(ctx, r.shelfCanvas(shelfHomePressed)); err != nil {
			return err
		}
		s.continueView = true
	case point.In(shelfClear) && s.query != "":
		s.query = ""
		s.page = min(s.pageBeforeSearch, max(0, s.pageCount()-1))
	case point.In(pageBack):
		return r.navigateShelf(ctx, -1)
	case point.In(pageNext):
		return r.navigateShelf(ctx, 1)
	default:
		for slot, index := range s.visibleBooks() {
			if point.In(s.bookArea(slot)) {
				if r.canLinkBooks() {
					return r.showBookLinkEntry(ctx, index, false)
				}
				return r.openShelfBook(ctx, index)
			}
		}
		return nil
	}
	r.notice = ""
	return r.showShelf(ctx, shelfReady, s.continueView)
}
