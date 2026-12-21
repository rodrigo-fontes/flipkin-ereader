package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPetPosesCacheReusesPNGAndValidatesPairing(t *testing.T) {
	const version = "0123456789ab"
	phase := 1
	sprite := image.NewNRGBA(image.Rect(0, 0, 600, 460))
	sprite.SetNRGBA(20, 20, color.NRGBA{A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, sprite); err != nil {
		t.Fatal(err)
	}
	raw := encoded.Bytes()
	catalog := poseCatalog{Species: "sapo", Phase: &phase, Version: version}
	for name := range petPoseNames {
		pose := poseInfo{Name: name, Version: version}
		if name == "comer" {
			pose.Available, pose.Bytes = true, len(raw)
		}
		catalog.Poses = append(catalog.Poses, pose)
	}
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	state := filepath.Join(t.TempDir(), "estado.json")
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	var catalogs, downloads atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+device.Token {
			t.Error("rota de poses exige a credencial do aparelho")
		}
		w.Header().Set("ETag", quotePoseVersion(version))
		switch request.URL.Path {
		case "/pet/poses":
			catalogs.Add(1)
			if request.Header.Get("If-None-Match") == quotePoseVersion(version) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			json.NewEncoder(w).Encode(catalog)
		case "/pet/poses/comer/png":
			downloads.Add(1)
			w.Header().Set("Content-Type", "image/png")
			w.Write(raw)
		default:
			t.Errorf("rota imprevista: %s", request.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	client, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	pet := devicePet{Species: catalog.Species, Phase: catalog.Phase}
	path := poseCachePath(state, device)
	refresh := func() {
		t.Helper()
		if err := client.refreshPetPoses(context.Background(), pet); err != nil {
			t.Fatal(err)
		}
	}
	refresh()
	refresh()
	cache := loadPoseCache(path)
	if len(cache.Poses) != 1 || catalogs.Load() != 1 || downloads.Load() != 1 {
		t.Fatal("a janela de cache precisa evitar consultas e downloads repetidos")
	}
	cache.Checked = time.Now().Add(-2 * time.Hour)
	if err := client.writePoseCache(path, cache); err != nil {
		t.Fatal(err)
	}
	refresh()
	if catalogs.Load() != 2 || downloads.Load() != 1 {
		t.Fatal("depois de expirar, deve consultar o catálogo sem baixar a mesma pose")
	}
	presentation := &petPresentation{Species: pet.Species, Phase: pet.Phase}
	if client.cachedPetArt(presentation, "ler", "comer") == nil {
		t.Fatal("o quadro precisa reutilizar a arte local")
	}
	other := device
	other.Token, other.Account = "fkd_outro", "c_abcdef0123456789"
	if err := storePairedDevice(state, other); err != nil {
		t.Fatal(err)
	}
	if client.cachedPetArt(presentation, "comer") != nil {
		t.Fatal("o cache precisa respeitar a troca de conta")
	}
}

func TestPetPoseNetworkBackoffSurvivesSyncWorkerCopy(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(statePath, device); err != nil {
		t.Fatal(err)
	}
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	api.client = server.Client()
	client, err := newIntegrationSync(api, statePath)
	if err != nil {
		t.Fatal(err)
	}
	phase := 2
	pet := devicePet{Species: "sapo", Phase: &phase}
	worker := *client
	if err := worker.refreshPetPoses(context.Background(), pet); err == nil {
		t.Fatal("a primeira falha deve ser comunicada")
	}
	worker = *client
	if err := worker.refreshPetPoses(context.Background(), pet); err != nil || calls != 1 {
		t.Fatalf("outra cópia do sincronizador não respeitou o recuo: %d, %v", calls, err)
	}
	phase++
	if err := worker.refreshPetPoses(context.Background(), pet); err == nil || calls != 2 {
		t.Fatalf("uma nova fase deve poder tentar imediatamente: %d, %v", calls, err)
	}
}
