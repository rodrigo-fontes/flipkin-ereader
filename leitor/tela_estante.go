package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"

	resize "golang.org/x/image/draw"
)

const (
	shelfCoverWidth  = 335
	shelfCoverHeight = 455
	shelfGap         = 32
	shelfSlotWidth   = (right - margin - 2*shelfGap) / shelfPageSize
	shelfBase        = 1244
)

var (
	shelfPanel = image.Rect(margin, 191, right, 803)
	shelfRead  = image.Rect(480, 625, right-40, 744)
	shelfBack  = image.Rect(515, footerTop+2, 800, footerTop+118)
	shelfNext  = image.Rect(885, footerTop+2, right, footerTop+118)
	paper      = color.Gray{Y: 245}
)

func shelfSlot(index int) image.Rectangle {
	x := margin + index*(shelfSlotWidth+shelfGap)
	return image.Rect(x, 909, x+shelfSlotWidth, 1410)
}

func paintShelf(style *typography, labels words, shelf *shelf, notice string, manual bool) *image.Gray {
	canvas := blank()
	paintMark(canvas, style)
	write(canvas, style.ui, right-measure(style.ui, labels.library), 138, labels.library, ink)

	if len(shelf.books) == 0 {
		if notice == "" {
			notice = labels.emptyShelf
		}
		write(canvas, style.detail, margin, 306, notice, ink)
		if manual {
			footer(canvas, style, labels.exit)
		}
		return canvas
	}

	book := shelf.books[shelf.selected]
	paintShelfPanel(canvas, style, labels, book, shelf.routeNames(book), notice)
	first := shelf.selected / shelfPageSize * shelfPageSize
	end := min(first+shelfPageSize, len(shelf.books))
	count := fmt.Sprintf(labels.shelfCount, len(shelf.books))
	if len(shelf.books) == 1 {
		count = labels.oneBook
	}
	write(canvas, style.ui, margin, 872, count, muted)
	rect(canvas, image.Rect(margin, shelfBase, right, shelfBase+7), ink)
	rect(canvas, image.Rect(margin, shelfBase+7, right, shelfBase+21), rule)
	for index := first; index < end; index++ {
		area := shelfSlot(index - first)
		paintShelfSlot(canvas, style, labels, shelf.books[index], area, index == shelf.selected)
	}

	if manual {
		footer(canvas, style, labels.exit)
	} else if len(shelf.books) > shelfPageSize {
		rect(canvas, image.Rect(margin, footerTop, right, footerTop+2), rule)
	}
	if first > 0 {
		write(canvas, style.ui, shelfBack.Min.X, 1591, labels.previousPage, ink)
	}
	if end < len(shelf.books) {
		write(canvas, style.ui, right-measure(style.ui, labels.nextPage), 1591, labels.nextPage, ink)
	}
	if len(shelf.books) > shelfPageSize && !manual {
		page := fmt.Sprintf("%d/%d", first/shelfPageSize+1, (len(shelf.books)+shelfPageSize-1)/shelfPageSize)
		write(canvas, style.ui, margin, 1591, page, muted)
	}
	return canvas
}

func paintShelfPanel(canvas *image.Gray, style *typography, labels words, book shelfBook, route, notice string) {
	rect(canvas, shelfPanel, paper)
	cover := image.Rect(121, 259, 441, 726)
	paintShelfCover(canvas, style, book, cover, false)

	x := shelfRead.Min.X
	width := shelfRead.Dx()
	baseline := 305
	for _, line := range clippedLines(style.shelfHeading, book.title, width) {
		write(canvas, style.shelfHeading, x, baseline, line, ink)
		baseline += 66
	}
	if book.author != "" {
		write(canvas, style.action, x, baseline+1, ellipsis(style.action, book.author, width), muted)
	}
	progressY := 542
	if route != "" {
		rows := clippedLines(style.ui, fmt.Sprintf(labels.shelfRoute, route), width)
		for i, row := range rows {
			write(canvas, style.ui, x, 481+i*41, row, ink)
		}
		if len(rows) == 2 {
			progressY = 570
		}
	}
	label := labels.shelfRead
	if book.savedPage >= 0 && book.pages > 0 {
		label = labels.resumeTitle
		position := fmt.Sprintf(labels.shelfPosition, book.savedPage+1, book.pages)
		percent := fmt.Sprintf("%d%%", book.percent)
		positionWidth := width - measure(style.ui, percent) - 29
		write(canvas, style.ui, x, progressY, ellipsis(style.ui, position, positionWidth), ink)
		write(canvas, style.ui, x+width-measure(style.ui, percent), progressY, percent, ink)
		track := image.Rect(x, progressY+22, x+width, progressY+33)
		rect(canvas, track, rule)
		progress := track.Dx() * book.percent / 100
		rect(canvas, image.Rect(track.Min.X, track.Min.Y, track.Min.X+progress, track.Max.Y), ink)
	} else {
		total := shelfPages(labels, book.pages)
		if book.pages > 0 {
			total = fmt.Sprintf(labels.shelfLocalPages, total)
		}
		write(canvas, style.ui, x, progressY, total, ink)
	}
	if notice != "" {
		write(canvas, style.ui, x, 786, ellipsis(style.ui, notice, width), ink)
	}

	rect(canvas, shelfRead, ink)
	write(canvas, style.action, x+34, 700, ellipsis(style.action, label, width-136), white)
	arrow(canvas, shelfRead.Max.X-77, 672, false, white, 4)
}

