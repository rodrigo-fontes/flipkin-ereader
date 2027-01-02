package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"time"
)

const petMaxBytes = 400 * 1024

var petVersion = regexp.MustCompile(`^[0-9a-f]{12}$`)

type devicePet struct {
	Species      string           `json:"especie"`
	Phase        *int             `json:"fase"`
	Version      string           `json:"versao"`
	NoPet        bool             `json:"sem_pet"`
	Bytes        *int             `json:"png_bytes"`
	Name         string           `json:"nome"`
	StateDate    string           `json:"data_estado"`
	Presentation *petPresentation `json:"descanso"`
}

type petCache struct {
	Version      string           `json:"versao"`
	PNG          []byte           `json:"png"`
	Presentation *petPresentation `json:"descanso,omitempty"`
}

type petReadingStats struct {
	Minutes *int `json:"minutos"`
	Days    *int `json:"dias"`
}

type petGoal struct {
	Value *int `json:"valor"`
	Done  *int `json:"feito"`
}

type petGoals struct {
	Day *petGoal `json:"dia"`
}

type petDayPages struct {
	Day   string `json:"dia"`
	Pages *int   `json:"paginas"`
}

type petPresentation struct {
	Species  string          `json:"especie,omitempty"`
	Phase    *int            `json:"fase,omitempty"`
	Name     string          `json:"nome"`
	Date     string          `json:"data"`
	Health   string          `json:"saude"`
	Progress *int            `json:"progresso_bp"`
	Today    *int            `json:"hoje,omitempty"`
	Sequence *int            `json:"sequencia,omitempty"`
	Goals    *petGoals       `json:"metas,omitempty"`
	Week     []petDayPages   `json:"semana,omitempty"`
	TimeOff  *int            `json:"folgas,omitempty"`
	Total    petReadingStats `json:"total"`
	BookKey  string          `json:"chave_livro"`
	Book     petReadingStats `json:"livro"`
}

// A conta e a credencial distinguem pareamentos sucessivos do mesmo aparelho.
func petCachePath(statePath string, device pairedDevice) string {
	return pairingCachePath(statePath, device, "pet")
}

func readPetCache(path string) petCache {
	file, err := os.Open(path)
	if err != nil {
		return petCache{}
	}
	defer file.Close()
	const limit = (petMaxBytes+2)/3*4 + 4096
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	var cache petCache
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &cache) != nil || !petVersion.MatchString(cache.Version) {
		return petCache{}
	}
	return cache
}

func loadPetCache(path string) (petCache, *image.Gray) {
	cache := readPetCache(path)
	canvas := decodePetPNG(cache.PNG)
	if canvas == nil {
		return petCache{}, nil
	}
	return cache, canvas
}

type preparedRestPet struct {
	path   string
	file   os.FileInfo
	cache  petCache
	canvas *image.Gray
}

func (p *preparedRestPet) current(path string, file os.FileInfo) bool {
	return p != nil && p.path == path && file != nil && os.SameFile(p.file, file) &&
		p.file.Size() == file.Size() && p.file.ModTime().Equal(file.ModTime())
}

func loadPreparedRestPet(statePath string, previous *preparedRestPet) *preparedRestPet {
	device, err := loadPairedDevice(statePath)
	if err != nil || device.Token == "" {
		return nil
	}
	path := petCachePath(statePath, device)
	file, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if previous.current(path, file) {
		return previous
	}
	cache, canvas := loadPetCache(path)
	cache.PNG = nil
	current, err := os.Stat(path)
	if err != nil || !os.SameFile(file, current) {
		return nil
	}
	return &preparedRestPet{path: path, file: current, cache: cache, canvas: canvas}
}

func decodePetPNG(raw []byte) *image.Gray {
	const signature = "\x89PNG\r\n\x1a\n"
	if len(raw) < 33 || len(raw) > petMaxBytes || string(raw[:8]) != signature ||
		binary.BigEndian.Uint32(raw[8:12]) != 13 || string(raw[12:16]) != "IHDR" ||
		binary.BigEndian.Uint32(raw[16:20]) != width || binary.BigEndian.Uint32(raw[20:24]) != height ||
		raw[24] != 8 || raw[25] != 0 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	gray, _ := img.(*image.Gray)
	return gray
}

