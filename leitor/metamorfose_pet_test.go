package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMetamorphosisShowsOnlyAfterPhaseChangesAndOnlyOnce(t *testing.T) {
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	sprites := image.NewNRGBA(image.Rect(0, 0, 600, 460))
	sprites.SetNRGBA(20, 20, color.NRGBA{A: 255})
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, sprites); err != nil {
		t.Fatal(err)
	}
	var classic bytes.Buffer
	if err := png.Encode(&classic, blank()); err != nil {
		t.Fatal(err)
	}
	cache := poseCache{Species: "sapo", Phase: 1, Version: "0123456789ab", Poses: map[string]cachedPose{
		"evoluir": {Version: "0123456789ab", PNG: pngData.Bytes()},
	}}
	path := poseCachePath(state, device)
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, language: "pt", integrationSync: client}
	savePhase := func() {
		t.Helper()
		if err := client.writePoseCache(path, cache); err != nil {
			t.Fatal(err)
		}
		if err := client.updatePetCache(petCachePath(state, device), petCache{Version: cache.Version,
			PNG: classic.Bytes(), Presentation: &petPresentation{Species: cache.Species, Phase: &cache.Phase, Name: "Pet de teste"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	savePhase()
	if frame, _ := r.metamorphosisCanvas(time.Now()); frame != nil {
		t.Fatal("primeira sincronização não representa mudança de fase")
	}
	cache.Phase, cache.Version = 2, "abcdef012345"
	savePhase()
	r.deviceOptions.RestMode = restDiscrete
	if frame, _ := r.metamorphosisCanvas(time.Now()); frame != nil {
		t.Fatal("o modo Discreta não exibe a festa")
	}
	r.deviceOptions.RestMode = restPet
	frame, shown := r.metamorphosisCanvas(time.Now())
	if frame == nil || shown == nil {
		t.Fatal("nova fase deve deixar a festa pendente")
	}
	shown()
	savePhase()
	if frame, _ := r.metamorphosisCanvas(time.Now()); frame != nil {
		t.Fatal("revalidar a mesma fase não deve reexibir a festa")
	}

	// Uma fase sem pose pode receber arte mais tarde. A revalidação
	// preserva o prazo original, independentemente da versão da arte.
	cache.Phase, cache.Version = 3, "abcabc012345"
	art := cache.Poses
	cache.Poses = nil
	savePhase()
	deadline := loadPoseCache(path).CelebrateUntil
	if deadline == 0 {
		t.Fatal("a fase deve ter prazo mesmo sem arte")
	}
	cache.Poses, cache.Version = art, "abcabcabcdef"
	savePhase()
	if current := loadPoseCache(path).CelebrateUntil; current != deadline {
		t.Fatal("revalidar o catálogo estendeu o prazo da metamorfose")
	}
	if frame, _ := r.metamorphosisCanvas(time.Unix(deadline-1, 0)); frame == nil {
		t.Fatal("a pose pode ser usada quando chega dentro do prazo")
	}
	if frame, _ := r.metamorphosisCanvas(time.Unix(deadline, 0)); frame != nil {
		t.Fatal("a pose não deve aparecer depois que a metamorfose expira")
	}
}