func paintShelfSlot(canvas *image.Gray, style *typography, labels words, book shelfBook, area image.Rectangle, selected bool) {
	cover := image.Rect(area.Min.X+25, area.Min.Y, area.Max.X-25, shelfBase)
	paintShelfCover(canvas, style, book, cover, selected)
	if selected {
		rect(canvas, image.Rect(area.Min.X+10, shelfBase+27, area.Min.X+68, shelfBase+34), ink)
	}
	x := area.Min.X + 10
	textWidth := area.Dx() - 20
	rows := clippedLines(style.shelfTitle, book.title, textWidth)
	for i, line := range rows {
		write(canvas, style.shelfTitle, x, 1326+i*44, line, ink)
	}
	write(canvas, style.ui, x, 1326+(len(rows)-1)*44+46, shelfPages(labels, book.pages), muted)
}

func paintShelfCover(canvas *image.Gray, style *typography, book shelfBook, bounds image.Rectangle, selected bool) {
	art := book.cover
	center := (bounds.Min.X + bounds.Max.X) / 2
	frame := image.Rect(center-bounds.Dy()/3, bounds.Min.Y, center+bounds.Dy()/3, bounds.Max.Y)
	if art != nil {
		size := art.Bounds().Size()
		width, height := bounds.Dx(), bounds.Dy()
		if size.X*height > size.Y*width {
			height = max(1, width*size.Y/size.X)
		} else {
			width = max(1, height*size.X/size.Y)
		}
		frame = image.Rect(center-width/2, bounds.Max.Y-height, center-width/2+width, bounds.Max.Y)
	}
	border := 2
	if selected {
		border = 5
	}
	rect(canvas, frame.Inset(-border), ink)
	if art != nil {
		resize.CatmullRom.Scale(canvas, frame, art, art.Bounds(), draw.Src, nil)
		return
	}
	rect(canvas, frame, white)
	rect(canvas, image.Rect(frame.Min.X+13, frame.Min.Y, frame.Min.X+17, frame.Max.Y), rule)
	rect(canvas, image.Rect(frame.Min.X+36, frame.Min.Y+48, frame.Max.X-30, frame.Min.Y+51), ink)
	for i, line := range clippedLines(style.ui, book.title, frame.Dx()-66) {
		write(canvas, style.ui, frame.Min.X+36, frame.Min.Y+109+i*43, line, ink)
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
	s := r.shelf
	if len(s.books) == 0 {
		return nil
	}
	first := s.selected / shelfPageSize * shelfPageSize
	switch {
	case point.In(shelfRead):
		return r.openShelfBook(ctx, s.selected)
	case point.In(shelfBack) && first > 0:
		return r.moveShelf(ctx, first-shelfPageSize-s.selected)
	case point.In(shelfNext) && first+shelfPageSize < len(s.books):
		return r.moveShelf(ctx, first+shelfPageSize-s.selected)
	}
	for index := first; index < min(first+shelfPageSize, len(s.books)); index++ {
		if point.In(shelfSlot(index - first)) {
			return r.moveShelf(ctx, index-s.selected)
		}
	}
	return nil
}