func removePairingCache(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func validPetDay(day string) (time.Time, bool) {
	date, err := time.Parse(time.DateOnly, day)
	if err != nil || date.Format(time.DateOnly) != day {
		return time.Time{}, false
	}
	return date, true
}

func normalizePetPresentation(data *petPresentation) {
	if data == nil {
		return
	}
	if data.Today != nil && *data.Today < 0 {
		data.Today = nil
	}
	if data.Sequence != nil && *data.Sequence < 0 {
		data.Sequence = nil
	}
	if data.TimeOff != nil && (*data.TimeOff < 0 || *data.TimeOff > 3) {
		data.TimeOff = nil
	}
	if data.Goals != nil {
		if data.Goals.Day != nil {
			if data.Goals.Day.Value == nil || *data.Goals.Day.Value < 0 {
				data.Goals.Day = nil
			} else {
				if data.Goals.Day.Done != nil && *data.Goals.Day.Done < 0 {
					data.Goals.Day.Done = nil
				}
				// Sem "feito" e sem "hoje" não há valor confirmado para exibir.
				if data.Goals.Day.Done == nil && data.Today == nil {
					// mantém a meta (valor) mas sem número fabricado; render usará só meta.
				}
			}
		}
		if data.Goals.Day == nil {
			data.Goals = nil
		}
	}
	data.Week = normalizePetWeek(data.Date, data.Week)
}

func normalizePetWeek(date string, week []petDayPages) []petDayPages {
	if len(week) != 7 {
		return nil
	}
	end, ok := validPetDay(date)
	if !ok {
		return nil
	}
	start := end.AddDate(0, 0, -6)
	out := make([]petDayPages, 0, 7)
	for i, item := range week {
		day, ok := validPetDay(item.Day)
		if !ok || day.Format(time.DateOnly) != item.Day {
			return nil
		}
		want := start.AddDate(0, 0, i)
		if !day.Equal(want) {
			return nil
		}
		if item.Pages == nil || *item.Pages < 0 {
			return nil
		}
		pages := *item.Pages
		out = append(out, petDayPages{Day: item.Day, Pages: &pages})
	}
	return out
}

func petBookKey(path, secret string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	partial, err := legacyBookKey(file, info.Size())
	if err != nil {
		return ""
	}
	key, _ := integrationBookKey(partial, secret)
	return key
}

func (sync *integrationSync) refreshPet(ctx context.Context, shelf *shelf) error {
	var pet devicePet
	token := sync.device.Token
	headers := make(http.Header)
	headers.Set("X-FK-Descanso", "1")
	if shelf.selected >= 0 && shelf.selected < len(shelf.books) {
		headers.Set("X-FK-Livro", petBookKey(shelf.books[shelf.selected].path, sync.device.BookSecret))
	}
	if err := sync.api.requestWithHeaders(ctx, http.MethodGet, "pet", token, nil, headers, &pet); err != nil {
		return err
	}
	path := petCachePath(sync.statePath, sync.device)
	if pet.Bytes == nil {
		return errors.New("resposta do pet sem tamanho do PNG")
	}
	if pet.NoPet && pet.Version == "sem_pet" && *pet.Bytes == 0 {
		return errors.Join(sync.updatePetCache(path, petCache{}), sync.writePoseCache(poseCachePath(sync.statePath, sync.device), poseCache{}))
	}
	if pet.NoPet || !petVersion.MatchString(pet.Version) || *pet.Bytes <= 0 || *pet.Bytes > petMaxBytes {
		return errors.New("metadados do pet inválidos")
	}
	if pet.Presentation == nil && pet.StateDate != "" {
		pet.Presentation = &petPresentation{Name: pet.Name, Date: pet.StateDate}
	}
	if data := pet.Presentation; data != nil {
		data.Species = cleanLinkText(pet.Species, 28)
		data.Phase = pet.Phase
		data.Name = cleanLinkText(data.Name, 40)
		data.Date = cleanLinkText(data.Date, 10)
		data.Health = cleanLinkText(data.Health, 20)
		if data.BookKey == "" || data.BookKey != headers.Get("X-FK-Livro") {
			data.BookKey = ""
			data.Book = petReadingStats{}
		}
		normalizePetPresentation(data)
	}
	cached, _ := loadPetCache(path)
	if cached.Version == pet.Version {
		if reflect.DeepEqual(cached.Presentation, pet.Presentation) {
			return sync.refreshPetPoses(ctx, pet)
		}
		cached.Presentation = pet.Presentation
		if err := sync.updatePetCache(path, cached); err != nil {
			return err
		}
		return sync.refreshPetPoses(ctx, pet)
	}
	headers = make(http.Header)
	if cached.Version != "" {
		headers.Set("If-None-Match", `"`+cached.Version+`"`)
	}
	status, headers, raw, err := sync.api.readResponse(ctx, http.MethodGet, "pet/png", token, nil, headers, petMaxBytes)
	if err != nil {
		return err
	}
	// Se o estado mudar entre as duas chamadas, mantenha a versão anterior
	// até a próxima sincronização confirmar os metadados e o PNG.
	if status != http.StatusOK || headers.Get("Content-Type") != "image/png" ||
		headers.Get("ETag") != `"`+pet.Version+`"` || len(raw) != *pet.Bytes || decodePetPNG(raw) == nil {
		return errors.New("PNG do pet inválido ou indisponível")
	}
	if err := sync.updatePetCache(path, petCache{Version: pet.Version, PNG: raw, Presentation: pet.Presentation}); err != nil {
		return err
	}
	return sync.refreshPetPoses(ctx, pet)
}

func (sync *integrationSync) updatePetCache(path string, cache petCache) error {
	dir := filepath.Dir(sync.statePath)
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return err
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil {
		return err
	}
	if !current.samePairing(sync.device) {
		return errDeviceStateChanged
	}
	if cache.Version == "" {
		return removePairingCache(path)
	}
	return writeAtomic(dir, path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(cache)
	})
}

func (sync *integrationSync) petCanvas() *image.Gray {
	_, canvas, _ := sync.restPet("", false)
	return canvas
}

func (sync *integrationSync) restPet(path string, reading bool) (petCache, *image.Gray, string) {
	device, err := loadPairedDevice(sync.statePath)
	if err != nil || device.Token == "" || !deviceAccount.MatchString(device.Account) {
		return petCache{}, nil, ""
	}
	pathCache := petCachePath(sync.statePath, device)
	var cache petCache
	var canvas *image.Gray
	if prepared := sync.preparedPet; prepared != nil {
		if current, err := os.Stat(pathCache); err == nil && prepared.current(pathCache, current) {
			cache, canvas = prepared.cache, prepared.canvas
		}
	}
	if canvas == nil {
		cache, canvas = loadPetCache(pathCache)
	}
	key := ""
	if reading && cache.Presentation != nil && cache.Presentation.BookKey != "" {
		key = petBookKey(path, device.BookSecret)
	}
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || !current.samePairing(device) {
		return petCache{}, nil, ""
	}
	return cache, canvas, key
}
