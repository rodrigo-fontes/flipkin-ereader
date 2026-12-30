package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	booksMigrationTempPrefix = ".migrar-"
	booksMigrationTempSuffix = ".tmp"
	migratedBooksFile        = "pasta-livros-migrados.json"
)

type libraryFileEntry struct {
	path       string
	info       fs.FileInfo
	fromLegacy bool
}

func resolveLibraryDirs(configured string) (string, string) {
	clean := filepath.Clean(configured)
	if clean == "" || clean == "." {
		return "", ""
	}
	base, parent := filepath.Base(clean), filepath.Dir(clean)
	if base == "livros" && filepath.Base(parent) == "flipkin-reader" && filepath.Base(filepath.Dir(parent)) == "extensions" {
		return filepath.Join(filepath.Dir(filepath.Dir(parent)), "FlipKin", "livros"), clean
	}
	if base == "livros" && filepath.Base(parent) == "FlipKin" {
		return clean, filepath.Join(filepath.Dir(parent), "extensions", "flipkin-reader", "livros")
	}
	return clean, ""
}

func noSymlinkPath(stopAt, target string) bool {
	for stop, cur := filepath.Clean(stopAt), filepath.Clean(target); cur != stop && cur != filepath.Dir(cur); cur = filepath.Dir(cur) {
		info, err := os.Lstat(cur)
		if (err == nil && (info.Mode()&fs.ModeSymlink != 0 || !info.IsDir())) || (err != nil && !errors.Is(err, os.ErrNotExist)) {
			return false
		}
	}
	return true
}

func fileSHA256(filename string) (string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	defer file.Close()
	h := sha256.New()
	_, err = io.Copy(h, file)
	return hex.EncodeToString(h.Sum(nil)), err
}

func epubContentKey(filename string) string {
	if archive, err := zip.OpenReader(filename); err == nil {
		_, _, _, err = epubPackage(&archive.Reader)
		key := "epub:" + collectionBookKey(archive.File)
		archive.Close()
		if err == nil {
			return key
		}
	}
	if sum, err := fileSHA256(filename); err == nil {
		return "sha256:" + sum
	}
	return ""
}

func isRegularEPUB(e fs.DirEntry) bool {
	return !strings.HasPrefix(e.Name(), "._") && e.Type().IsRegular() && strings.EqualFold(filepath.Ext(e.Name()), ".epub")
}

