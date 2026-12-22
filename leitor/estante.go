package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"io"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/text/unicode/norm"

	resize "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const shelfPageSize = 6

type shelfBook struct {
	path, title, author, coverPath, key string
	coverTag                            string
	collectionKey                       string
	txtChecksum                         uint32
	completed                           bool
	info                                fs.FileInfo
	readAt                              time.Time
	panelCover, slotCover               *image.Gray
	pages, savedPage                    int
	progress                            readingProgress
	positionKnown                       bool
	counted, coverLoaded, panelLoaded   bool
	slotCacheChecked, panelCacheChecked bool
	coverPrepared                       bool
	countedLayout                       readingOptions
}

type shelf struct {
	dir, sample, data      string
	books                  []shelfBook
	selected               int
	last                   lastBook
	metadata               map[string]json.RawMessage
	page, pageBeforeSearch int
	query                  string
	continueView           bool
	largeRows              bool
	matched                []int
	matchedQuery           string
	matchedCount           int
	recentDirty            bool
	collections            []localCollection
	collectionsError       error
	collectionFilter       string
	statusFilter           shelfStatus
}

type lastBook struct {
	Path  string
	Key   string
	Title string `json:",omitempty"`
}

func (s *shelf) refresh() error {
	return s.refreshChecking("")
}

// O USB pode substituir o livro aberto preservando tamanho e data. Confira
// o conteúdo do TXT ou o diretório do ZIP sem descompactar capítulos.
func (b shelfBook) unchangedContent() bool {
	if isPlainTextBook(b.path) {
		return unchangedPlainText(b.path, b.txtChecksum)
	}
	archive, err := zip.OpenReader(b.path)
	if err != nil {
		return false
	}
	defer archive.Close()
	return collectionBookKey(archive.File) == b.collectionKey
}

func (s *shelf) refreshChecking(openPath string) error {
	entries, err := os.ReadDir(s.dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	old := make(map[string]shelfBook, len(s.books))
	for _, book := range s.books {
		old[book.path] = book
	}
	recent := s.readRecentShelf()
	s.loadCollections()
	var books []shelfBook
	add := func(filename string, info fs.FileInfo) {
		previous, known := old[filename]
		if known && sameEPUBFile(previous.info, info) && (filename != openPath || previous.unchangedContent()) {
			previous.completed = s.completionOnDisk(previous.key)
			books = append(books, previous)
			return
		}
		book := shelfBook{path: filename, title: strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)), info: info, savedPage: -1, collectionKey: "arquivo:" + filepath.Base(filename)}
		if archive, err := zip.OpenReader(filename); err == nil {
			files, packagePath, opf, err := epubPackage(&archive.Reader)
			if err == nil {
				book.collectionKey = collectionBookKey(archive.File)
				if title := epubTitle(opf); title != "" {
					book.title = title
				}
				book.author = epubAuthor(opf)
				book.coverPath = epubCoverPath(files, packagePath, opf)
				if entry := files[book.coverPath]; entry != nil {
					book.coverTag = fmt.Sprintf("%08x/%d/%d", entry.CRC32, entry.CompressedSize64, entry.UncompressedSize64)
				}
			}
			archive.Close()
		}
		if entry := recent[filename]; entry.matches(info) {
			if known {
				// A cópia persistida também pertence ao arquivo antigo.
				s.recentDirty = true
			} else {
				book.readAt, book.progress, book.key = entry.ReadAt, entry.Progress, entry.Key
				book.completed = s.completionOnDisk(book.key)
			}
		}
		books = append(books, book)
	}
	if info, err := os.Stat(s.sample); err == nil && info.Mode().IsRegular() {
		add(s.sample, info)
	}
	for _, entry := range entries {
		filename := filepath.Join(s.dir, entry.Name())
		if strings.HasPrefix(entry.Name(), "._") || !entry.Type().IsRegular() || (!readerBookFile(filename) && !isPDFBook(filename)) || filename == s.sample {
			continue
		}
		if info, err := entry.Info(); err == nil {
			add(filename, info)
		}
	}
	slices.SortStableFunc(books, func(a, b shelfBook) int {
		if !a.readAt.Equal(b.readAt) {
			return b.readAt.Compare(a.readAt)
		}
		return strings.Compare(shelfSearchText(a.title), shelfSearchText(b.title))
	})
	selected := ""
	if s.selected >= 0 && s.selected < len(s.books) {
		selected = s.books[s.selected].path
	}
	s.books, s.selected = books, max(0, slices.IndexFunc(books, func(book shelfBook) bool {
		return book.path == selected
	}))
	s.metadata = nil
	s.matched = nil
	if data, err := os.ReadFile(filepath.Join(s.data, "livros.json")); err == nil {
		var metadata map[string]json.RawMessage
		if json.Unmarshal(data, &metadata) == nil {
			s.metadata = metadata
		}
	}
	if s.collectionFilter != "" && s.collectionNamed(s.collectionFilter) < 0 {
		s.setShelfFilter(shelfAll, "")
	}
	s.page = min(s.page, max(0, s.pageCount()-1))
	return nil
}

