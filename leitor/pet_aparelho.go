package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

const petMaxBytes = 400 * 1024

var petVersion = regexp.MustCompile(`^[0-9a-f]{12}$`)

type devicePet struct {
	Version string `json:"versao"`
	NoPet   bool   `json:"sem_pet"`
	Bytes   *int   `json:"png_bytes"`
}

type petCache struct {
	Version string `json:"versao"`
	PNG     []byte `json:"png"`
}

// A conta e a credencial distinguem pareamentos sucessivos do mesmo aparelho.
func petCachePath(statePath string, device pairedDevice) string {
	key := sha256.Sum256([]byte(device.DeviceID + "\x00" + device.Account + "\x00" + device.Token))
	return filepath.Join(filepath.Dir(statePath), fmt.Sprintf("pet-%x.json", key))
}

func loadPetCache(path string) (petCache, *image.Gray) {
	file, err := os.Open(path)
	if err != nil {
		return petCache{}, nil
	}
	defer file.Close()
	const limit = (petMaxBytes+2)/3*4 + 256
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	var cache petCache
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &cache) != nil || !petVersion.MatchString(cache.Version) {
		return petCache{}, nil
	}
	canvas := decodePetPNG(cache.PNG)
	if canvas == nil {
		return petCache{}, nil
	}
	return cache, canvas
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

func removePetCache(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (sync *integrationSync) refreshPet(ctx context.Context) error {
	var pet devicePet
	token := sync.device.Token
	if err := sync.api.request(ctx, http.MethodGet, "pet", token, nil, &pet); err != nil {
		return err
	}
	path := petCachePath(sync.statePath, sync.device)
	if pet.Bytes == nil {
		return errors.New("resposta do pet sem tamanho do PNG")
	}
	if pet.NoPet && pet.Version == "sem_pet" && *pet.Bytes == 0 {
		return sync.updatePetCache(path, petCache{})
	}
	if pet.NoPet || !petVersion.MatchString(pet.Version) || *pet.Bytes <= 0 || *pet.Bytes > petMaxBytes {
		return errors.New("metadados do pet inválidos")
	}
	cached, _ := loadPetCache(path)
	if cached.Version == pet.Version {
		return nil
	}
	headers := make(http.Header)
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
	return sync.updatePetCache(path, petCache{Version: pet.Version, PNG: raw})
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
	if current != sync.device {
		return errDeviceToken
	}
	if cache.Version == "" {
		return removePetCache(path)
	}
	return writeAtomic(dir, path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(cache)
	})
}

func (sync *integrationSync) petCanvas() *image.Gray {
	device, err := loadPairedDevice(sync.statePath)
	if err != nil || device.Token == "" || !deviceAccount.MatchString(device.Account) {
		return nil
	}
	_, canvas := loadPetCache(petCachePath(sync.statePath, device))
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || current != device {
		return nil
	}
	return canvas
}
