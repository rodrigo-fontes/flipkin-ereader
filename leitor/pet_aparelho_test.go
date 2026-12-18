package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPetSyncKeepsLastValidArtAndClearsOnConfirmation(t *testing.T) {
	const first, second = "0123456789ab", "abcdef012345"
	makePNG := func(gray uint8) []byte {
		art := image.NewGray(image.Rect(0, 0, width, height))
		art.SetGray(0, 0, color.Gray{Y: gray})
		var buf bytes.Buffer
		if err := png.Encode(&buf, art); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	initial, changed := makePNG(75), makePNG(180)
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	mode, downloads := "", 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+device.Token || r.Header.Get("X-FK-Plugin") == "" {
			t.Error("cabeçalhos de integração ausentes")
		}
		reply := map[string]any{"hora_servidor": time.Now()}
		version, raw := first, initial
		if mode != "" && mode != "metadados" {
			version, raw = second, changed
		}
		switch r.URL.Path {
		case "/aparelho/verificar":
			reply["aparelho_id"] = device.DeviceID
		case "/vinculos/resumo":
			reply["lista"] = "igual"
		case "/pet":
			if r.Method != http.MethodGet || r.ContentLength != 0 {
				t.Error("GET /pet deve ser sem corpo")
			}
			if r.Header.Get("X-FK-Descanso") != "1" {
				t.Error("GET /pet deve solicitar as estatísticas da tela de descanso")
			}
			switch mode {
			case "erro":
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			case "sem_pet":
				reply["versao"], reply["sem_pet"], reply["png_bytes"] = "sem_pet", true, 0
			case "incompleto":
				reply["versao"], reply["sem_pet"] = "sem_pet", true
			default:
				reply["versao"], reply["png_bytes"] = version, len(raw)
				if mode == "metadados" {
					reply["descanso"] = map[string]any{
						"nome": "Pet de teste", "data": "2026-12-16", "saude": "bem",
						"total": map[string]int{"minutos": 45, "dias": 3},
					}
				}
			}
		case "/pet/png":
			downloads++
			if r.Method != http.MethodGet || r.ContentLength != 0 {
				t.Error("GET /pet/png deve ser sem corpo")
			}
			if mode != "" && r.Header.Get("If-None-Match") == "" {
				t.Error("download de outra versão deve enviar o ETag em cache")
			}
			if mode == "revogado" {
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]string{"erro": "token_invalido"})
				return
			}
			if mode == "corrompido" {
				raw = bytes.Clone(raw)
				raw[len(raw)-1] ^= 1
			}
			if mode == "corrida" {
				version = first
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("ETag", `"`+version+`"`)
			w.Write(raw)
			return
		default:
			t.Errorf("rota inesperada: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		json.NewEncoder(w).Encode(reply)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	sync, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	run := func(nextMode string) error {
		mode = nextMode
		_, err := sync.send(context.Background(), &shelf{})
		return err
	}
	check := func(want uint8) {
		t.Helper()
		canvas := sync.petCanvas()
		if canvas == nil || canvas.GrayAt(0, 0).Y != want {
			t.Fatalf("arte esperada: pixel %d", want)
		}
	}
	if err := run(""); err != nil {
		t.Fatal(err)
	}
	if err := run("metadados"); err != nil {
		t.Fatal(err)
	}
	cached, _ := loadPetCache(petCachePath(state, device))
	if cached.Presentation == nil || cached.Presentation.Total.Minutes == nil ||
		*cached.Presentation.Total.Minutes != 45 || downloads != 1 {
		t.Fatal("mudança de estatísticas deve atualizar o cache sem baixar o mesmo PNG")
	}
	for _, step := range []struct {
		mode  string
		pixel uint8
		count int
	}{{"", 75, 1}, {"", 75, 1}, {"erro", 75, 1}, {"incompleto", 75, 1}, {"corrompido", 75, 2}, {"corrida", 75, 3}, {"mudou", 180, 4}} {
		if err := run(step.mode); err != nil {
			t.Fatal(err)
		}
		check(step.pixel)
		if downloads != step.count {
			t.Fatalf("%q: %d downloads, esperava %d", step.mode, downloads, step.count)
		}
	}
	withClock := device
	offset := int64(42)
	withClock.deviceClock = deviceClock{BootID: "boot", Offset: &offset}
	if err := storePairedDevice(state, withClock); err != nil {
		t.Fatal(err)
	}
	check(180)
	other := device
	other.Token = "fkd_outro_pareamento"
	if err := storePairedDevice(state, other); err != nil {
		t.Fatal(err)
	}
	if sync.petCanvas() != nil {
		t.Fatal("arte visível para outro pareamento")
	}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	cache := petCachePath(state, device)
	if err := run("sem_pet"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cache); !errors.Is(err, os.ErrNotExist) || sync.petCanvas() != nil {
		t.Fatal("sem_pet confirmado deve apagar o cache")
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	standard := (&reader{style: style}).sleepCanvas()
	if got := (&reader{style: style, integrationSync: sync}).sleepCanvas(); !bytes.Equal(got.Pix, standard.Pix) {
		t.Fatal("descanso sem pet deve usar a tela padrão")
	}
	if err := run(""); err != nil {
		t.Fatal(err)
	}
	if err := run("revogado"); !errors.Is(err, errDeviceToken) {
		t.Fatalf("esperava revogação, recebeu %v", err)
	}
	if _, err := os.Stat(cache); !errors.Is(err, os.ErrNotExist) || sync.petCanvas() != nil {
		t.Fatal("revogação deve apagar o cache")
	}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	if err := run(""); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if err := run(""); err == nil {
		t.Fatal("sincronização offline deveria falhar")
	}
	r := reader{integrationSync: sync}
	if got := r.sleepCanvas().GrayAt(0, 0).Y; got != 75 {
		t.Fatalf("descanso offline mostra pixel %d", got)
	}
}

func TestRejectsInvalidPetPNGDimensionsFormatAndSize(t *testing.T) {
	for name, art := range map[string]image.Image{
		"dimensão": image.NewGray(image.Rect(0, 0, width-1, height)),
		"16 bits":  image.NewGray16(image.Rect(0, 0, width, height)),
		"RGB":      image.NewRGBA(image.Rect(0, 0, width, height)),
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := png.Encode(&buf, art); err != nil {
				t.Fatal(err)
			}
			if decodePetPNG(buf.Bytes()) != nil {
				t.Fatal("imagem fora do contrato aceita")
			}
		})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	if decodePetPNG(append(buf.Bytes(), make([]byte, petMaxBytes)...)) != nil {
		t.Fatal("PNG maior que 400 KiB aceito")
	}
}