func (s *shelf) routeNames(book shelfBook) string {
	value, exists := s.metadata[book.key]
	if book.key == "" || !exists {
		return ""
	}
	var entry struct {
		Routes        []string `json:"roteiros"`
		PreviousRoute string   `json:"roteiro_nome"`
	}
	if json.Unmarshal(value, &entry) != nil {
		return ""
	}
	var names []string
	for _, route := range entry.Routes {
		if name := strings.Join(strings.Fields(route), " "); name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return strings.Join(strings.Fields(entry.PreviousRoute), " ")
	}
	return strings.Join(names, ", ")
}

func (r *reader) chooseBook(path string) error {
	volume, err := openReaderBookContext(context.Background(), path)
	if err != nil {
		return err
	}
	r.loadBook(path, volume)
	return nil
}

func (r *reader) loadBook(path string, volume *book) {
	r.useBookPages(path, volume, paginateWithOptions(volume, r.style, r.layoutFace(), r.readingOptions.normalized()))
}

func (r *reader) useBookPages(path string, volume *book, pages []page) {
	if r.readingPace.book != volume.key {
		r.readingPace = readingPace{}
	}
	r.bookPath, r.book, r.pages = path, volume, pages
	r.deferredRemoteMove = nil
	r.cancelBookSearch()
	r.bookSearch = bookSearch{}
	highlights, err := loadHighlights(r.data, volume)
	if err != nil {
		log.Print("não foi possível ler os grifos locais")
	}
	r.highlights = highlights
	r.notes, err = loadReadingNotes(r.data, volume)
	if err != nil {
		log.Print("não foi possível ler as notas locais")
	}
	r.noteForm = readingNoteForm{}
	r.readingWarning = ""
	r.readingNoteWarning = readingNote{}
	r.captureKey = ""
	r.readingAnchorPending = false
	r.position = filepath.Join(r.data, volume.key+".json")
	r.current, r.saved, r.notice = 0, -1, ""
	r.viewAnchor = anchor{}
	r.jumpOrigin = nil
	r.notebook = nil
	r.epubExtras = epubExtras{}
	r.readingReminder = readingReminder{}
	r.loadReadingPosition()
}

