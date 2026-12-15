package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	resize "golang.org/x/image/draw"
)

const shelfPageSize = 3

type shelfBook struct {
	path, title, author, coverPath, key string
	info                                fs.FileInfo
	cover, panelCover, slotCover        *image.Gray
	pages, savedPage                    int
	progress                            readingProgress
	counted, coverLoaded                bool
}

type shelf struct {
	dir, sample, data string
	books             []shelfBook
	selected          int
	last              lastBook
	metadata          map[string]json.RawMessage
}

type lastBook struct {
	Path string
	Key  string
}

func (s *shelf) refresh() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	old := make(map[string]shelfBook, len(s.books))
	for _, book := range s.books {
		old[book.path] = book
	}
	var books []shelfBook
	add := func(filename string, info fs.FileInfo) {
		if previous, ok := old[filename]; ok && previous.info.Size() == info.Size() &&
			previous.info.ModTime().Equal(info.ModTime()) {
			books = append(books, previous)
			return
		}
		book := shelfBook{path: filename, title: strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)), info: info, savedPage: -1}
		if archive, err := zip.OpenReader(filename); err == nil {
			_, packagePath, opf, err := epubPackage(&archive.Reader)
			archive.Close()
			if err == nil {
				if title := epubTitle(opf); title != "" {
					book.title = title
				}
				book.author = epubAuthor(opf)
				book.coverPath = epubCoverPath(packagePath, opf)
			}
		}
		books = append(books, book)
	}
	if info, err := os.Stat(s.sample); err == nil && info.Mode().IsRegular() {
		add(s.sample, info)
	}
	for _, entry := range entries {
		filename := filepath.Join(s.dir, entry.Name())
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(filename), ".epub") || filename == s.sample {
			continue
		}
		if info, err := entry.Info(); err == nil {
			add(filename, info)
		}
	}
	slices.SortStableFunc(books, func(a, b shelfBook) int {
		return strings.Compare(strings.ToLower(a.title), strings.ToLower(b.title))
	})
	selected := ""
	if s.selected < len(s.books) {
		selected = s.books[s.selected].path
	}
	s.books, s.selected = books, max(0, slices.IndexFunc(books, func(book shelfBook) bool {
		return book.path == selected
	}))
	s.metadata = nil
	if data, err := os.ReadFile(filepath.Join(s.data, "livros.json")); err == nil {
		var metadata map[string]json.RawMessage
		if json.Unmarshal(data, &metadata) == nil {
			s.metadata = metadata
		}
	}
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
	volume, err := openBook(path)
	if err != nil {
		return err
	}
	r.loadBook(path, volume)
	return nil
}

