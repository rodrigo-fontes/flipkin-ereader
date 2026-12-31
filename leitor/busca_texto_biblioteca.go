package main

import (
	"context"
	"fmt"
	"image"
	"strings"
	"time"
)

var libraryContentSubmit = image.Rect(margin, 1330, right, 1450)

type libraryContentHit struct {
	path, key, title, excerpt string
	at                        anchor
}

type libraryContentResult struct {
	hits   []libraryContentHit
	failed int
}

type libraryContentSearch struct {
	term   string
	page   int
	work   <-chan libraryContentResult
	cancel context.CancelFunc
	libraryContentResult
}

func findLibraryContent(ctx context.Context, paths []string, term string) libraryContentResult {
	var result libraryContentResult
	for _, filename := range paths {
		if ctx.Err() != nil {
			break
		}
		volume, err := openReaderBookContext(ctx, filename)
		if err != nil {
			result.failed++
			continue
		}
		sectionSearch := searchBookPage(ctx, volume, term, bookSearchCursor{})
		if len(sectionSearch.hits) == 0 {
			continue
		}
		hit := sectionSearch.hits[0]
		text := volume.chapters[hit.chapter].paragraphs[hit.position.Paragraph]
		excerpt := excerptLibraryMatch(text, hit.position.Byte)
		result.hits = append(result.hits, libraryContentHit{filename, volume.key, volume.title, excerpt, hit.position})
	}
	return result
}

func excerptLibraryMatch(text string, offset int) string {
	const contextBytes = 85
	start, end := max(0, offset-contextBytes/2), min(len(text), offset+2*contextBytes)
	for start > 0 && text[start]&0xc0 == 0x80 {
		start--
	}
	for end < len(text) && text[end]&0xc0 == 0x80 {
		end++
	}
	excerpt := strings.TrimSpace(text[start:end])
	if start > 0 {
		excerpt = "…" + excerpt
	}
	if end < len(text) {
		excerpt += "…"
	}
	return excerpt
}

func (r *reader) startLibraryContentSearch(ctx context.Context, term string) error {
	r.cancelLibraryContentSearch()
	r.cancelBookOpen()
	r.settings = settingsLibraryContentSearch
	r.libraryContent = libraryContentSearch{term: term}
	paths := make([]string, 0, len(r.shelf.books))
	for _, book := range r.shelf.books {
		if readerBookFile(book.path) {
			paths = append(paths, book.path)
		}
	}
	background, cancel := context.WithCancel(ctx)
	out := make(chan libraryContentResult, 1)
	r.libraryContent.work, r.libraryContent.cancel = out, cancel
	if err := r.show(ctx, false); err != nil {
		r.cancelLibraryContentSearch()
		return err
	}
	if _, native := r.panel.(regionDisplay); !native {
		return r.finishLibraryContentSearch(ctx, findLibraryContent(background, paths, term), true)
	}
	go func() {
		out <- findLibraryContent(background, paths, term)
	}()
	return nil
}

func (r *reader) cancelLibraryContentSearch() {
	s := &r.libraryContent
	if s.cancel != nil {
		s.cancel()
	}
	s.work, s.cancel = nil, nil
}

func (r *reader) finishLibraryContentSearch(ctx context.Context, result libraryContentResult, redraw bool) error {
	r.cancelLibraryContentSearch()
	if r.settings != settingsLibraryContentSearch {
		return nil
	}
	r.libraryContent.libraryContentResult = result
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}

func (r *reader) libraryContentCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style, search := blank(), r.listTypography(), r.libraryContent
	text := r.pairingText
	paintSettingsHeader(canvas, style, text("Buscar no texto", "Search inside books", "Buscar en el texto"))
	status := fmt.Sprintf(text("%d livros com resultado", "%d books with matches", "%d libros con resultados"), len(search.hits))
	if search.work != nil {
		status = text("Procurando nos livros…", "Searching the books…", "Buscando en los libros…")
	}
	write(canvas, style.settingsDetail, margin, 218, ellipsis(style.settingsDetail, status+" · "+search.term, right-margin), ink)
	if search.failed > 0 {
		warning := fmt.Sprintf(text("%d livros não puderam ser lidos.", "%d books couldn't be read.", "No se pudieron leer %d libros."), search.failed)
		write(canvas, style.settingsDetail, margin, 1430, warning, muted)
	}
	first := search.page * r.chaptersPerPage()
	for i, hit := range search.hits[first:min(first+r.chaptersPerPage(), len(search.hits))] {
		paintSettingsEntry(canvas, style, r.chapterListRow(i), hit.title, hit.excerpt, iconSearch, pressed)
	}
	footer(canvas, style, text("Voltar à busca", "Back to search", "Volver a la búsqueda"), pressed == footerArea)
	if search.page > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, pressed == chaptersPrevious)
	}
	if first+r.chaptersPerPage() < len(search.hits) {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, pressed == chaptersNext)
	}
	return canvas
}

func (r *reader) touchLibraryContentSearch(ctx context.Context, point image.Point) error {
	s := &r.libraryContent
	first := s.page * r.chaptersPerPage()
	switch {
	case point.In(footerArea):
		r.cancelLibraryContentSearch()
		query := s.term
		r.libraryContent = libraryContentSearch{}
		r.shelfSearch = &query
		r.settings = settingsClosed
	case point.In(chaptersPrevious) && s.page > 0:
		s.page--
	case point.In(chaptersNext) && first+r.chaptersPerPage() < len(s.hits):
		s.page++
	default:
		for i, hit := range s.hits[first:min(first+r.chaptersPerPage(), len(s.hits))] {
			if !point.In(r.chapterListRow(i)) {
				continue
			}
			for index, entry := range r.shelf.books {
				if entry.path == hit.path {
					r.settings = settingsClosed
					return r.openShelfBookAt(ctx, index, &hit)
				}
			}
			return nil
		}
		return nil
	}
	return r.show(ctx, false)
}

func (r *reader) positionAtShelfMatch(match *libraryContentHit) bool {
	if match == nil || r.book.key != match.key || r.positionRecovery {
		return false
	}
	index := findPage(r.pages, r.book.chapters, match.at)
	if index < 0 {
		return false
	}
	origin := r.activeAnchor()
	if origin != match.at {
		r.jumpOrigin = &origin
		r.readingAnchorPending = true
	}
	r.current, r.viewAnchor = index, match.at
	return true
}

func (r *reader) activateShelfBookAt(ctx context.Context, match *libraryContentHit) error {
	if r.saved >= 0 {
		r.current = r.saved
	}
	if !r.positionAtShelfMatch(match) {
		return r.activate(ctx, false)
	}
	r.quickHandleUntil = time.Time{}
	r.reading = true
	r.promptReadingReminder()
	return r.showAndSave(ctx, true)
}