func (r *reader) loadReadingPosition() {
	r.saved, r.viewAnchor, r.positionRecovery = -1, anchor{}, false
	if previous, err := loadAnchor(r.position); err == nil {
		r.saved = findPage(r.pages, r.book.chapters, previous)
		if r.saved < 0 {
			r.positionRecovery = true
		} else {
			r.viewAnchor = previous
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		log.Print("não foi possível recuperar a posição local")
		r.positionRecovery = true
	}
	if r.positionRecovery {
		r.notice = r.labels.resumeFailed
	} else if r.notice == r.labels.resumeFailed {
		r.notice = ""
	}
}

func (r *reader) restoreLibrary() {
	s := r.shelf
	if err := s.refresh(); err != nil {
		log.Printf("estante: %v", err)
		r.notice = r.labels.shelfFailed
		return
	}
	data, err := os.ReadFile(filepath.Join(s.data, "ultimo-livro.json"))
	target := ""
	if r.automatic {
		target = s.sample
	}
	if err == nil {
		if json.Unmarshal(data, &s.last) != nil || s.last.Path == "" || s.last.Key == "" {
			r.notice = r.labels.resumeFailed
			return
		}
		target = s.last.Path
	} else if !errors.Is(err, os.ErrNotExist) {
		r.notice = r.labels.resumeFailed
		return
	}
	if target == "" {
		return
	}
	if r.deferManualResume && !r.automatic {
		r.pendingResume = &lastBook{Path: target, Key: s.last.Key, Title: s.last.Title}
		return
	}
	index, volume := s.resumeBook(target, s.last.Key)
	if volume == nil {
		if s.last.Path != "" || index >= 0 {
			r.notice = r.labels.resumeFailed
		}
		return
	}
	r.loadBook(s.books[index].path, volume)
	r.finishLibraryResume(index, target)
}

func (r *reader) finishLibraryResume(index int, target string) {
	s := r.shelf
	if r.saved < 0 {
		return
	}
	s.selected = index
	r.current, r.reading = r.saved, r.automatic
	r.updateShelfProgress()
	s.continueView = true
	if s.last.Key != "" && r.bookPath != target {
		if err := r.rememberBook(); err != nil {
			log.Printf("retomada: %v", err)
		}
	}
}

func (s *shelf) resumeBook(target, key string) (int, *book) {
	return s.resumeBookContext(context.Background(), target, key)
}

func (s *shelf) resumeBookContext(ctx context.Context, target, key string) (int, *book) {
	index := slices.IndexFunc(s.books, func(book shelfBook) bool { return book.path == target })
	if index >= 0 {
		volume, err := openReaderBookContext(ctx, target)
		if err != nil {
			log.Printf("retomada: %v", err)
		} else if key == "" || volume.key == key {
			return index, volume
		}
	}
	if key != "" {
		// Só procure pela chave do conteúdo quando o caminho original falhar.
		for candidate, entry := range s.books {
			if ctx.Err() != nil {
				return index, nil
			}
			if candidate == index || !readerBookFile(entry.path) || isPlainTextBook(target) != isPlainTextBook(entry.path) {
				continue
			}
			// No TXT o título acompanha o nome do arquivo e muda ao renomear.
			if !isPlainTextBook(target) && s.last.Key == key && s.last.Title != "" && entry.title != s.last.Title {
				continue
			}
			if volume, err := openReaderBookContext(ctx, entry.path); err == nil && volume.key == key {
				return candidate, volume
			}
		}
	}
	return index, nil
}

func (r *reader) rememberBook() error {
	if r.shelf == nil {
		return nil
	}
	s := r.shelf
	last := lastBook{Path: r.bookPath, Key: r.book.key, Title: r.book.title}
	if s.last == last {
		return nil
	}
	err := writeAtomic(s.data, filepath.Join(s.data, "ultimo-livro.json"), func(file *os.File) error {
		return json.NewEncoder(file).Encode(last)
	})
	if err != nil {
		return fmt.Errorf("salvar último livro: %w", err)
	}
	s.last = last
	r.saveRecentShelf()
	return nil
}

func (r *reader) openShelfBook(ctx context.Context, index int) error {
	return r.openShelfBookAt(ctx, index, nil)
}

func (r *reader) openShelfBookAt(ctx context.Context, index int, match *libraryContentHit) error {
	if index < 0 || index >= len(r.shelf.books) {
		return nil
	}
	r.cancelBookOpen()
	if entry := r.shelf.books[index]; isPDFBook(entry.path) {
		return r.openPDF(ctx, entry)
	}
	if r.deferManualResume && !r.hasBookPages(index) {
		return r.startBookOpen(ctx, index, nil, match)
	}
	r.notice = ""
	r.shelfOpeningIndex = index
	deadline, err := r.showButtonPress(ctx, r.shelfCanvas(shelfOpening))
	if err != nil {
		return err
	}
	if err := r.saveReading(); err != nil {
		log.Printf("salvar posição antes de abrir outro livro: %v", err)
		r.notice = r.labels.saveFailed
		return r.show(ctx, false)
	}
	var openErr error
	if !r.hasBookPages(index) {
		openErr = r.chooseBook(r.shelf.books[index].path)
	}
	if err := waitForButton(ctx, deadline); err != nil {
		return err
	}
	if openErr != nil {
		log.Printf("abrir EPUB: %v", openErr)
		r.notice = r.labels.bookFailed
		return r.show(ctx, false)
	}
	r.shelf.selected = index
	return r.activateShelfBookAt(ctx, match)
}

func (r *reader) hasBookPages(index int) bool {
	entry := r.shelf.books[index]
	return r.book != nil && r.bookPath == entry.path && r.book.key == entry.key &&
		entry.counted && entry.countedLayout == r.readingOptions.pageLayout()
}

func (r *reader) navigateShelf(ctx context.Context, delta int) error {
	s := r.shelf
	pending := r.bookOpen != nil
	r.cancelBookOpen()
	if delta == 0 || r.shelfSearch != nil {
		return nil
	}
	if s.continueView && s.activeBook() >= 0 {
		if delta < 0 {
			return nil
		}
		s.continueView = false
		r.notice = ""
		return r.showShelf(ctx, shelfReady, true)
	} else {
		next := s.page + delta
		if next < 0 || next >= s.pageCount() {
			if pending {
				return r.showShelf(ctx, shelfReady, false)
			}
			return nil
		}
		if err := r.confirmShelfNavigation(ctx, delta < 0); err != nil {
			return err
		}
		s.page = next
		hadNotice := r.notice != ""
		r.notice = ""
		_, native := r.panel.(regionDisplay)
		if native && !hadNotice && r.refreshes < partialRefreshLimit {
			return r.redrawArea(ctx, image.Rect(0, deviceHeaderRuleY, width, pageNext.Max.Y+2))
		}
	}
	r.notice = ""
	return r.showShelf(ctx, shelfReady, false)
}

func (r *reader) confirmShelfNavigation(ctx context.Context, backward bool) error {
	area, label, feedback := pageNext, r.labels.nextPage, shelfNextPressed
	if backward {
		area, label, feedback = pageBack, r.labels.previousPage, shelfPreviousPressed
	}
	panel, native := r.panel.(regionDisplay)
	if !native {
		return r.confirmButton(ctx, r.shelfCanvas(feedback))
	}
	region := image.Rect(area.Min.X&^7, area.Min.Y&^7, (area.Max.X+7)&^7, (area.Max.Y+7)&^7)
	frame := image.NewGray(region)
	rect(frame, region, white)
	paintNavigationButton(frame, r.style, area, label, backward, true, true)
	if err := panel.showRegion(ctx, r.displayFrame(frame), region); err != nil {
		return err
	}
	r.refreshes++
	return waitForButton(ctx, time.Now().Add(buttonFeedbackDuration))
}

func (r *reader) refreshShelf() bool {
	return r.refreshShelfChecking("")
}

func (r *reader) refreshShelfChecking(openPath string) bool {
	if r.shelf == nil {
		return false
	}
	if err := r.shelf.refreshChecking(openPath); err != nil {
		log.Printf("estante: %v", err)
		r.notice = r.labels.shelfFailed
		return false
	}
	return true
}

func (r *reader) refreshAfterUSB() {
	s := r.shelf
	var selected shelfBook
	if !r.reading && s != nil && s.selected >= 0 && s.selected < len(s.books) {
		selected = s.books[s.selected]
	}
	if !r.refreshShelfChecking(r.bookPath) {
		return
	}
	if s.recentDirty {
		defer r.saveRecentShelf()
	}
	r.forgetDeletedLocalSession()
	if r.notice == r.labels.shelfFailed {
		r.notice = ""
	}
	if !r.reading {
		if selected.key != "" && len(s.books) > 0 && s.books[s.selected].key != selected.key {
			if index, volume := s.resumeBook(selected.path, selected.key); volume != nil {
				s.selected = index
				if selected.key == s.last.Key && r.book != nil && r.book.key == volume.key {
					r.bookPath = s.books[index].path
					r.book = volume
					r.updateShelfProgress()
					if err := r.rememberBook(); err != nil {
						log.Printf("retomada após USB: %v", err)
					}
				} else {
					s.books[index].key, s.books[index].pages, s.books[index].savedPage, s.books[index].progress = selected.key, selected.pages, selected.savedPage, selected.progress
				}
			}
		}
		return
	}
	index := slices.IndexFunc(s.books, func(entry shelfBook) bool { return entry.path == r.bookPath })
	if index >= 0 && s.books[index].key == r.book.key && sameEPUBFile(r.book.source, s.books[index].info) {
		s.selected = index
		r.updateShelfProgress()
		r.flushReading()
		if r.saved >= 0 && s.last.Path != r.bookPath {
			if err := r.rememberBook(); err != nil {
				log.Printf("retomada após USB: %v", err)
			}
		}
		return
	}
	index, volume := s.resumeBook(r.bookPath, r.book.key)
	if volume == nil {
		// Uma gravação pendente ainda pertence ao livro removido. Não
		// publique essa posição no livro novo que herdou o mesmo caminho.
		selectedIndex := s.selected
		s.selected = -1
		if err := r.saveReading(); err != nil {
			log.Printf("salvar posição após USB: %v", err)
		}
		s.selected = selectedIndex
		r.leaveUnavailableBook()
		return
	}
	// A chave confirma o conteúdo. Mantenha a página já aberta em memória.
	s.selected, r.bookPath = index, s.books[index].path
	r.book = volume
	r.captureKey = ""
	r.updateShelfProgress()
	if err := r.saveReading(); err != nil {
		log.Printf("salvar posição após USB: %v", err)
		return
	}
	if r.saved >= 0 {
		if err := r.rememberBook(); err != nil {
			log.Printf("retomada após USB: %v", err)
		}
	}
}

func (r *reader) leaveUnavailableBook() {
	r.reading, r.notice = false, r.labels.resumeFailed
	r.deferredRemoteMove = nil
	if r.settings == settingsReadingNote && r.noteForm.note.Text != r.noteForm.originalText {
		r.settingsNotice = r.pairingText("O livro não está mais disponível. Você ainda pode salvar a nota.", "The book is no longer available. You can still save the note.", "El libro ya no está disponible. Todavía puedes guardar la nota.")
		return
	}
	r.settings, r.settingsNotice = settingsClosed, ""
	r.highlightDraft, r.noteForm = highlightSelection{}, readingNoteForm{}
}

func (r *reader) updateShelfProgress() {
	if r.shelf == nil || r.shelf.selected < 0 || r.shelf.selected >= len(r.shelf.books) {
		return
	}
	book := &r.shelf.books[r.shelf.selected]
	if book.path == r.bookPath && r.book != nil {
		book.counted, book.pages, book.savedPage = true, len(r.pages), r.saved
		book.positionKnown = r.saved >= 0
		book.countedLayout = r.readingOptions.pageLayout()
		book.key = r.book.key
		book.txtChecksum = r.book.txtChecksum
		book.completed = r.shelf.completionOnDisk(book.key)
		r.shelf.matched = nil
		if r.saved >= 0 {
			book.readAt = time.Now()
			r.shelf.recentDirty = true
			book.progress = r.pages[r.saved].progress
			if r.saved == r.current && r.viewAnchor != r.pages[r.saved].start {
				if exact, ok := r.book.progressForAnchor(r.viewAnchor); ok {
					book.progress = exact
				}
			}
		}
	}
}

func (s *shelf) activeBook() int {
	if s.selected < 0 || s.selected >= len(s.books) {
		return -1
	}
	book := s.books[s.selected]
	if book.savedPage >= 0 && book.pages > 0 && (s.last.Key == "" || s.last.Key == book.key) {
		return s.selected
	}
	return -1
}

func shelfSearchText(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, norm.NFD.String(value))
}

