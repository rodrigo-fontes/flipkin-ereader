package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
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
	// Marcador vazio: a pasta antiga já foi toda conferida na nova e não é mais lida.
	booksMigratedMarker = "pasta-livros-migrada"
)

type libraryFileEntry struct {
	path string
	info fs.FileInfo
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

func isRegularEPUB(e fs.DirEntry) bool {
	return !strings.HasPrefix(e.Name(), "._") && e.Type().IsRegular() && strings.EqualFold(filepath.Ext(e.Name()), ".epub")
}

// copyEPUBVerified copia src para dst (que não pode existir) e só publica o nome
// final depois de reler a cópia e conferir o SHA-256 da origem.
func copyEPUBVerified(src, dst, sum string) error {
	srcInfo, err := os.Lstat(src)
	if err != nil || !srcInfo.Mode().IsRegular() {
		return errors.New("origem inválida")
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
	defer os.Remove(tmpPath)
	_, cErr := io.Copy(out, in)
	if err := errors.Join(cErr, out.Sync(), out.Close()); err != nil {
		return err
	}
	if actual, err := fileSHA256(tmpPath); err != nil || actual != sum {
		return errors.New("cópia do EPUB não conferiu após gravação")
	}
	_ = os.Chtimes(tmpPath, srcInfo.ModTime(), srcInfo.ModTime())
	return os.Rename(tmpPath, dst)
}

// freeBookPath não sobrescreve outro livro que tenha o mesmo nome na pasta nova.
func freeBookPath(dir, name string) (string, error) {
	ext := filepath.Ext(name)
	candidate := filepath.Join(dir, name)
	for n := 2; ; n++ {
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
		candidate = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), n, ext))
	}
}

func epubHashes(dir string, entries []fs.DirEntry) map[string]bool {
	sums := make(map[string]bool)
	for _, e := range entries {
		if !isRegularEPUB(e) {
			continue
		}
		if sum, err := fileSHA256(filepath.Join(dir, e.Name())); err == nil {
			sums[sum] = true
		}
	}
	return sums
}

// migrateLegacyBooks copia para a pasta nova o que falta, comparando por SHA-256,
// e só devolve true quando todo EPUB da antiga está conferido na nova. Nunca apaga
// a cópia antiga; repetir depois de uma queda é seguro.
func migrateLegacyBooks(primary, legacy, sample string) bool {
	root := filepath.Dir(filepath.Dir(primary))
	if !noSymlinkPath(root, primary) || !noSymlinkPath(root, legacy) || os.MkdirAll(primary, 0755) != nil {
		return false
	}
	current, err := os.ReadDir(primary)
	if err != nil {
		return false
	}
	for _, e := range current {
		if n := e.Name(); strings.HasPrefix(n, booksMigrationTempPrefix) && strings.HasSuffix(n, booksMigrationTempSuffix) && e.Type().IsRegular() {
			_ = os.Remove(filepath.Join(primary, n))
		}
	}
	entries, err := os.ReadDir(legacy)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	existing := epubHashes(primary, current)
	complete := true
	for _, e := range entries {
		src := filepath.Join(legacy, e.Name())
		if !isRegularEPUB(e) || src == sample {
			continue
		}
		sum, err := fileSHA256(src)
		if err == nil && existing[sum] {
			continue
		}
		var dst string
		if err == nil {
			dst, err = freeBookPath(primary, e.Name())
		}
		if err == nil {
			err = copyEPUBVerified(src, dst, sum)
		}
		if err != nil {
			log.Printf("migração de livro (%s): %v", e.Name(), err)
			complete = false
			continue
		}
		existing[sum] = true
	}
	if !complete {
		return false
	}
	// Os nomes novos precisam estar no disco antes do marcador.
	directory, err := os.Open(primary)
	if err != nil {
		return false
	}
	defer directory.Close()
	return directory.Sync() == nil
}

// legacyBooksPending diz se a pasta antiga ainda entra na Biblioteca. Sem marcador,
// tenta concluir a migração; com marcador, a antiga não é lida nem listada.
func legacyBooksPending(primary, legacy, sample, dataDir string) (bool, error) {
	if legacy == "" || legacy == primary {
		return false, nil
	}
	if dataDir == "" {
		return true, nil
	}
	marker := filepath.Join(dataDir, booksMigratedMarker)
	if _, err := os.Lstat(marker); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if !migrateLegacyBooks(primary, legacy, sample) {
		return true, nil
	}
	if err := writeAtomic(dataDir, marker, func(*os.File) error { return nil }); err != nil {
		log.Printf("marcador da migração de livros: %v", err)
		return true, nil
	}
	return false, nil
}

// readEPUBDir lista os EPUBs de dir, sem os que já têm o mesmo SHA-256 em skip.
func readEPUBDir(dir, sample string, skip map[string]bool) ([]libraryFileEntry, error) {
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
		if !isRegularEPUB(e) || fn == sample {
			continue
		}
		if len(skip) > 0 {
			if sum, err := fileSHA256(fn); err == nil && skip[sum] {
				continue
			}
		}
		if info, err := e.Info(); err == nil {
			out = append(out, libraryFileEntry{fn, info})
		}
	}
	return out, nil
}

// listLibraryFiles devolve os livros e o caminho da pasta antiga, usado apenas
// para reconhecer os Recentes gravados antes da migração.
func listLibraryFiles(configured, sample, dataDir string) ([]libraryFileEntry, string, error) {
	primary, legacy := resolveLibraryDirs(configured)
	if primary == "" {
		return nil, "", nil
	}
	pending, err := legacyBooksPending(primary, legacy, sample, dataDir)
	if err != nil {
		return nil, legacy, err
	}
	files, err := readEPUBDir(primary, sample, nil)
	if err != nil || !pending {
		return files, legacy, err
	}
	existing := make(map[string]bool)
	for _, f := range files {
		if sum, err := fileSHA256(f.path); err == nil {
			existing[sum] = true
		}
	}
	old, err := readEPUBDir(legacy, sample, existing)
	if err != nil {
		return nil, legacy, err
	}
	return append(files, old...), legacy, nil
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
