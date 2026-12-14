package main

import (
	"context"
	"fmt"
	"image"
	"image/draw"

	resize "golang.org/x/image/draw"
)

const (
	shelfCoverWidth      = 335
	shelfCoverHeight     = 455
	shelfGap             = 32
	shelfSlotWidth       = (right - margin - 2*shelfGap) / shelfPageSize
	shelfDetailX         = 410
	shelfCoverInset      = 35
	shelfSlotCoverHeight = 320
)

type shelfFeedback uint8

const (
	shelfReady shelfFeedback = iota
	shelfOpening
	shelfAtStart
	shelfAtEnd
	shelfConfirmed
	shelfPreviousPressed
	shelfNextPressed
	shelfExit
	shelfSettingsPressed
)

var (
	shelfRead       = image.Rect(shelfDetailX, 605, right, 714)
	shelfBack       = image.Rect(margin, 1394, margin+295, 1497)
	shelfNext       = image.Rect(right-295, 1394, right, 1497)
	shelfPanelCover = image.Rect(margin+4, 230, 365, 714)
	shelfSettings   = image.Rect(right-310, 83, right, 159)
)

func shelfSlot(index int) image.Rectangle {
	x := margin + index*(shelfSlotWidth+shelfGap)
	return image.Rect(x, 810, x+shelfSlotWidth, 1354)
}

func paintShelf(style *typography, labels words, shelf *shelf, notice string, manual bool, feedback shelfFeedback) *image.Gray {
	canvas := blank()
	paintMark(canvas, style)
	write(canvas, style.ui, shelfSettings.Min.X-35-measure(style.ui, labels.library), 138, labels.library, ink)
	centeredButton(canvas, style.ui, shelfSettings, labels.settingsTitle, 134, feedback == shelfSettingsPressed)
	rect(canvas, image.Rect(margin, 177, right, 180), rule)

	if len(shelf.books) == 0 {
		if notice == "" {
			notice = labels.emptyShelf
		}
		write(canvas, style.detail, margin, 281, notice, ink)
		if manual {
			footer(canvas, style, labels.exit, feedback == shelfExit)
		}
		return canvas
	}

	book := shelf.books[shelf.selected]
	paintShelfPanel(canvas, style, labels, book, shelf.routeNames(book), notice, feedback == shelfOpening)
	rect(canvas, image.Rect(margin, 780, right, 783), rule)
	first := shelf.selected / shelfPageSize * shelfPageSize
	for index := first; index < min(first+shelfPageSize, len(shelf.books)); index++ {
		area := shelfSlot(index - first)
		paintShelfSlot(canvas, style, labels, shelf.books[index], area, index == shelf.selected)
	}

	paintShelfNavigation(canvas, style, labels, shelf, feedback)
	if manual {
		footer(canvas, style, labels.exit, feedback == shelfExit)
	}
	return canvas
}

func paintShelfPanel(canvas *image.Gray, style *typography, labels words, book shelfBook, route, notice string, opening bool) {
	paintShelfCover(canvas, style, book.title, book.panelCover, shelfPanelCover)
	x := shelfDetailX
	width := right - x
	title := clippedLines(style.shelfHeading, book.title, width)
	for i, line := range title {
		write(canvas, style.shelfHeading, x, 275+i*62, line, ink)
	}
	authorY := 334 + (max(1, len(title))-1)*62
	routeY := authorY + 59
	if book.author != "" {
		write(canvas, style.detail, x, authorY, ellipsis(style.detail, book.author, width), muted)
	} else {
		routeY = authorY
	}
	if route != "" {
		for i, row := range clippedLines(style.detail, fmt.Sprintf(labels.shelfRoute, route), width) {
			write(canvas, style.detail, x, routeY+i*45, row, ink)
		}
	}

	const progressY = 546
	label := labels.shelfRead
	if book.savedPage >= 0 && book.pages > 0 {
		label = labels.resumeTitle
		position := fmt.Sprintf(labels.shelfPosition, book.savedPage+1, book.pages)
		percent := fmt.Sprintf("%d%%", book.progress.percent())
		positionWidth := width - measure(style.ui, percent) - 29
		write(canvas, style.ui, x, progressY, ellipsis(style.ui, position, positionWidth), ink)
		write(canvas, style.ui, right-measure(style.ui, percent), progressY, percent, ink)
		track := image.Rect(x, progressY+21, right, progressY+32)
		rect(canvas, track, rule)
		progress := track.Dx() * book.progress.percent() / 100
		rect(canvas, image.Rect(track.Min.X, track.Min.Y, track.Min.X+progress, track.Max.Y), ink)
	} else if book.counted {
		total := shelfPages(labels, book.pages)
		if book.pages > 0 {
			total = fmt.Sprintf(labels.shelfLocalPages, total)
		}
		write(canvas, style.ui, x, progressY, total, muted)
	}

	state := buttonReady
	if opening {
		state = buttonPressed
		label = labels.shelfOpening
	}
	shade := lightButtons.paint(canvas, shelfRead, state)
	write(canvas, style.action, x+31, 676, ellipsis(style.action, label, width-130), shade)
	if !opening {
		arrow(canvas, shelfRead.Max.X-77, 646, false, shade, 4)
	}
	if notice != "" {
		write(canvas, style.ui, x, 760, ellipsis(style.ui, notice, width), ink)
	}
}

