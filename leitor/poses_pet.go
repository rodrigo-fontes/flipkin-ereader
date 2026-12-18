package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const poseMaxBytes = 64 << 10
const poseCatalogLimit = 4 << 10

var petPoseNames = map[string]bool{
	"comer": true, "dormindo": true, "evoluir": true, "feliz": true,
	"ler": true, "parado": true, "triste": true,
}

type poseRetryState struct {
	mu    sync.Mutex
	key   poseRetryKey
	delay time.Duration
	until time.Time
}

type poseRetryKey struct {
	pairing, species string
	phase            int
}

func (retry *poseRetryState) wait(key poseRetryKey, now time.Time) bool {
	retry.mu.Lock()
	defer retry.mu.Unlock()
	return retry.key == key && now.Before(retry.until)
}

func (retry *poseRetryState) update(key poseRetryKey, now time.Time, failed bool) {
	retry.mu.Lock()
	defer retry.mu.Unlock()
	if !failed || retry.key != key {
		retry.key, retry.delay, retry.until = key, 0, time.Time{}
	}
	if failed {
		retry.delay = min(15*time.Minute, max(30*time.Second, 2*retry.delay))
		retry.until = now.Add(retry.delay)
	}
}

func poseNetworkFailure(ctx context.Context, status int, err error) bool {
	return ctx.Err() == nil && (status >= 500 || status == http.StatusTooManyRequests ||
		err != nil && !errors.Is(err, errDeviceToken) && !errors.Is(err, errUpdateReader))
}

type poseInfo struct {
	Name      string `json:"pose"`
	Version   string `json:"versao"`
	Available bool   `json:"disponivel"`
	Fallback  bool   `json:"fallback"`
	Bytes     int    `json:"bytes"`
}

type poseCatalog struct {
	Species string     `json:"especie"`
	Phase   *int       `json:"fase"`
	Version string     `json:"versao"`
	Poses   []poseInfo `json:"poses"`
}

type cachedPose struct {
	Version string `json:"versao"`
	PNG     []byte `json:"png"`
}

type poseCache struct {
	Species        string                `json:"especie"`
	Phase          int                   `json:"fase"`
	Version        string                `json:"versao"`
	Checked        time.Time             `json:"consulta"`
	CelebrateUntil int64                 `json:"celebrar_ate,omitempty"`
	Poses          map[string]cachedPose `json:"poses"`
}

func posePNG(raw []byte) image.Image {
	if len(raw) == 0 || len(raw) > poseMaxBytes {
		return nil
	}
	config, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width != 600 || config.Height != 460 {
		return nil
	}
	sprite, _ := png.Decode(bytes.NewReader(raw))
	return sprite
}

func poseCachePath(statePath string, device pairedDevice) string {
	return pairingCachePath(statePath, device, "poses")
}

func loadPoseCache(path string) poseCache {
	file, err := os.Open(path)
	if err != nil {
		return poseCache{}
	}
	defer file.Close()
	const limit = 650 << 10
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	var cache poseCache
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &cache) != nil ||
		!petVersion.MatchString(cache.Version) || len(cache.Poses) > len(petPoseNames) {
		return poseCache{}
	}
	for name, pose := range cache.Poses {
		if !petPoseNames[name] || !petVersion.MatchString(pose.Version) || len(pose.PNG) > poseMaxBytes {
			return poseCache{}
		}
	}
	return cache
}