func (s *shelf) matchingBooks() []int {
	if s.matched != nil && s.matchedQuery == s.query && s.matchedCount == len(s.books) {
		return s.matched
	}
	terms := strings.Fields(shelfSearchText(s.query))
	indices := make([]int, 0, len(s.books))
	var members []string
	if s.collectionFilter != "" {
		if index := s.collectionNamed(s.collectionFilter); index >= 0 {
			members = s.collections[index].Books
		}
	}
	for index, book := range s.books {
		if s.statusFilter != shelfAll && book.readingState() != s.statusFilter ||
			s.collectionFilter != "" && !slices.Contains(members, book.collectionKey) {
			continue
		}
		if len(terms) > 0 {
			searchable := shelfSearchText(book.title + " " + book.author)
			if !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(searchable, term) }) {
				indices = append(indices, index)
			}
		} else {
			indices = append(indices, index)
		}
	}
	s.matched, s.matchedQuery, s.matchedCount = indices, s.query, len(s.books)
	return indices
}

func (s *shelf) booksPerPage() int {
	if s.largeRows {
		return 3
	}
	return shelfPageSize
}

func (s *shelf) setLargeRows(large bool) {
	if s.largeRows == large {
		return
	}
	previousSize := s.booksPerPage()
	s.largeRows = large
	s.page = s.page * previousSize / s.booksPerPage()
	s.pageBeforeSearch = s.pageBeforeSearch * previousSize / s.booksPerPage()
}