func paintShelfSlot(canvas *image.Gray, style *typography, labels words, book shelfBook, area image.Rectangle, selected bool) {
	border, shade := 2, rule
	if selected {
		border, shade = 7, ink
	}
	rect(canvas, area, shade)
	rect(canvas, area.Inset(border), white)
	coverTop := area.Min.Y + 28
	cover := image.Rect(area.Min.X+shelfCoverInset, coverTop, area.Max.X-shelfCoverInset, coverTop+shelfSlotCoverHeight)
	paintShelfCover(canvas, style, book.title, book.slotCover, cover)

	x := area.Min.X + 22
	for i, line := range clippedLines(style.shelfTitle, book.title, area.Dx()-44) {
		write(canvas, style.shelfTitle, x, area.Min.Y+410+i*43, line, ink)
	}
	if selected {
		badge := image.Rect(x, area.Max.Y-70, area.Max.X-22, area.Max.Y-20)
		rect(canvas, badge, ink)
		textX := (badge.Min.X + badge.Max.X - measure(style.ui, labels.shelfSelected)) / 2
		write(canvas, style.ui, textX, badge.Max.Y-12, labels.shelfSelected, white)
	}
}

func paintShelfNavigation(canvas *image.Gray, style *typography, labels words, shelf *shelf, feedback shelfFeedback) {
	status := fmt.Sprintf("%d / %d", shelf.selected+1, len(shelf.books))
	shade := muted
	switch feedback {
	case shelfAtStart:
		status, shade = labels.shelfFirst, ink
	case shelfAtEnd:
		status, shade = labels.shelfLast, ink
	case shelfConfirmed:
		status, shade = labels.shelfSelected, ink
	}
	write(canvas, style.ui, (width-measure(style.ui, status))/2, 1458, status, shade)
	paintShelfNavButton(canvas, style, shelfBack, labels.previousPage, true, shelf.selected > 0, feedback == shelfAtStart || feedback == shelfPreviousPressed)
	paintShelfNavButton(canvas, style, shelfNext, labels.nextPage, false, shelf.selected+1 < len(shelf.books), feedback == shelfAtEnd || feedback == shelfNextPressed)
}

func paintShelfNavButton(canvas *image.Gray, style *typography, area image.Rectangle, label string, backward, enabled, pressed bool) {
	state := buttonReady
	switch {
	case pressed:
		state = buttonPressed
	case !enabled:
		state = buttonDisabled
	}
	shade := lightButtons.paint(canvas, area, state)
	textX, arrowX := area.Min.X+24, area.Max.X-54
	if backward {
		textX, arrowX = area.Min.X+71, area.Min.X+24
	}
	write(canvas, style.ui, textX, 1458, label, shade)
	arrow(canvas, arrowX, 1435, backward, shade, 3)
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

func paintShelfCover(canvas *image.Gray, style *typography, title string, art *image.Gray, bounds image.Rectangle) {
	center := (bounds.Min.X + bounds.Max.X) / 2
	fallbackWidth := min(bounds.Dx(), bounds.Dy()*2/3)
	frame := image.Rect(center-fallbackWidth/2, bounds.Min.Y, center-fallbackWidth/2+fallbackWidth, bounds.Max.Y)
	if art != nil {
		size := art.Bounds().Size()
		frame = image.Rect(center-size.X/2, bounds.Max.Y-size.Y, center-size.X/2+size.X, bounds.Max.Y)
	}
	rect(canvas, frame.Inset(-2), ink)
	if art != nil {
		draw.Draw(canvas, frame, art, art.Bounds().Min, draw.Src)
		return
	}
	rect(canvas, frame, white)
	rect(canvas, image.Rect(frame.Min.X+13, frame.Min.Y, frame.Min.X+17, frame.Max.Y), rule)
	rect(canvas, image.Rect(frame.Min.X+25, frame.Min.Y+48, frame.Max.X-15, frame.Min.Y+51), ink)
	for i, line := range clippedLines(style.ui, title, frame.Dx()-40) {
		write(canvas, style.ui, frame.Min.X+25, frame.Min.Y+109+i*43, line, ink)
	}
}

func shelfPages(labels words, pages int) string {
	switch {
	case pages == 1:
		return labels.onePage
	case pages > 1:
		return fmt.Sprintf(labels.pageTotal, pages)
	default:
		return labels.pagesUnavailable
	}
}

func (r *reader) touchShelf(ctx context.Context, point image.Point) error {
	if point.In(shelfSettings) {
		if err := r.confirmButton(ctx, r.shelfCanvas(shelfSettingsPressed)); err != nil {
			return err
		}
		r.settings = settingsReady
		return r.show(ctx, false)
	}
	s := r.shelf
	if len(s.books) == 0 {
		return nil
	}
	first := s.selected / shelfPageSize * shelfPageSize
	switch {
	case point.In(shelfRead):
		return r.openShelfBook(ctx, s.selected)
	case point.In(shelfBack):
		return r.navigateShelf(ctx, -1)
	case point.In(shelfNext):
		return r.navigateShelf(ctx, 1)
	}
	for index := first; index < min(first+shelfPageSize, len(s.books)); index++ {
		if point.In(shelfSlot(index - first)) {
			return r.moveShelf(ctx, index-s.selected, shelfReady)
		}
	}
	return nil
}