func (r *reader) loadBook(path string, volume *book) {
	r.bookPath, r.book = path, volume
	r.captureKey = ""
	r.pages = paginateWithOptions(volume, r.style, r.layoutFace(), r.readingOptions.normalized())
	r.position = filepath.Join(r.data, volume.key+".json")
	r.current, r.saved, r.notice = 0, -1, ""
	r.viewAnchor = anchor{}
	if previous, err := loadAnchor(r.position); err == nil {
		r.saved = findPage(r.pages, volume.chapters, previous)
		if r.saved < 0 {
			r.notice = r.labels.resumeFailed
		} else {
			r.viewAnchor = previous
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		log.Printf("retomada: %v", err)
		r.notice = r.labels.resumeFailed
	}
}

func (r *reader) restoreLibrary() {
	s := r.shelf
	if err := s.refresh(); err != nil {
		log.Printf("estante: %v", err)
		r.notice = r.labels.shelfFailed
		return
	}
	if !r.automatic {
		return
	}
	data, err := os.ReadFile(filepath.Join(s.data, "ultimo-livro.json"))
	target := s.sample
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
	index, volume := s.resumeBook(target, s.last.Key)
	if volume == nil {
		if s.last.Path != "" || index >= 0 {
			r.notice = r.labels.resumeFailed
		}
		return
	}
	r.loadBook(s.books[index].path, volume)
	if r.saved < 0 {
		return
	}
	s.selected = index
	r.current, r.reading = r.saved, true
	r.updateShelfProgress()
	if s.last.Key != "" && r.bookPath != target {
		if err := r.rememberBook(); err != nil {
			log.Printf("retomada: %v", err)
		}
	}
}

func (s *shelf) resumeBook(target, key string) (int, *book) {
	index := slices.IndexFunc(s.books, func(book shelfBook) bool { return book.path == target })
	if index >= 0 {
		volume, err := openBook(target)
		if err != nil {
			log.Printf("retomada: %v", err)
		} else if key == "" || volume.key == key {
			return index, volume
		}
	}
	if key != "" {
		// Só procure pela chave do conteúdo quando o caminho original falhar.
		for candidate, entry := range s.books {
			if candidate == index {
				continue
			}
			if volume, err := openBook(entry.path); err == nil && volume.key == key {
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
	last := lastBook{Path: r.bookPath, Key: r.book.key}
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
	return nil
}

func (r *reader) openShelfBook(ctx context.Context, index int) error {
	if index < 0 || index >= len(r.shelf.books) {
		return nil
	}
	r.shelf.selected = index
	r.notice = ""
	deadline, err := r.showButtonPress(ctx, r.shelfCanvas(shelfOpening))
	if err != nil {
		return err
	}
	if err := r.saveReading(); err != nil {
		log.Printf("salvar posição antes de abrir outro livro: %v", err)
		r.notice = r.labels.saveFailed
		return r.show(ctx, false)
	}
	openErr := r.chooseBook(r.shelf.books[index].path)
	if err := waitForButton(ctx, deadline); err != nil {
		return err
	}
	if openErr != nil {
		log.Printf("abrir EPUB: %v", openErr)
		r.notice = r.labels.bookFailed
		return r.show(ctx, false)
	}
	return r.activate(ctx, false)
}

func (r *reader) navigateShelf(ctx context.Context, delta int) error {
	feedback := shelfNextPressed
	if delta < 0 {
		feedback = shelfPreviousPressed
	}
	return r.moveShelf(ctx, delta, feedback)
}

func (r *reader) moveShelf(ctx context.Context, delta int, feedback shelfFeedback) error {
	s := r.shelf
	if len(s.books) < 2 || delta == 0 {
		return nil
	}
	next := s.selected + delta
	switch {
	case next < 0:
		return r.showShelf(ctx, shelfAtStart, false)
	case next >= len(s.books):
		return r.showShelf(ctx, shelfAtEnd, false)
	}
	s.selected = next
	r.notice = ""
	if !s.books[next].coverLoaded {
		if err := r.showShelf(ctx, feedback, false); err != nil {
			return err
		}
	}
	s.loadVisibleDetails(r.style)
	return r.showShelf(ctx, feedback, false)
}

func (r *reader) refreshShelf() bool {
	if r.shelf == nil {
		return false
	}
	if err := r.shelf.refresh(); err != nil {
		log.Printf("estante: %v", err)
		r.notice = r.labels.shelfFailed
		return false
	}
	return true
}

func (r *reader) refreshAfterUSB() {
	s := r.shelf
	var selected shelfBook
	if !r.reading && s != nil && s.selected < len(s.books) {
		selected = s.books[s.selected]
	}
	if !r.refreshShelf() {
		return
	}
	if !r.reading {
		if selected.key != "" && len(s.books) > 0 && s.books[s.selected].key != selected.key {
			if index, volume := s.resumeBook(selected.path, selected.key); volume != nil {
				s.selected = index
			}
		}
		return
	}
	index, volume := s.resumeBook(r.bookPath, r.book.key)
	if volume == nil {
		if err := r.saveReading(); err != nil {
			log.Printf("salvar posição após USB: %v", err)
			return
		}
		r.reading, r.notice = false, r.labels.resumeFailed
		return
	}
	// A chave confirma o conteúdo. Mantenha a página já aberta em memória.
	s.selected, r.bookPath = index, s.books[index].path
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

func (r *reader) updateShelfProgress() {
	if r.shelf == nil || r.shelf.selected >= len(r.shelf.books) {
		return
	}
	book := &r.shelf.books[r.shelf.selected]
	if book.path == r.bookPath {
		book.counted, book.pages, book.savedPage = true, len(r.pages), r.saved
		book.key = r.book.key
		if r.saved >= 0 {
			book.progress = r.pages[r.saved].progress
		}
	}
}

func (s *shelf) visibleBookRange() (first, end int) {
	const visibleBooks = shelfPageSize + 1 // O livro do painel ocupa um lugar na janela.
	first = min(s.selected/visibleBooks*visibleBooks, max(0, len(s.books)-visibleBooks))
	return first, min(first+visibleBooks, len(s.books))
}

func (s *shelf) visibleOtherBooks() []int {
	first, end := s.visibleBookRange()
	indices := make([]int, 0, shelfPageSize)
	for index := first; index < end; index++ {
		if index != s.selected {
			indices = append(indices, index)
		}
	}
	return indices
}

func (s *shelf) loadVisibleDetails(style *typography) {
	first, end := s.visibleBookRange()
	for index := range s.books {
		book := &s.books[index]
		if index < first || index >= end {
			book.cover, book.panelCover, book.slotCover, book.coverLoaded = nil, nil, nil, false
			continue
		}
		if !book.coverLoaded {
			book.cover, book.coverLoaded = coverThumbnail(book.path, book.coverPath), true
			book.slotCover = fitShelfCover(book.cover, image.Pt(shelfSlotWidth-2*shelfCoverInset, shelfSlotCoverHeight))
		}
	}
	if first < end {
		book := &s.books[s.selected]
		// A contagem e a posição aparecem somente no painel do livro selecionado.
		s.loadSelectedProgress(book, style)
		if book.panelCover == nil {
			book.panelCover = fitShelfCover(book.cover, shelfPanelCover.Size())
		}
	}
}

func (s *shelf) loadSelectedProgress(book *shelfBook, style *typography) {
	if book.counted {
		return
	}
	book.counted = true
	volume, err := openBook(book.path)
	if err != nil {
		return
	}
	pages := paginate(volume, style)
	book.pages, book.key = len(pages), volume.key
	if anchor, err := loadAnchor(filepath.Join(s.data, volume.key+".json")); err == nil {
		book.savedPage = findPage(pages, volume.chapters, anchor)
		if book.savedPage >= 0 {
			book.progress = pages[book.savedPage].progress
		}
	}
}

func epubCoverPath(packagePath string, opf packageXML) string {
	var legacyCover, href string
	for _, meta := range opf.Metadata {
		if strings.EqualFold(meta.Name, "cover") {
			legacyCover = meta.Content
			break
		}
	}
	for _, item := range opf.Manifest {
		if slices.Contains(strings.Fields(item.Properties), "cover-image") {
			href = item.Href
			break
		}
		if legacyCover != "" && item.ID == legacyCover {
			href = item.Href
		}
	}
	ref, err := url.Parse(href)
	if err != nil || ref.Path == "" || ref.Host != "" || ref.Scheme != "" || path.IsAbs(ref.Path) {
		return ""
	}
	filename := path.Join(path.Dir(packagePath), ref.Path)
	if filename == ".." || strings.HasPrefix(filename, "../") {
		return ""
	}
	return filename
}

func coverThumbnail(filename, coverPath string) *image.Gray {
	return loadCover(filename, coverPath, image.Pt(shelfCoverWidth, shelfCoverHeight))
}

func loadCover(filename, coverPath string, size image.Point) *image.Gray {
	if coverPath == "" {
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
		data, err := readEntry(entry)
		if err != nil {
			return nil
		}
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 12_000_000/config.Height {
			return nil
		}
		cover, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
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
		resize.CatmullRom.Scale(thumbnail, thumbnail.Bounds(), cover, cover.Bounds(), resize.Over, nil)
		return thumbnail
	}
	return nil
}