func (s *shelf) pageCount() int {
	size := s.booksPerPage()
	return (len(s.matchingBooks()) + size - 1) / size
}

func (s *shelf) visibleBooks() []int {
	indices := s.matchingBooks()
	size := s.booksPerPage()
	first := min(s.page*size, len(indices))
	return indices[first:min(first+size, len(indices))]
}

func (s *shelf) loadSelectedProgress(book *shelfBook, style *typography, face font.Face, options readingOptions) {
	layout := options.pageLayout()
	if book.counted && book.countedLayout == layout {
		return
	}
	book.counted = true
	book.positionKnown = false
	book.countedLayout = layout
	book.pages, book.savedPage, book.progress = 0, -1, 0
	volume, err := openReaderBookContext(context.Background(), book.path)
	if err != nil {
		return
	}
	pages := buildPageMap(volume, style, face, layout, false)
	book.pages, book.key = len(pages), volume.key
	if anchor, err := loadAnchor(filepath.Join(s.data, volume.key+".json")); err == nil {
		book.savedPage = findPage(pages, volume.chapters, anchor)
		if book.savedPage >= 0 {
			book.positionKnown = true
			book.progress = pages[book.savedPage].progress
			if exact, ok := volume.progressForAnchor(anchor); ok {
				book.progress = exact
			}
		}
	} else if errors.Is(err, os.ErrNotExist) {
		book.positionKnown = true
	}
}

