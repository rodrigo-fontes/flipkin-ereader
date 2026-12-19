package main

import (
	"context"
	"fmt"
	"image"
	"sort"
	"strings"
)

const chaptersPerScreen = 6

var (
	chaptersPrevious = image.Rect(720, footerActionY, 952, footerActionY+actionHeight)
	chaptersNext     = image.Rect(968, footerActionY, right, footerActionY+actionHeight)
)

func (r *reader) chaptersCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	style := r.style
	paintSettingsHeader(canvas, style, r.pairingText("Sumário", "Contents", "Índice"))
	if r.book != nil {
		paintSettingsEntry(canvas, style, settingsRow(0), r.bookSearchLabel(), "", iconSearch, pressed)
		start := r.chaptersScreen * chaptersPerScreen
		end := min(start+chaptersPerScreen, len(r.book.chapters))
		for index := start; index < end; index++ {
			ch := r.book.chapters[index]
			title := strings.TrimSpace(ch.title)
			if title == "" {
				title = fmt.Sprintf(r.labels.chapter, index+1)
			}
			area := settingsRow(index - start + 1)
			paintSettingsEntry(canvas, style, area, title, "", iconReading, pressed)
		}
	}
	footer(canvas, style, jumpLabel(r.labels), pressed == footerArea)
	pages := r.chaptersScreens()
	if pages > 1 {
		write(canvas, style.settingsDetail, 445, 1552, fmt.Sprintf("%d/%d", r.chaptersScreen+1, pages), muted)
		if r.chaptersScreen > 0 {
			centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, pressed == chaptersPrevious)
		}
		if r.chaptersScreen+1 < pages {
			centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, pressed == chaptersNext)
		}
	}
	return canvas
}

func (r *reader) chaptersScreens() int {
	if r.book == nil {
		return 1
	}
	return max(1, (len(r.book.chapters)+chaptersPerScreen-1)/chaptersPerScreen)
}

func (r *reader) moveChapters(ctx context.Context, direction int) error {
	next := min(max(r.chaptersScreen+direction, 0), r.chaptersScreens()-1)
	if next == r.chaptersScreen {
		return nil
	}
	r.chaptersScreen = next
	return r.show(ctx, false)
}

func (r *reader) touchChapters(ctx context.Context, point image.Point) error {
	switch {
	case point.In(settingsRow(0)) && r.book != nil:
		r.bookSearch = bookSearch{}
		r.settings = settingsBookSearch
		return r.show(ctx, true)
	case point.In(footerArea):
		r.settings = settingsJump
		return r.show(ctx, true)
	case point.In(chaptersPrevious):
		return r.moveChapters(ctx, -1)
	case point.In(chaptersNext):
		return r.moveChapters(ctx, 1)
	}
	if r.book == nil {
		return nil
	}
	start := r.chaptersScreen * chaptersPerScreen
	end := min(start+chaptersPerScreen, len(r.book.chapters))
	for index := start; index < end; index++ {
		if !point.In(settingsRow(index - start + 1)) {
			continue
		}
		page := sort.Search(len(r.pages), func(i int) bool { return r.pages[i].chapter >= index })
		if page == len(r.pages) || r.pages[page].chapter != index {
			return nil
		}
		r.readingAnchorPending = r.readingAnchorPending || r.activeAnchor() != r.pages[page].start
		r.current, r.viewAnchor = page, r.pages[page].start
		r.settings = settingsClosed
		r.readingJump = jumpForm{}
		return r.showAndSave(ctx, true)
	}
	return nil
}