func copyEPUBVerified(src, dst string) error {
	srcInfo, err := os.Lstat(src)
	if err != nil || !srcInfo.Mode().IsRegular() {
		return errors.New("origem inválida")
	}
	if _, err := os.Lstat(dst); err == nil || !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmpPath := filepath.Join(filepath.Dir(dst), booksMigrationTempPrefix+filepath.Base(dst)+booksMigrationTempSuffix)
	_ = os.Remove(tmpPath)
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	digest := sha256.New()
	_, cErr := io.Copy(io.MultiWriter(out, digest), in)
	if err := errors.Join(cErr, out.Sync(), out.Close()); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if actual, err := fileSHA256(tmpPath); err != nil || actual != hex.EncodeToString(digest.Sum(nil)) {
		_ = os.Remove(tmpPath)
		return errors.New("cópia do EPUB não conferiu após gravação")
	}
	_ = os.Chtimes(tmpPath, srcInfo.ModTime(), srcInfo.ModTime())
	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func migrateLegacyBooks(primary, legacy, dataDir string, migrated map[string]string) {
	if primary == "" || legacy == "" || primary == legacy {
		return
	}
	root := filepath.Dir(filepath.Dir(primary))
	if !noSymlinkPath(root, primary) || !noSymlinkPath(root, legacy) || os.MkdirAll(primary, 0755) != nil {
		return
	}
	cur, _ := os.ReadDir(primary)
	for _, e := range cur {
		if n := e.Name(); strings.HasPrefix(n, booksMigrationTempPrefix) && strings.HasSuffix(n, booksMigrationTempSuffix) && e.Type().IsRegular() {
			_ = os.Remove(filepath.Join(primary, n))
		}
	}
	entries, err := os.ReadDir(legacy)
	if err != nil {
		return
	}
	var pending []fs.DirEntry
	for _, e := range entries {
		if _, err := os.Lstat(filepath.Join(primary, e.Name())); isRegularEPUB(e) && errors.Is(err, os.ErrNotExist) {
			pending = append(pending, e)
		}
	}
	if len(pending) == 0 {
		return
	}
	existing := make(map[string]bool)
	for _, e := range cur {
		if k := epubContentKey(filepath.Join(primary, e.Name())); isRegularEPUB(e) && k != "" {
			existing[k] = true
		}
	}
	dirty := false
	for _, e := range pending {
		name := e.Name()
		src, dst := filepath.Join(legacy, name), filepath.Join(primary, name)
		if k := epubContentKey(src); k != "" && (existing[k] || migrated[name] == k) {
			continue
		} else if err := copyEPUBVerified(src, dst); err != nil {
			log.Printf("migração de livro (%s): %v", name, err)
		} else if k != "" {
			existing[k], migrated[name], dirty = true, k, true
		}
	}
	if dirty && dataDir != "" {
		_ = writeAtomic(dataDir, filepath.Join(dataDir, migratedBooksFile), func(f *os.File) error {
			return json.NewEncoder(f).Encode(migrated)
		})
	}
}

func readEPUBDir(dir, sample string, fromLegacy bool, migrated map[string]string) ([]libraryFileEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []libraryFileEntry
	for _, e := range entries {
		fn := filepath.Join(dir, e.Name())
		if !isRegularEPUB(e) || fn == sample || (fromLegacy && migrated[e.Name()] != "" && migrated[e.Name()] == epubContentKey(fn)) {
			continue
		}
		if info, err := e.Info(); err == nil {
			out = append(out, libraryFileEntry{fn, info, fromLegacy})
		}
	}
	return out, nil
}

func listLibraryFiles(configured, sample, dataDir string) ([]libraryFileEntry, string, error) {
	primary, legacy := resolveLibraryDirs(configured)
	if primary == "" {
		return nil, "", nil
	}
	migrated := make(map[string]string)
	if dataDir != "" {
		if raw, err := os.ReadFile(filepath.Join(dataDir, migratedBooksFile)); err == nil {
			_ = json.Unmarshal(raw, &migrated)
		}
	}
	migrateLegacyBooks(primary, legacy, dataDir, migrated)
	pf, err := readEPUBDir(primary, sample, false, nil)
	if err != nil || legacy == "" || legacy == primary {
		return pf, "", err
	}
	lf, err := readEPUBDir(legacy, sample, true, migrated)
	if err != nil {
		return nil, legacy, err
	}
	return append(pf, lf...), legacy, nil
}

func trackPrimaryOrSkipLegacy(book shelfBook, fromLegacy bool, keys map[string]bool) bool {
	key := "epub:" + book.collectionKey
	if strings.HasPrefix(book.collectionKey, "arquivo:") {
		if sum, err := fileSHA256(book.path); err == nil {
			key = "sha256:" + sum
		} else {
			return false
		}
	}
	if fromLegacy {
		return keys[key]
	}
	keys[key] = true
	return false
}

func lookupRecentShelfEntry(recent map[string]recentShelfBook, filename, legacyDir string, info fs.FileInfo) (recentShelfBook, bool, bool) {
	if info == nil {
		return recentShelfBook{}, false, false
	}
	if entry, ok := recent[filename]; ok && entry.matches(info) {
		return entry, true, false
	}
	match := func(e recentShelfBook) bool {
		d := e.Modified.Sub(info.ModTime())
		return !e.ReadAt.IsZero() && e.Size == info.Size() && e.Progress >= 0 && e.Progress <= fullReadingProgress && d >= -2*time.Second && d <= 2*time.Second
	}
	base := filepath.Base(filename)
	if entry, ok := recent[filepath.Join(legacyDir, base)]; legacyDir != "" && ok && match(entry) {
		return entry, true, true
	}
	for recorded, entry := range recent {
		if filepath.Base(recorded) == base && match(entry) {
			return entry, true, recorded != filename
		}
	}
	return recentShelfBook{}, false, false
}

func movedBookCandidatePath(configured, target string) string {
	primary, legacy := resolveLibraryDirs(configured)
	if primary == "" || legacy == "" || target == "" {
		return ""
	}
	if dir := filepath.Dir(filepath.Clean(target)); dir == legacy {
		return filepath.Join(primary, filepath.Base(target))
	} else if dir == primary {
		return filepath.Join(legacy, filepath.Base(target))
	}
	return ""
}