func epubCoverPath(files map[string]*zip.File, packagePath string, opf packageXML) string {
	var legacy string
	for _, meta := range opf.Metadata {
		if strings.EqualFold(meta.Name, "cover") {
			legacy = strings.TrimSpace(meta.Content)
			break
		}
	}
	var candidates []string
	for _, item := range opf.Manifest {
		if slices.Contains(strings.Fields(item.Properties), "cover-image") {
			candidates = append(candidates, item.Href)
		}
	}
	if legacy != "" {
		for _, item := range opf.Manifest {
			if item.ID == legacy {
				candidates = append(candidates, item.Href)
			}
		}
		candidates = append(candidates, legacy)
	}
	for _, ref := range opf.Guide {
		if strings.EqualFold(ref.Type, "cover") {
			candidates = append(candidates, ref.Href)
		}
	}
	for _, item := range opf.Manifest {
		filename := path.Base(item.Href)
		name := strings.ToLower(strings.TrimSuffix(filename, path.Ext(filename)))
		if strings.EqualFold(item.ID, "cover") || name == "cover" || name == "capa" {
			candidates = append(candidates, item.Href)
		}
	}
	for _, href := range candidates {
		filename := epubCoverReference(packagePath, href)
		file := files[filename]
		if file == nil {
			continue
		}
		switch strings.ToLower(path.Ext(filename)) {
		case ".xhtml", ".html", ".htm", ".svg":
			if image := epubCoverFromMarkup(files, file); image != "" {
				return image
			}
		default:
			return filename
		}
	}
	return ""
}

