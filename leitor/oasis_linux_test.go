package main

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestOrientacaoPersistida(t *testing.T) {
	file := filepath.Join(t.TempDir(), "orientacao")
	if got := savedPortrait(file); got != "" {
		t.Fatalf("arquivo ausente: %q", got)
	}
	if err := savePortrait(file, "D"); err != nil {
		t.Fatal(err)
	}
	if got := savedPortrait(file); got != "D" {
		t.Fatalf("orientação salva: %q", got)
	}
	if err := os.WriteFile(file, []byte("L\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := savedPortrait(file); got != "" {
		t.Fatalf("orientação fora do retrato: %q", got)
	}
}

func TestOasisPortraitControls(t *testing.T) {
	if portraitFromInput(15) != "U" || portraitFromInput(16) != "D" || portraitFromInput(0) != "" {
		t.Fatal("apenas os dois valores de retrato do sensor devem orientar a página")
	}
	if pageDirection(keyForward, "U") != 1 || pageDirection(keyBack, "U") != -1 ||
		pageDirection(keyForward, "D") != -1 || pageDirection(keyBack, "D") != 1 {
		t.Fatal("botão superior deve avançar em ambas as posições")
	}

	limits := touchInfo{x: axis{0, 1263}, y: axis{0, 1679}}
	tap := image.Pt(100, 200)
	if point := logicalTouch(tap, limits, "U"); point != tap {
		t.Fatalf("orientação U: %v", point)
	}
	if point := logicalTouch(tap, limits, "D"); point != image.Pt(1163, 1479) {
		t.Fatalf("orientação D: %v", point)
	}
}

func TestOasisControlesRapidosNaSolturaDoToque(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	top := image.Pt(width/2, 44)
	leftEdge := image.Pt(20, 20)
	limits := touchInfo{x: axis{0, width - 1}, y: axis{0, height - 1}}
	for _, orientation := range []string{"U", "D"} {
		for _, tc := range []struct {
			name    string
			reading bool
			start   *image.Point
			end     image.Point
			dragged bool
			want    settingsState
		}{
			{"toque biblioteca", false, &top, top, false, settingsQuick},
			{"toque leitura", true, &top, top, false, settingsQuick},
			{"arraste alca biblioteca", false, &top, top.Add(image.Pt(12, 185)), true, settingsQuick},
			{"arraste alca leitura", true, &top, top.Add(image.Pt(12, 185)), true, settingsQuick},
			{"arraste borda fora da alca", false, &leftEdge, leftEdge.Add(image.Pt(4, 185)), true, settingsQuick},
			{"soltura sem inicio", true, nil, top, false, settingsClosed},
			{"arraste devolvido a alca", true, &top, top, true, settingsClosed},
			{"arraste lateral no topo", true, &top, top.Add(image.Pt(210, 18)), true, settingsClosed},
		} {
			t.Run(orientation+"/"+tc.name, func(t *testing.T) {
				r := reader{reading: tc.reading, saved: -1, pages: []page{{}}, book: &book{}, shelf: &shelf{},
					style: style, labels: translations["pt"], panel: &testDisplay{}}
				raw := logicalTouch(tc.end, limits, orientation)
				event := inputEvent{tap: &raw, rawTouch: &limits, touchDragged: tc.dragged}
				var start *image.Point
				if tc.start != nil {
					first := logicalTouch(*tc.start, limits, orientation)
					logical := logicalTouch(first, limits, orientation)
					start = &logical
				}
				consumed, err := r.settingsGesture(ctx, start, logicalTouch(*event.tap, *event.rawTouch, orientation), event.touchDragged)
				if err != nil || !consumed || r.settings != tc.want {
					t.Fatalf("estado=%d, esperava %d; tratado=%t; erro=%v", r.settings, tc.want, consumed, err)
				}
			})
		}
	}
}

func TestOasisFecharControlesRapidosNaoConsomeToqueSeguinte(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	limits := touchInfo{x: axis{0, width - 1}, y: axis{0, height - 1}}
	top := image.Pt(width/2, 44)
	next := image.Pt(width-10, bodyArea.Min.Y+40)
	for _, orientation := range []string{"U", "D"} {
		for _, closeWith := range []struct {
			name  string
			point image.Point
		}{
			{"botao", quickClose.Min}, {"alca", top}, {"fora em cima do proximo", image.Pt(next.X, height-170)},
		} {
			t.Run(orientation+"/"+closeWith.name, func(t *testing.T) {
				r := reader{reading: true, current: 1, saved: 1, pages: make([]page, 3), book: &book{},
					position: filepath.Join(t.TempDir(), "posicao.json"), style: style, labels: translations["pt"], panel: &testDisplay{}}
				tap := func(p image.Point) {
					t.Helper()
					raw := logicalTouch(p, limits, orientation)
					event := inputEvent{tap: &raw, rawTouch: &limits}
					point := logicalTouch(*event.tap, *event.rawTouch, orientation)
					consumed, err := r.settingsGesture(ctx, &point, point, event.touchDragged)
					if err != nil {
						t.Fatal(err)
					}
					if !consumed {
						if exit, err := r.touch(ctx, point); exit || err != nil {
							t.Fatalf("toque saiu da leitura: %t, %v", exit, err)
						}
					}
				}
				tap(top)
				if r.settings != settingsQuick {
					t.Fatal("o primeiro toque não abriu o painel")
				}
				tap(closeWith.point)
				if r.settings != settingsClosed || r.current != 1 || !r.reading {
					t.Fatal("o toque de fechamento chegou à leitura")
				}
				tap(next)
				if r.current != 2 {
					t.Fatal("o toque seguinte à saída não virou a página")
				}
			})
		}
	}
}

func TestOasisDeslizeDeLeituraNaoAbreControlesRapidos(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{reading: true, current: 1, saved: 1, pages: make([]page, 3), book: &book{},
		position: filepath.Join(t.TempDir(), "posicao.json"), style: style, labels: translations["pt"], panel: &testDisplay{}}
	start := image.Pt(width-100, bodyArea.Min.Y+90)
	end := start.Add(image.Pt(-220, 15))
	handled, err := r.settingsGesture(context.Background(), &start, end, true)
	if err != nil || !handled || r.current != 2 || r.settings != settingsClosed {
		t.Fatalf("deslize de leitura: tratado=%t, página=%d, estado=%d, erro=%v", handled, r.current, r.settings, err)
	}
}

func TestRotacaoDoQuadroComInterfaceNativaPausada(t *testing.T) {
	for _, c := range []struct {
		logical, native string
		base, current   int
		flip            bool
	}{
		{"U", "U", 0, 0, false},
		{"D", "U", 0, 0, true},
		{"D", "U", 0, 2, false},
		{"U", "D", 2, 2, true},
		{"U", "D", 2, 0, false},
		{"D", "D", -1, -1, false},
		{"U", "D", -1, -1, true},
	} {
		if got := needsRotation(c.logical, c.native, c.base, c.current); got != c.flip {
			t.Errorf("%+v: rotação = %t", c, got)
		}
	}
}

func TestMultitouchRelease(t *testing.T) {
	var touch touchState
	touch.update(evAbs, absTracking, 10, true)
	touch.update(evAbs, absMTX, 120, true)
	touch.update(evAbs, absMTY, 300, true)
	if got := touch.update(evSync, synReport, 0, true); got != nil {
		t.Fatalf("o contato não deve abrir a Biblioteca: %v", got)
	}
	if got := touch.pressPoint(); got == nil || *got != image.Pt(120, 300) {
		t.Fatalf("confirmação no contato: %v", got)
	}
	if got := touch.pressPoint(); got != nil {
		t.Fatalf("confirmação repetida: %v", got)
	}
	touch.update(evAbs, absMTX, 140, true)
	touch.update(evAbs, absTracking, -1, true)
	point := touch.update(evSync, synReport, 0, true)
	if point == nil || *point != image.Pt(140, 300) {
		t.Fatalf("toque=%v", point)
	}
	if point := touch.update(evSync, synReport, 0, true); point != nil {
		t.Fatalf("toque repetido=%v", point)
	}
}
