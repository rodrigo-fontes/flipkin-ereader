package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	shelfCoverDelay    = 120 * time.Millisecond
	shelfPrefetchDelay = 650 * time.Millisecond
)

type shelfCoverJob struct {
	book     shelfBook
	panel    bool
	prefetch bool
	cacheDir string
}
type shelfCoverResult struct {
	shelfCoverJob
	art *image.Gray
}
type shelfCoverLoader struct {
	timer  *time.Timer
	delay  <-chan time.Time
	jobs   []shelfCoverJob
	done   <-chan []shelfCoverResult
	cancel context.CancelFunc
}

func (s *shelf) pendingCovers() []shelfCoverJob {
	if active := s.activeBook(); s.continueView && active >= 0 {
		book := s.books[active]
		if !book.panelLoaded && book.coverPath != "" {
			return []shelfCoverJob{{book: book, panel: true, cacheDir: s.coverCacheDir()}}
		}
		return nil
	}
	var jobs []shelfCoverJob
	for _, index := range s.visibleBooks() {
		book := s.books[index]
		if !book.coverLoaded && book.coverPath != "" {
			jobs = append(jobs, shelfCoverJob{book: book, cacheDir: s.coverCacheDir()})
			if len(jobs) == 3 {
				break
			}
		}
	}
	return jobs
}

func (s *shelf) prefetchCovers() []shelfCoverJob {
	indices := s.matchingBooks()
	pages := (len(indices) + shelfPageSize - 1) / shelfPageSize
	tryPage := func(page int) []shelfCoverJob {
		if page < 0 || page >= pages {
			return nil
		}
		first := page * shelfPageSize
		for _, index := range indices[first:min(first+shelfPageSize, len(indices))] {
			book := s.books[index]
			if book.coverPath != "" && !book.coverPrepared && !book.coverLoaded {
				return []shelfCoverJob{{book: book, prefetch: true, cacheDir: s.coverCacheDir()}}
			}
		}
		return nil
	}
	if jobs := tryPage(s.page); jobs != nil {
		return jobs
	}
	// Warm nearby pages, favoring the next page over the previous one.
	for distance := 1; distance <= 8 && distance < pages; distance++ {
		if jobs := tryPage(s.page + distance); jobs != nil {
			return jobs
		}
		if jobs := tryPage(s.page - distance); jobs != nil {
			return jobs
		}
	}
	return nil
}

func (l *shelfCoverLoader) pausePrefetch() {
	if len(l.jobs) > 0 && l.jobs[0].prefetch {
		l.schedule(nil)
	}
}

func sameCoverJob(a, b shelfCoverJob) bool {
	return a.panel == b.panel && a.prefetch == b.prefetch && a.book.path == b.book.path && a.book.info == b.book.info
}

func (l *shelfCoverLoader) schedule(jobs []shelfCoverJob) {
	if slices.EqualFunc(l.jobs, jobs, sameCoverJob) {
		return
	}
	l.jobs = jobs
	if l.timer != nil {
		l.timer.Stop()
	}
	l.delay = nil
	if l.cancel != nil {
		l.cancel()
	}
	if len(jobs) > 0 {
		delay := shelfCoverDelay
		if jobs[0].prefetch {
			delay = shelfPrefetchDelay
		}
		l.timer = time.NewTimer(delay)
		l.delay = l.timer.C
	}
}

func (l *shelfCoverLoader) start(parent context.Context) {
	l.delay = nil
	if l.done != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	l.cancel = cancel
	result := make(chan []shelfCoverResult, 1)
	l.done = result
	go func(jobs []shelfCoverJob) {
		var results []shelfCoverResult
		for _, job := range jobs {
			if ctx.Err() != nil {
				break
			}
			size := image.Pt(shelfSlotCoverWidth, shelfSlotCoverHeight)
			if job.panel {
				size = shelfPanelCover.Size()
			}
			art := job.cachedCover(ctx, size)
			if ctx.Err() != nil {
				break
			}
			results = append(results, shelfCoverResult{job, art})
		}
		if len(jobs) > 0 && ctx.Err() == nil {
			trimCoverCache(jobs[0].cacheDir)
		}
		result <- results
	}(l.jobs)
}

func (l *shelfCoverLoader) finish(s *shelf, results []shelfCoverResult) image.Rectangle {
	l.cancel()
	l.cancel = nil
	l.done = nil
	l.jobs = nil
	if l.timer != nil {
		l.timer.Stop()
	}
	l.delay = nil
	var changed image.Rectangle
	if s == nil {
		return changed
	}
	visible := s.visibleBooks()
	active := s.activeBook()
	detail := s.continueView && active >= 0
	for _, result := range results {
		index := slices.IndexFunc(s.books, func(book shelfBook) bool {
			return book.path == result.book.path && book.info == result.book.info
		})
		if index < 0 {
			continue
		}
		book := &s.books[index]
		if result.panel {
			if index != active {
				continue
			}
			for i := range s.books {
				if i != index {
					s.books[i].panelCover, s.books[i].panelLoaded, s.books[i].panelCacheChecked = nil, false, false
				}
			}
			book.panelLoaded, book.panelCover = true, result.art
			if detail && result.art != nil {
				changed = changed.Union(shelfPanelCover.Inset(-2))
			}
		} else {
			book.coverPrepared, book.coverLoaded, book.slotCover = true, true, result.art
			if slot := slices.Index(visible, index); !detail && slot >= 0 && result.art != nil {
				changed = changed.Union(shelfSlotCover(shelfSlot(slot)).Inset(-2))
			}
		}
	}
	s.trimCoverMemory()
	return changed
}

