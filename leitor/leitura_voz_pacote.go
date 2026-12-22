package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// O processo de voz pode durar minutos. Copie o motor e seus dados uma vez
// para a pasta privada da sessão, sem manter a partição de livros em uso.
func stageVoiceBundle(ctx context.Context, source, session string) (string, error) {
	info, err := os.Lstat(source)
	if err != nil || !info.IsDir() {
		return "", fs.ErrInvalid
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return "", err
	}
	defer root.Close()
	dir, err := os.MkdirTemp(session, "voz-")
	if err != nil {
		return "", err
	}
	remaining := int64(32 << 20)
	entries := 4096
	copyEntry := func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		entries--
		if entries < 0 || path == "espeak-ng-data" && !entry.IsDir() {
			return fs.ErrInvalid
		}
		dest := filepath.Join(dir, path)
		if entry.IsDir() && path != "espeak-ng" {
			return os.Mkdir(dest, 0700)
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > remaining {
			return fs.ErrInvalid
		}
		perm := fs.FileMode(0600)
		if path == "espeak-ng" {
			if info.Mode().Perm()&0111 == 0 {
				return fs.ErrPermission
			}
			perm = 0700
		}
		in, err := root.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if err != nil {
			return err
		}
		remaining -= info.Size()
		_, err = io.CopyN(out, in, info.Size())
		return errors.Join(err, out.Close())
	}
	for _, path := range []string{"espeak-ng", "espeak-ng-data"} {
		// WalkDir segue links quando o próprio ponto de partida é um link.
		info, err := root.Lstat(path)
		if err != nil || info.Mode()&fs.ModeSymlink != 0 {
			os.RemoveAll(dir)
			return "", fs.ErrInvalid
		}
		if err := fs.WalkDir(root.FS(), path, copyEntry); err != nil {
			os.RemoveAll(dir)
			return "", err
		}
	}
	return dir, nil
}
