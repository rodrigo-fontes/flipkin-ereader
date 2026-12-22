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
	query  string
	keys   keyboard
	hits   []bookSearchHit
	starts []bookSearchCursor
	next   *bookSearchCursor
	page   int
	show   bool
}

type bookSearchCursor struct {
	chapter, paragraph, offset int
}

type bookSearchPage struct {
	page int
	hits []bookSearchHit
	next *bookSearchCursor
}

func searchLetters(text string) string {
	return strings.Map(func(ch rune) rune {
		if unicode.Is(unicode.Mn, ch) {
			return -1
		}
		return unicode.ToLower(ch)
	}, norm.NFD.String(text))
}

func searchBookPage(ctx context.Context, volume *book, query string, from bookSearchCursor) bookSearchPage {
	needle := []rune(searchLetters(strings.Join(strings.Fields(query), " ")))
	var result bookSearchPage
	if volume == nil || len(needle) == 0 {
		return result
	}
	// Match while reading the original text. Retain only the byte offsets
	// that can belong to the current match, even for very long paragraphs.
	prefix := make([]int, len(needle))
	for i, matched := 1, 0; i < len(needle); i++ {
		for matched > 0 && needle[i] != needle[matched] {
			matched = prefix[matched-1]
		}
		if needle[i] == needle[matched] {
			matched++
		}
		prefix[i] = matched
	}
	offsets := make([]int, len(needle))
	for chapterIndex := from.chapter; chapterIndex < len(volume.chapters); chapterIndex++ {
		section := volume.chapters[chapterIndex]
		first := 0
		if chapterIndex == from.chapter {
			first = from.paragraph
		}
		for paragraph := first; paragraph < len(section.paragraphs); paragraph++ {
			text, skip := section.paragraphs[paragraph], 0
			if chapterIndex == from.chapter && paragraph == from.paragraph {
				skip = from.offset
			}
			matched, seen, scanned := 0, 0, 0
			for offset, ch := range text[skip:] {
				if scanned%1024 == 0 && ctx.Err() != nil {
					return bookSearchPage{}
				}
				scanned++
				letters := string(ch)
				if ch >= utf8.RuneSelf {
					letters = norm.NFD.String(letters)
				}
				for _, part := range letters {
					if unicode.Is(unicode.Mn, part) {
						continue
					}
					letter := unicode.ToLower(part)
					offsets[seen%len(offsets)] = offset + skip
					seen++
					for matched > 0 && needle[matched] != letter {
						matched = prefix[matched-1]
					}
					if needle[matched] == letter {
						matched++
					}
					if matched == len(needle) {
						at := offsets[(seen-len(offsets))%len(offsets)]
						if len(result.hits) == bookSearchPerScreen {
							result.next = &bookSearchCursor{chapterIndex, paragraph, at}
							return result
						}
						result.hits = append(result.hits, bookSearchHit{anchor{section.href, paragraph, at}, chapterIndex})
						matched = 0
					}
				}
			}
		}
	}
	return result
}

func (r *reader) bookSearchLabel() string {
	return r.pairingText("Buscar no livro", "Search in book", "Buscar en el libro")
}

func (r *reader) bookSearchCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style, search := blank(), r.style, &r.bookSearch
	title := r.bookSearchLabel()
	paintSettingsHeader(canvas, style, title)
	if r.bookSearchWork != nil {
		write(canvas, style.ui, margin, 314, r.pairingText("Buscando no livro…", "Searching the book…", "Buscando en el libro…"), ink)
		footer(canvas, style, r.labels.cancel, pressed == footerArea)
		return canvas
	}
	if !search.show {
		r.paintSearchInput(canvas, search.query)
		search.keys.paint(canvas, style, r.wifiJoinWords().space, image.Rectangle{})
		paintIconAction(canvas, style, keyboardSubmit, title, iconSearch, false)
		footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
		return canvas
	}

	footer(canvas, style, r.pairingText("Editar busca", "Edit search", "Editar búsqueda"), pressed == footerArea)
	count := r.pairingText("0 ocorrências", "0 matches", "0 coincidencias")
	if len(search.hits) > 0 {
		start := search.page * bookSearchPerScreen
		count = fmt.Sprintf(r.pairingText("Ocorrências %d–%d", "Matches %d–%d", "Coincidencias %d–%d"), start+1, start+len(search.hits))
	}
	countX := right - measure(style.settingsDetail, count)
	write(canvas, style.settingsDetail, margin, 232, ellipsis(style.settingsDetail, "“"+search.query+"”", countX-margin-24), ink)
	write(canvas, style.settingsDetail, countX, 232, count, muted)
	if r.book == nil || len(search.hits) == 0 {
		write(canvas, style.ui, margin, 280, r.pairingText("Nenhuma ocorrência.", "No matches.", "Sin coincidencias."), ink)
		return canvas
	}
	for i, hit := range search.hits {
		section := r.book.chapters[hit.chapter]
		chapterTitle := strings.TrimSpace(section.title)
		if chapterTitle == "" {
			chapterTitle = fmt.Sprintf(r.labels.section, hit.chapter+1)
		}
		snippet := searchSnippet(section.paragraphs[hit.position.Paragraph], hit.position.Byte)
		paintSettingsEntry(canvas, style, settingsRow(i), chapterTitle, snippet, iconReading, pressed)
	}
	if search.page > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, pressed == chaptersPrevious)
	}
	if search.next != nil {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, pressed == chaptersNext)
	}
	return canvas
}