func (s *shelf) trimCoverMemory() {
	// Keep the current page in RAM when browsing a large collection.
	const limit = 60
	retained := 0
	for _, book := range s.books {
		if book.slotCover != nil {
			retained++
		}
	}
	if retained <= limit {
		return
	}
	visible := s.visibleBooks()
	for i := range s.books {
		if retained <= limit {
			break
		}
		book := &s.books[i]
		if book.slotCover != nil && !slices.Contains(visible, i) {
			book.slotCover, book.coverLoaded, book.slotCacheChecked = nil, false, false
			retained--
		}
	}
}

func (s *shelf) coverCacheDir() string {
	if s.data == "" {
		return ""
	}
	return filepath.Join(s.data, "miniaturas")
}

func (s *shelf) loadVisibleCachedCovers() {
	dir := s.coverCacheDir()
	if dir == "" {
		return
	}
	if active := s.activeBook(); s.continueView && active >= 0 {
		book := &s.books[active]
		if !book.panelLoaded && !book.panelCacheChecked && book.coverPath != "" {
			book.panelCacheChecked = true
			job := shelfCoverJob{book: *book, panel: true, cacheDir: dir}
			if art := job.readCachedCover(shelfPanelCover.Size()); art != nil {
				for i := range s.books {
					if i != active {
						s.books[i].panelCover, s.books[i].panelLoaded, s.books[i].panelCacheChecked = nil, false, false
					}
				}
				book.panelCover, book.panelLoaded = art, true
			}
		}
		return
	}
	for _, index := range s.visibleBooks() {
		book := &s.books[index]
		if book.coverLoaded || book.slotCacheChecked || book.coverPath == "" {
			continue
		}
		book.slotCacheChecked = true
		job := shelfCoverJob{book: *book, cacheDir: dir}
		if art := job.readCachedCover(image.Pt(shelfSlotCoverWidth, shelfSlotCoverHeight)); art != nil {
			book.slotCover, book.coverLoaded, book.coverPrepared = art, true, true
		}
	}
	s.trimCoverMemory()
}

func (job shelfCoverJob) cachePaths(size image.Point) (preferred, legacy string) {
	if job.cacheDir == "" {
		return "", ""
	}
	if job.book.coverTag != "" {
		// ZIP entry identity survives a USB remount and is independent of the host's file times.
		key := sha256.Sum256([]byte(fmt.Sprintf("v2\n%s\n%s\n%v", job.book.coverPath, job.book.coverTag, size)))
		preferred = filepath.Join(job.cacheDir, fmt.Sprintf("%x.png", key))
	}
	if job.book.info != nil {
		key := sha256.Sum256([]byte(fmt.Sprintf("v1\n%s\n%s\n%d\n%d\n%v", job.book.path, job.book.coverPath, job.book.info.Size(), job.book.info.ModTime().UnixNano(), size)))
		legacy = filepath.Join(job.cacheDir, fmt.Sprintf("%x.png", key))
		if preferred == "" {
			return legacy, ""
		}
	}
	return preferred, legacy
}

func readCoverThumbnail(path string, size image.Point) *image.Gray {
	if path == "" {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	config, err := png.DecodeConfig(io.LimitReader(file, 1<<20))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > size.X || config.Height > size.Y {
		return nil
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil
	}
	decoded, err := png.Decode(io.LimitReader(file, 1<<20))
	if err != nil {
		return nil
	}
	art, _ := decoded.(*image.Gray)
	return art
}

func (job shelfCoverJob) readCachedCover(size image.Point) *image.Gray {
	preferred, legacy := job.cachePaths(size)
	if art := readCoverThumbnail(preferred, size); art != nil {
		return art
	}
	return readCoverThumbnail(legacy, size)
}

func (job shelfCoverJob) cachedCover(ctx context.Context, size image.Point) *image.Gray {
	if art := job.readCachedCover(size); art != nil {
		return art
	}
	art := loadCoverContext(ctx, job.book.path, job.book.coverPath, size)
	preferred, _ := job.cachePaths(size)
	if art != nil && preferred != "" && ctx.Err() == nil && os.MkdirAll(job.cacheDir, 0700) == nil {
		_ = writeAtomic(job.cacheDir, preferred, func(file *os.File) error {
			return (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(file, art)
		})
	}
	return art
}

func trimCoverCache(dir string) {
	const limit = 128
	if dir == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= limit {
		return
	}
	var thumbnails []os.FileInfo
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".png" {
			continue
		}
		if info, err := entry.Info(); err == nil {
			thumbnails = append(thumbnails, info)
		}
	}
	slices.SortFunc(thumbnails, func(a, b os.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, entry := range thumbnails[:max(0, len(thumbnails)-limit)] {
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}
