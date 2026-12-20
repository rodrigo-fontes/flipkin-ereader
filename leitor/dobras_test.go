package main

import (
	"context"
	"image"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDobraNoCantoSuperiorDireito(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "livro.epub")
	if output, err := exec.Command("python3", "teste/gerar_epub.py", path).CombinedOutput(); err != nil {
		t.Fatalf("gerar EPUB: %v: %s", err, output)
	}
	volume, err := openBook(path)
	if err != nil {
		t.Fatal(err)
	}
	panel := &quickTestDisplay{}
	r := reader{style: style, labels: translations["pt"], data: dir, panel: panel, reading: true}
	r.loadBook(path, volume)
	ctx := context.Background()
	corner := image.Pt(width-8, 8)
	if shade := r.readingCanvas(false).GrayAt(corner.X, corner.Y); shade != white {
		t.Fatalf("página sem dobra tem preenchimento no canto: %v", shade)
	}
	if _, err := r.touch(ctx, corner); err != nil {
		t.Fatal(err)
	}
	if r.current != 0 || !r.readingQuickUntil.IsZero() || len(panel.regions) != 1 || panel.regions[0] != foldArea {
		t.Fatalf("o toque deve redesenhar somente o canto, na mesma página: %v", panel.regions)
	}
	if folds := loadFolds(dir)[volume.key]; len(folds) != 1 || folds[0] != r.activeAnchor() {
		t.Fatalf("dobra não persistiu no trecho atual: %v", folds)
	}
	frame := r.readingCanvas(false)
	left := width - foldSize
	backing := frame.GrayAt(corner.X, corner.Y).Y
	flap := frame.GrayAt(left+4, foldSize-4).Y
	crease := frame.GrayAt(left+20, 20).Y
	shadow := frame.GrayAt(left-1, foldSize).Y
	if backing >= white.Y || flap >= backing || crease >= flap || shadow >= flap ||
		frame.GrayAt(foldArea.Min.X-1, foldSize).Y != white.Y {
		t.Fatal("esperados verso, vinco e sombra, contidos no canto da página")
	}
	if _, err := r.touch(ctx, image.Pt(width/2, 44)); err != nil || r.readingQuickUntil.IsZero() {
		t.Fatalf("o centro do topo deve continuar abrindo a alça: %v", err)
	}
	if _, err := r.touch(ctx, corner); err != nil {
		t.Fatal(err)
	}
	if len(loadFolds(dir)[volume.key]) != 0 || r.readingCanvas(false).GrayAt(corner.X, corner.Y) != white {
		t.Fatal("um segundo toque deve retirar a dobra e limpar o preenchimento")
	}
}