func (sync *integrationSync) refreshPetPoses(ctx context.Context, pet devicePet) (result error) {
	if pet.Species == "" || pet.Phase == nil || *pet.Phase < 0 || *pet.Phase > 4 {
		return nil
	}
	path := poseCachePath(sync.statePath, sync.device)
	cache := loadPoseCache(path)
	samePet := cache.Species == pet.Species && cache.Phase == *pet.Phase
	now := time.Now()
	retry := sync.poseRetry
	key := poseRetryKey{path, pet.Species, *pet.Phase}
	if retry != nil && retry.wait(key, now) {
		return nil
	}
	networkFailure := false
	defer func() {
		if retry != nil && (networkFailure || result == nil) {
			retry.update(key, time.Now(), networkFailure)
		}
	}()
	headers := make(http.Header)
	if samePet && cache.Version != "" {
		if elapsed := now.Sub(cache.Checked); elapsed >= 0 && elapsed < time.Hour {
			return nil
		}
		headers.Set("If-None-Match", quotePoseVersion(cache.Version))
	}
	token := sync.device.Token
	status, response, raw, err := sync.api.readResponse(ctx, http.MethodGet, "pet/poses", token, nil, headers, poseCatalogLimit)
	networkFailure = poseNetworkFailure(ctx, status, err)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusNotFound:
		return nil // Servidores anteriores continuam entregando a arte de descanso clássica.
	case http.StatusNotModified:
		if samePet && cache.Version != "" && response.Get("ETag") == quotePoseVersion(cache.Version) {
			cache.Checked = now
			return sync.writePoseCache(path, cache)
		}
	}
	var catalog poseCatalog
	if status != http.StatusOK || json.Unmarshal(raw, &catalog) != nil || catalog.Species != pet.Species ||
		catalog.Phase == nil || *catalog.Phase != *pet.Phase ||
		!petVersion.MatchString(catalog.Version) || response.Get("ETag") != quotePoseVersion(catalog.Version) ||
		len(catalog.Poses) != len(petPoseNames) {
		return errors.New("catálogo de poses do pet inválido")
	}
	next := poseCache{Species: pet.Species, Phase: *pet.Phase, Version: catalog.Version, Checked: now, Poses: make(map[string]cachedPose)}
	seen := make(map[string]bool, len(petPoseNames))
	for _, pose := range catalog.Poses {
		if !petPoseNames[pose.Name] || seen[pose.Name] || !petVersion.MatchString(pose.Version) {
			return errors.New("pose do pet inválida")
		}
		seen[pose.Name] = true
		if !pose.Available || pose.Fallback {
			continue
		}
		if pose.Bytes <= 0 || pose.Bytes > poseMaxBytes {
			return errors.New("tamanho da pose do pet inválido")
		}
		if previous := cache.Poses[pose.Name]; samePet && previous.Version == pose.Version && len(previous.PNG) == pose.Bytes {
			next.Poses[pose.Name] = previous
			continue
		}
		route := "pet/poses/" + pose.Name + "/png"
		status, response, raw, err := sync.api.readResponse(ctx, http.MethodGet, route, token, nil, nil, poseMaxBytes)
		networkFailure = poseNetworkFailure(ctx, status, err)
		if err != nil {
			return err
		}
		if status != http.StatusOK || response.Get("Content-Type") != "image/png" ||
			response.Get("ETag") != quotePoseVersion(pose.Version) || len(raw) != pose.Bytes || posePNG(raw) == nil {
			return errors.New("PNG da pose do pet inválido")
		}
		next.Poses[pose.Name] = cachedPose{Version: pose.Version, PNG: raw}
	}
	return sync.writePoseCache(path, next)
}

func quotePoseVersion(version string) string { return `"` + version + `"` }

func (sync *integrationSync) writePoseCache(path string, cache poseCache) error {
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
	previous := loadPoseCache(path)
	cache.CelebrateUntil = 0
	if previous.Species == cache.Species {
		switch {
		case cache.Phase > previous.Phase:
			cache.CelebrateUntil = time.Now().Add(metamorphosisLifetime).Unix()
		case cache.Phase == previous.Phase:
			cache.CelebrateUntil = previous.CelebrateUntil
		}
	}
	return savePoseCache(dir, path, cache)
}

func savePoseCache(dir, path string, cache poseCache) error {
	return writeAtomic(dir, path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(cache)
	})
}

func (sync *integrationSync) cachedPetArt(pet *petPresentation, poses ...string) *image.Gray {
	if pet.Phase == nil {
		return nil
	}
	device, err := loadPairedDevice(sync.statePath)
	if err != nil || device.Token == "" {
		return nil
	}
	cache := loadPoseCache(poseCachePath(sync.statePath, device))
	if cache.Species != pet.Species || cache.Phase != *pet.Phase {
		return nil
	}
	for _, name := range poses {
		if sprite := posePNG(cache.Poses[name].PNG); sprite != nil {
			current, err := loadPairedDevice(sync.statePath)
			if err != nil || !current.samePairing(device) {
				return nil
			}
			canvas := blank()
			at := image.Pt((width-sprite.Bounds().Dx())/2, 250)
			draw.Draw(canvas, sprite.Bounds().Add(at), sprite, sprite.Bounds().Min, draw.Over)
			return canvas
		}
	}
	return nil
}
