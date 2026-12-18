package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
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
	if frame, _ := r.metamorphosisCanvas(); frame != nil {
		t.Fatal("primeira sincronização não representa mudança de fase")
	}
	cache.Phase, cache.Version = 2, "abcdef012345"
	savePhase()
	r.deviceOptions.RestMode = restDiscrete
	if frame, _ := r.metamorphosisCanvas(); frame != nil {
		t.Fatal("o modo Discreta não exibe a festa")
	}
	r.deviceOptions.RestMode = restPet
	frame, shown := r.metamorphosisCanvas()
	if frame == nil || shown == nil {
		t.Fatal("nova fase deve deixar a festa pendente")
	}
	shown()
	savePhase()
	if frame, _ := r.metamorphosisCanvas(); frame != nil {
		t.Fatal("revalidar a mesma fase não deve reexibir a festa")
	}
}