func epubCoverReference(base, href string) string {
	ref, err := url.Parse(strings.TrimSpace(href))
	if err != nil || ref.Path == "" || ref.Host != "" || ref.Scheme != "" || path.IsAbs(ref.Path) {
		return ""
	}
	filename := path.Join(path.Dir(base), ref.Path)
	if filename == ".." || strings.HasPrefix(filename, "../") {
		return ""
	}
	return filename
}

func epubCoverFromMarkup(files map[string]*zip.File, file *zip.File) string {
	data, err := readEntry(file)
	if err != nil {
		return ""
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = false
	for {
		token, err := decoder.Token()
		if err != nil {
			return ""
		}
		element, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		tag := strings.ToLower(element.Name.Local)
		for _, attr := range element.Attr {
			name := strings.ToLower(attr.Name.Local)
			if (tag == "img" && name == "src") || (tag == "image" && hrefAttribute(name)) {
				filename := epubCoverReference(file.Name, attr.Value)
				if files[filename] != nil && !strings.EqualFold(path.Ext(filename), ".svg") {
					return filename
				}
			}
		}
	}
}

func hrefAttribute(name string) bool { return name == "href" || name == "xlink:href" }

func loadCover(filename, coverPath string, size image.Point) *image.Gray {
	return loadCoverContext(context.Background(), filename, coverPath, size)
}

type coverReader struct {
	ctx    context.Context
	source io.Reader
}

func (source coverReader) Read(buffer []byte) (int, error) {
	if err := source.ctx.Err(); err != nil {
		return 0, err
	}
	return source.source.Read(buffer)
}

func loadCoverContext(ctx context.Context, filename, coverPath string, size image.Point) *image.Gray {
	if coverPath == "" || ctx.Err() != nil {
		return nil
	}
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return nil
	}
	defer archive.Close()
	for _, entry := range archive.File {
		if entry.Name != coverPath {
			continue
		}
		const coverByteLimit = 24 << 20
		if entry.UncompressedSize64 > coverByteLimit {
			return nil
		}
		source, err := entry.Open()
		if err != nil {
			return nil
		}
		config, _, err := image.DecodeConfig(coverReader{ctx, io.LimitReader(source, coverByteLimit)})
		source.Close()
		if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 16_000_000/config.Height {
			return nil
		}
		source, err = entry.Open()
		if err != nil {
			return nil
		}
		cover, _, err := image.Decode(coverReader{ctx, io.LimitReader(source, coverByteLimit)})
		source.Close()
		if err != nil || ctx.Err() != nil {
			return nil
		}
		width, height := size.X, size.Y
		if config.Width*height > config.Height*width {
			height = max(1, width*config.Height/config.Width)
		} else {
			width = max(1, height*config.Width/config.Height)
		}
		thumbnail := image.NewGray(image.Rect(0, 0, width, height))
		rect(thumbnail, thumbnail.Bounds(), white)
		resize.ApproxBiLinear.Scale(thumbnail, thumbnail.Bounds(), cover, cover.Bounds(), resize.Over, nil)
		return thumbnail
	}
	return nil
}