func searchSnippet(text string, at int) string {
	start, end := at, at
	for range 18 {
		if start == 0 {
			break
		}
		_, size := utf8.DecodeLastRuneInString(text[:start])
		start -= size
	}
	for range 48 {
		if end == len(text) {
			break
		}
		_, size := utf8.DecodeRuneInString(text[end:])
		end += size
	}
	snippet := text[start:end]
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(text) {
		snippet += "…"
	}
	return snippet
}

func (r *reader) startBookSearchPage(ctx context.Context, page int, from bookSearchCursor) error {
	volume, query := r.book, r.bookSearch.query
	if _, native := r.panel.(regionDisplay); !native {
		result := searchBookPage(ctx, volume, query, from)
		result.page = page
		return r.finishBookSearch(ctx, result, true)
	}
	background, cancel := context.WithCancel(ctx)
	results := make(chan bookSearchPage, 1)
	r.bookSearchWork, r.bookSearchCancel = results, cancel
	go func() {
		result := searchBookPage(background, volume, query, from)
		result.page = page
		results <- result
	}()
	return r.show(ctx, false)
}

func (r *reader) cancelBookSearch() {
	if r.bookSearchCancel != nil {
		r.bookSearchCancel()
	}
	r.bookSearchWork, r.bookSearchCancel = nil, nil
}

func (r *reader) finishBookSearch(ctx context.Context, result bookSearchPage, redraw bool) error {
	r.cancelBookSearch()
	search := &r.bookSearch
	search.hits, search.page, search.next, search.show = result.hits, result.page, result.next, true
	if result.next != nil && len(search.starts) == result.page+1 {
		search.starts = append(search.starts, *result.next)
	}
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}

func (r *reader) moveBookSearch(ctx context.Context, direction int) error {
	search := &r.bookSearch
	page := search.page + direction
	if r.bookSearchWork != nil || !search.show || page < 0 || page >= len(search.starts) {
		return nil
	}
	return r.startBookSearchPage(ctx, page, search.starts[page])
}

func (r *reader) touchBookSearch(ctx context.Context, point image.Point) error {
	search := &r.bookSearch
	if point.In(footerArea) {
		if r.bookSearchWork != nil || search.show {
			r.cancelBookSearch()
			search.show, search.hits = false, nil
		} else {
			r.bookSearch = bookSearch{}
			r.settings = settingsChapters
		}
		return r.show(ctx, true)
	}
	if r.bookSearchWork != nil {
		return nil
	}
	if !search.show {
		if point.In(keyboardSubmit) {
			if strings.TrimSpace(search.query) == "" {
				return nil
			}
			search.starts = []bookSearchCursor{{}}
			return r.startBookSearchPage(ctx, 0, search.starts[0])
		} else if !search.edit(point) {
			return nil
		}
		return r.show(ctx, false)
	}
	switch {
	case point.In(chaptersPrevious):
		return r.moveBookSearch(ctx, -1)
	case point.In(chaptersNext):
		return r.moveBookSearch(ctx, 1)
	}
	for i, hit := range search.hits {
		if !point.In(settingsRow(i)) {
			continue
		}
		page := findPageInChapter(r.pages, hit.chapter, hit.position)
		if page < 0 {
			return nil
		}
		r.readingAnchorPending = r.readingAnchorPending || r.activeAnchor() != hit.position
		r.current, r.viewAnchor = page, hit.position
		r.settings, r.readingJump = settingsClosed, jumpForm{}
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
