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
	withReport := device
	withReport.LastSyncReport = &accountSyncReport{Confirmed: 1}
	if err := storePairedDevice(state, withReport); err != nil {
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

func intPtr(v int) *int { return &v }

func TestPetDescansoSemanaFolgasEMetas(t *testing.T) {
	makePNG := func(gray uint8) []byte {
		art := image.NewGray(image.Rect(0, 0, width, height))
		art.SetGray(0, 0, color.Gray{Y: gray})
		var buf bytes.Buffer
		if err := png.Encode(&buf, art); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	pngBytes := makePNG(90)
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}

	type step struct {
		name    string
		desc    map[string]any
		noPet   bool
		wantNil bool
		check   func(*testing.T, *petPresentation)
	}
	week := []map[string]any{
		{"dia": "2026-12-10", "paginas": 12},
		{"dia": "2026-12-11", "paginas": 0},
		{"dia": "2026-12-12", "paginas": 5},
		{"dia": "2026-12-13", "paginas": 0},
		{"dia": "2026-12-14", "paginas": 20},
		{"dia": "2026-12-15", "paginas": 3},
		{"dia": "2026-12-16", "paginas": 2},
	}
	steps := []step{
		{
			name: "resposta completa",
			desc: map[string]any{
				"nome": "Pipo", "data": "2026-12-16", "saude": "bem",
				"hoje": 42, "sequencia": 5, "folgas": 2,
				"metas":  map[string]any{"dia": map[string]any{"valor": 30, "feito": 42}},
				"semana": week,
				"total":  map[string]int{"minutos": 45, "dias": 3},
			},
			check: func(t *testing.T, p *petPresentation) {
				if p.Today == nil || *p.Today != 42 {
					t.Fatalf("hoje: %#v", p.Today)
				}
				if p.Sequence == nil || *p.Sequence != 5 {
					t.Fatalf("sequencia: %#v", p.Sequence)
				}
				if p.TimeOff == nil || *p.TimeOff != 2 {
					t.Fatalf("folgas: %#v", p.TimeOff)
				}
				if p.Goals == nil || p.Goals.Day == nil || p.Goals.Day.Value == nil || *p.Goals.Day.Value != 30 || p.Goals.Day.Done == nil || *p.Goals.Day.Done != 42 {
					t.Fatalf("metas: %#v", p.Goals)
				}
				if len(p.Week) != 7 || p.Week[0].Day != "2026-12-10" || p.Week[6].Day != "2026-12-16" {
					t.Fatalf("semana: %#v", p.Week)
				}
				if p.Week[1].Pages == nil || *p.Week[1].Pages != 0 {
					t.Fatalf("zero confirmado na semana: %#v", p.Week[1].Pages)
				}
				if petWeekReadDays(p.Week) != 5 {
					t.Fatalf("dias lidos: %d", petWeekReadDays(p.Week))
				}
			},
		},
		{
			name: "sem semana",
			desc: map[string]any{
				"nome": "Pipo", "data": "2026-12-16", "saude": "bem",
				"hoje": 10, "sequencia": 3, "folgas": 1,
				"metas": map[string]any{"dia": map[string]any{"valor": 20, "feito": 10}},
				"total": map[string]int{"minutos": 10, "dias": 1},
			},
			check: func(t *testing.T, p *petPresentation) {
				if p.Week != nil {
					t.Fatalf("semana deveria estar ausente: %#v", p.Week)
				}
				if p.TimeOff == nil || *p.TimeOff != 1 {
					t.Fatalf("folgas: %#v", p.TimeOff)
				}
			},
		},
		{
			name: "sem folgas",
			desc: map[string]any{
				"nome": "Pipo", "data": "2026-12-16", "saude": "bem",
				"hoje": 10, "sequencia": 3,
				"metas":  map[string]any{"dia": map[string]any{"valor": 20, "feito": 10}},
				"semana": week,
				"total":  map[string]int{"minutos": 10, "dias": 1},
			},
			check: func(t *testing.T, p *petPresentation) {
				if p.TimeOff != nil {
					t.Fatalf("folgas deveria estar ausente: %#v", p.TimeOff)
				}
				if len(p.Week) != 7 {
					t.Fatalf("semana: %#v", p.Week)
				}
			},
		},
		{
			name: "folgas zero",
			desc: map[string]any{
				"nome": "Pipo", "data": "2026-12-16", "saude": "bem",
				"hoje": 0, "sequencia": 0, "folgas": 0,
				"metas":  map[string]any{"dia": map[string]any{"valor": 30, "feito": 0}},
				"semana": week,
				"total":  map[string]int{"minutos": 0, "dias": 0},
			},
			check: func(t *testing.T, p *petPresentation) {
				if p.TimeOff == nil || *p.TimeOff != 0 {
					t.Fatalf("folgas zero deve ser mantido: %#v", p.TimeOff)
				}
				if p.Today == nil || *p.Today != 0 {
					t.Fatalf("hoje zero deve ser mantido: %#v", p.Today)
				}
				if p.Sequence == nil || *p.Sequence != 0 {
					t.Fatalf("sequencia zero deve ser mantida: %#v", p.Sequence)
				}
			},
		},
		{
			name: "semana curta omitida",
			desc: map[string]any{
				"nome": "Pipo", "data": "2026-12-16", "hoje": 1, "folgas": 1,
				"semana": []map[string]any{{"dia": "2026-12-16", "paginas": 1}},
				"total":  map[string]int{"minutos": 1, "dias": 1},
			},
			check: func(t *testing.T, p *petPresentation) {
				if p.Week != nil {
					t.Fatalf("semana incompleta deveria ser omitida: %#v", p.Week)
				}
			},
		},
		{
			name: "semana fora de ordem omitida",
			desc: map[string]any{
				"nome": "Pipo", "data": "2026-12-16", "hoje": 1, "folgas": 1,
				"semana": []map[string]any{
					{"dia": "2026-12-11", "paginas": 1},
					{"dia": "2026-12-10", "paginas": 1},
					{"dia": "2026-12-12", "paginas": 1},
					{"dia": "2026-12-13", "paginas": 1},
					{"dia": "2026-12-14", "paginas": 1},
					{"dia": "2026-12-15", "paginas": 1},
					{"dia": "2026-12-16", "paginas": 1},
				},
				"total": map[string]int{"minutos": 1, "dias": 1},
			},
			check: func(t *testing.T, p *petPresentation) {
				if p.Week != nil {
					t.Fatalf("semana fora de ordem deveria ser omitida: %#v", p.Week)
				}
			},
		},
		{
			name: "semana com paginas negativas omitida",
			desc: map[string]any{
				"nome": "Pipo", "data": "2026-12-16", "hoje": 1, "folgas": 1,
				"semana": []map[string]any{
					{"dia": "2026-12-10", "paginas": 1},
					{"dia": "2026-12-11", "paginas": -1},
					{"dia": "2026-12-12", "paginas": 1},
					{"dia": "2026-12-13", "paginas": 1},
					{"dia": "2026-12-14", "paginas": 1},
					{"dia": "2026-12-15", "paginas": 1},
					{"dia": "2026-12-16", "paginas": 1},
				},
				"total": map[string]int{"minutos": 1, "dias": 1},
			},
			check: func(t *testing.T, p *petPresentation) {
				if p.Week != nil {
					t.Fatalf("semana com paginas negativas deveria ser omitida: %#v", p.Week)
				}
			},
		},
		{
			name: "metas dia vazio omitido",
			desc: map[string]any{
				"nome": "Pipo", "data": "2026-12-16", "hoje": 5,
				"metas":  map[string]any{"dia": map[string]any{}},
				"total":  map[string]int{"minutos": 1, "dias": 1},
			},
			check: func(t *testing.T, p *petPresentation) {
				if p.Goals != nil {
					t.Fatalf("metas.dia vazio deveria ser omitido: %#v", p.Goals)
				}
				if p.Today == nil || *p.Today != 5 {
					t.Fatalf("hoje deveria ser preservado: %#v", p.Today)
				}
			},
		},
		{
			name: "sem pet",
			desc: map[string]any{
				"data": "2026-12-16", "hoje": 3, "sequencia": 2, "folgas": 1,
				"metas":  map[string]any{"dia": map[string]any{"valor": 10, "feito": 3}},
				"semana": week,
				"total":  map[string]int{"minutos": 0, "dias": 0},
			},
			noPet:   true,
			wantNil: true, // cache de imagem limpo; não deve quebrar
		},
	}

	var currentDesc map[string]any
	noPet := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := map[string]any{"hora_servidor": time.Now()}
		switch r.URL.Path {
		case "/aparelho/verificar":
			reply["aparelho_id"] = device.DeviceID
		case "/vinculos/resumo":
			reply["lista"] = "igual"
		case "/pet":
			if noPet {
				reply["versao"], reply["sem_pet"], reply["png_bytes"] = "sem_pet", true, 0
				if currentDesc != nil {
					reply["descanso"] = currentDesc
				}
			} else {
				reply["versao"], reply["png_bytes"] = "0123456789ab", len(pngBytes)
				reply["descanso"] = currentDesc
			}
		case "/pet/png":
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("ETag", `"0123456789ab"`)
			w.Write(pngBytes)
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

	for _, tc := range steps {
		t.Run(tc.name, func(t *testing.T) {
			currentDesc = tc.desc
			noPet = tc.noPet
			if _, err := sync.send(context.Background(), &shelf{}); err != nil {
				t.Fatal(err)
			}
			cache, _ := loadPetCache(petCachePath(state, device))
			if tc.wantNil {
				if cache.Presentation != nil {
					t.Fatalf("não esperava apresentação em cache: %#v", cache.Presentation)
				}
				return
			}
			if cache.Presentation == nil {
				t.Fatal("apresentação ausente")
			}
			tc.check(t, cache.Presentation)
		})
	}
}

func TestPetDescansoCamposNovosNaoVazamEntrePareamentos(t *testing.T) {
	makePNG := func(gray uint8) []byte {
		art := image.NewGray(image.Rect(0, 0, width, height))
		art.SetGray(0, 0, color.Gray{Y: gray})
		var buf bytes.Buffer
		if err := png.Encode(&buf, art); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	pngBytes := makePNG(90)
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	desc := map[string]any{
		"nome": "Pipo", "data": "2026-12-16", "hoje": 9, "sequencia": 2, "folgas": 1,
		"semana": []map[string]any{
			{"dia": "2026-12-10", "paginas": 1},
			{"dia": "2026-12-11", "paginas": 1},
			{"dia": "2026-12-12", "paginas": 1},
			{"dia": "2026-12-13", "paginas": 1},
			{"dia": "2026-12-14", "paginas": 1},
			{"dia": "2026-12-15", "paginas": 1},
			{"dia": "2026-12-16", "paginas": 3},
		},
		"total": map[string]int{"minutos": 0, "dias": 0},
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := map[string]any{"hora_servidor": time.Now()}
		switch r.URL.Path {
		case "/aparelho/verificar":
			reply["aparelho_id"] = device.DeviceID
		case "/vinculos/resumo":
			reply["lista"] = "igual"
		case "/pet":
			reply["versao"], reply["png_bytes"] = "0123456789ab", len(pngBytes)
			reply["descanso"] = desc
		case "/pet/png":
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("ETag", `"0123456789ab"`)
			w.Write(pngBytes)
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
	if _, err := sync.send(context.Background(), &shelf{}); err != nil {
		t.Fatal(err)
	}
	cache, _ := loadPetCache(petCachePath(state, device))
	if cache.Presentation == nil || cache.Presentation.TimeOff == nil || len(cache.Presentation.Week) != 7 {
		t.Fatalf("cache esperado: %#v", cache.Presentation)
	}

	// Antes da troca: o descanso abre pelo caminho real (restPet/sleepCanvas).
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, language: "pt", labels: translations["pt"], integrationSync: sync, deviceOptions: deviceOptions{RestMode: restPet}}
	beforeCache, beforeCanvas, _ := sync.restPet("", false)
	if beforeCanvas == nil || beforeCache.Presentation == nil || beforeCache.Presentation.Name != "Pipo" || beforeCache.Presentation.TimeOff == nil {
		t.Fatalf("descanso deveria abrir com o cache do pareamento atual: %#v", beforeCache.Presentation)
	}
	beforeSleep := r.sleepCanvas()
	if beforeSleep == nil {
		t.Fatal("sleepCanvas ausente")
	}

	// Troca de pareamento: outro token/conta não deve ver cache anterior.
	other := device
	other.Token = "fkd_outro"
	other.Account = "c_9999999999abcdef"
	if err := storePairedDevice(state, other); err != nil {
		t.Fatal(err)
	}
	afterCache, afterCanvas, _ := sync.restPet("", false)
	if afterCanvas != nil || afterCache.Presentation != nil {
		name := ""
		if afterCache.Presentation != nil {
			name = afterCache.Presentation.Name
		}
		t.Fatalf("descanso do outro pareamento vazou dados antigos: canvas=%v nome=%q", afterCanvas != nil, name)
	}
	afterSleep := r.sleepCanvas()
	if afterSleep == nil {
		t.Fatal("sleepCanvas ausente após troca")
	}
	// O canvas pós-troca não pode ser o descanso pintado com os dados da conta anterior.
	leaked := r.paintPetRest(beforeCanvas, beforeCache.Presentation, "", false)
	if bytes.Equal(afterSleep.Pix, leaked.Pix) {
		t.Fatal("tela de descanso pós-troca reutilizou os dados da conta anterior")
	}
	// Sem cache para o novo pareamento, o descanso cai para a tela padrão.
	standard := r.standardSleepCanvas()
	if !bytes.Equal(afterSleep.Pix, standard.Pix) {
		t.Fatal("sem cache do novo pareamento, o descanso deveria usar a tela padrão")
	}
	if got, _ := loadPetCache(petCachePath(state, device)); got.Presentation == nil || got.Presentation.TimeOff == nil {
		t.Fatal("cache do pareamento original não deveria ser apagado pela troca")
	}
	// O pareamento original continua abrindo seu próprio descanso.
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	restored, restoredCanvas, _ := sync.restPet("", false)
	if restoredCanvas == nil || restored.Presentation == nil || restored.Presentation.Name != "Pipo" || restored.Presentation.TimeOff == nil {
		t.Fatalf("pareamento original deveria manter seu descanso: %#v", restored.Presentation)
	}
}

func TestPetDescansoBarraMetaSemOverflow(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	labels := petRestTranslations["pt"]
	maxInt := int(^uint(0) >> 1)
	data := &petPresentation{
		Today: &maxInt,
		Goals: &petGoals{Day: &petGoal{Value: &maxInt}},
	}
	canvas := image.NewGray(image.Rect(0, 0, width, height))
	for i := range canvas.Pix {
		canvas.Pix[i] = 0xff
	}
	paintPetAccountProgress(canvas, style, labels, data, 100)

	// Barra: left=96, right=1156, y=100 => barra (96,164)-(1156,178), interior (98,166)-(1154,176).
	// Meta 100% (hoje == meta) deve preencher a barra inteira.
	for _, x := range []int{100, 600, 1150} {
		if got := canvas.GrayAt(x, 170).Y; got != ink.Y {
			t.Fatalf("barra da meta 100%% deveria estar cheia em x=%d; pixel=%d", x, got)
		}
	}
}

func TestPetDescansoCacheAntigoSemCamposNovos(t *testing.T) {
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef"}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	// Cache antigo: sem semana/folgas/hoje/metas/sequencia.
	art := image.NewGray(image.Rect(0, 0, width, height))
	art.SetGray(0, 0, color.Gray{Y: 90})
	var buf bytes.Buffer
	if err := png.Encode(&buf, art); err != nil {
		t.Fatal(err)
	}
	old := petCache{Version: "0123456789ab", PNG: buf.Bytes(), Presentation: &petPresentation{
		Name: "Pipo", Date: "2026-12-16", Health: "bem",
		Total: petReadingStats{Minutes: intPtr(45), Days: intPtr(3)},
	}}
	if err := writeAtomic(filepath.Dir(state), petCachePath(state, device), func(file *os.File) error {
		return json.NewEncoder(file).Encode(old)
	}); err != nil {
		t.Fatal(err)
	}
	cache, art := loadPetCache(petCachePath(state, device))
	if art == nil || cache.Presentation == nil {
		t.Fatal("cache antigo deveria carregar")
	}
	if cache.Presentation.Week != nil || cache.Presentation.TimeOff != nil || cache.Presentation.Today != nil || cache.Presentation.Goals != nil || cache.Presentation.Sequence != nil {
		t.Fatalf("campos novos deveriam estar ausentes: %#v", cache.Presentation)
	}
	// Renderização antiga continua funcionando (sem dados novos).
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, language: "pt", labels: translations["pt"]}
	canvas := r.paintPetRest(art, cache.Presentation, "", false)
	if canvas == nil {
		t.Fatal("tela ausente")
	}
}
