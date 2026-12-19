package main

import (
	"context"
	"fmt"
	"image"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const bookSearchPerScreen = 6

type bookSearchHit struct {
	position anchor
	chapter  int
}

type bookSearch struct {
	query string
	keys  keyboard
	hits  []bookSearchHit
	page  int
	show  bool
}

// Mantém o deslocamento de cada byte no EPUB para abrir a ocorrência
// mesmo quando remover um acento altera o tamanho do texto de busca.
func foldBookText(text string, offsets *[]int) string {
	var folded strings.Builder
	for offset, original := range text {
		if original < utf8.RuneSelf {
			folded.WriteByte(byte(unicode.ToLower(original)))
			if offsets != nil {
				*offsets = append(*offsets, offset)
			}
			continue
		}
		for _, part := range norm.NFD.String(string(original)) {
			if unicode.Is(unicode.Mn, part) {
				continue
			}
			size, _ := folded.WriteRune(unicode.ToLower(part))
			if offsets != nil {
				for range size {
					*offsets = append(*offsets, offset)
				}
			}
		}
	}
	return folded.String()
}

func searchBook(volume *book, query string) []bookSearchHit {
	query = foldBookText(strings.Join(strings.Fields(query), " "), nil)
	if volume == nil || query == "" {
		return nil
	}
	var hits []bookSearchHit
	var offsets []int
	for chapterIndex, section := range volume.chapters {
		for paragraph, text := range section.paragraphs {
			offsets = offsets[:0]
			folded := foldBookText(text, &offsets)
			for start := 0; start < len(folded); {
				index := strings.Index(folded[start:], query)
				if index < 0 {
					break
				}
				index += start
				hits = append(hits, bookSearchHit{anchor{section.href, paragraph, offsets[index]}, chapterIndex})
				start = index + len(query)
			}
		}
	}
	return hits
}

func (r *reader) bookSearchLabel() string {
	return r.pairingText("Buscar no livro", "Search in book", "Buscar en el libro")
}

func (r *reader) bookSearchCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style, search := blank(), r.style, &r.bookSearch
	title := r.bookSearchLabel()
	paintSettingsHeader(canvas, style, title)
	if !search.show {
		r.paintSearchInput(canvas, search.query)
		search.keys.paint(canvas, style, r.wifiJoinWords().space, image.Rectangle{})
		paintIconAction(canvas, style, keyboardSubmit, title, iconSearch, false)
		footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
		return canvas
	}

	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
	if r.book == nil || len(search.hits) == 0 {
		write(canvas, style.ui, margin, 280, r.pairingText("Nenhuma ocorrência.", "No matches.", "Sin coincidencias."), ink)
		return canvas
	}
	start := search.page * bookSearchPerScreen
	for i, hit := range search.hits[start:min(start+bookSearchPerScreen, len(search.hits))] {
		section := r.book.chapters[hit.chapter]
		chapterTitle := strings.TrimSpace(section.title)
		if chapterTitle == "" {
			chapterTitle = fmt.Sprintf(r.labels.chapter, hit.chapter+1)
		}
		snippet := section.paragraphs[hit.position.Paragraph][hit.position.Byte:]
		paintSettingsEntry(canvas, style, settingsRow(i), chapterTitle, snippet, iconReading, pressed)
	}
	if search.page > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, pressed == chaptersPrevious)
	}
	if (search.page+1)*bookSearchPerScreen < len(search.hits) {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, pressed == chaptersNext)
	}
	return canvas
}

func (r *reader) touchBookSearch(ctx context.Context, point image.Point) error {
	search := &r.bookSearch
	if point.In(footerArea) {
		if search.show {
			search.show, search.hits = false, nil
		} else {
			r.bookSearch = bookSearch{}
			r.settings = settingsChapters
		}
		return r.show(ctx, true)
	}
	if !search.show {
		if point.In(keyboardSubmit) {
			if strings.TrimSpace(search.query) == "" {
				return nil
			}
			search.hits, search.page, search.show = searchBook(r.book, search.query), 0, true
		} else if !search.edit(point) {
			return nil
		}
		return r.show(ctx, false)
	}
	switch {
	case point.In(chaptersPrevious) && search.page > 0:
		search.page--
		return r.show(ctx, false)
	case point.In(chaptersNext) && (search.page+1)*bookSearchPerScreen < len(search.hits):
		search.page++
		return r.show(ctx, false)
	}
	start := search.page * bookSearchPerScreen
	for i, hit := range search.hits[start:min(start+bookSearchPerScreen, len(search.hits))] {
		if !point.In(settingsRow(i)) {
			continue
		}
		page := findPageInChapter(r.pages, hit.chapter, hit.position)
		if page < 0 {
			return nil
		}
		r.readingAnchorPending = r.readingAnchorPending || r.activeAnchor() != hit.position
		r.current, r.viewAnchor = page, hit.position
		r.settings, r.readingJump, r.bookSearch = settingsClosed, jumpForm{}, bookSearch{}
		return r.showAndSave(ctx, true)
	}
	return nil
}

func (s *bookSearch) edit(point image.Point) bool {
	key, char := s.keys.keyAt(point)
	switch key {
	case keyErase:
		_, size := utf8.DecodeLastRuneInString(s.query)
		s.query = s.query[:len(s.query)-size]
	case keyShift:
		s.keys.upper = !s.keys.upper
	case keySymbols:
		s.keys.symbols = !s.keys.symbols
	default:
		if key == keySpace {
			char = ' '
		}
		if char == 0 || len(s.query) >= 100 {
			return false
		}
		s.query += string(char)
	}
	return true
}
