package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"path/filepath"
	"time"
)

//go:embed recursos/fases-pet.json
var petPhaseNamesJSON []byte

var petPhaseNames = func() map[string][]map[string]string {
	var names map[string][]map[string]string
	_ = json.Unmarshal(petPhaseNamesJSON, &names)
	return names
}()

const metamorphosisLifetime = 24 * time.Hour

func (r *reader) metamorphosisCanvas(now time.Time) (*image.Gray, func()) {
	client := r.integrationSync
	if r.deviceOptions.restMode() != restPet || client == nil || r.style == nil {
		return nil, nil
	}
	if _, showBook := r.sleepBookPosition(); showBook && !r.sessionBookLinked() {
		return nil, nil
	}
	device, err := loadPairedDevice(client.statePath)
	if err != nil || device.Token == "" {
		return nil, nil
	}
	path := poseCachePath(client.statePath, device)
	cache := loadPoseCache(path)
	remaining := time.Unix(cache.CelebrateUntil, 0).Sub(now)
	if remaining <= 0 || remaining > metamorphosisLifetime {
		return nil, nil
	}
	pet, _ := loadPetCache(petCachePath(client.statePath, device))
	data := pet.Presentation
	if data == nil || data.Species != cache.Species || data.Phase == nil || *data.Phase != cache.Phase {
		return nil, nil
	}
	art := client.cachedPetArt(data, "evoluir", "feliz", "parado")
	if art == nil {
		return nil, nil
	}
	frame := blank()
	paintMarkAt(frame, r.style, image.Pt(width/2, 133), 448)
	headline := r.pairingText("METAMORFOSE!", "METAMORPHOSIS!", "¡METAMORFOSIS!")
	centeredText(frame, r.style.label, frame.Bounds(), headline, 370, ink)
	paintRestSprite(frame, art, petRestArt(art), image.Rect(132, 430, 1132, 1120))
	name := ""
	if phases := petPhaseNames[data.Species]; cache.Phase >= 0 && cache.Phase < len(phases) {
		name = phases[cache.Phase][r.language]
	}
	if name == "" {
		name = fmt.Sprintf(r.pairingText("Fase %d", "Stage %d", "Fase %d"), cache.Phase+1)
	}
	centeredText(frame, r.style.shelfHeading, frame.Bounds(),
		ellipsis(r.style.shelfHeading, name, right-margin), 1250, ink)
	if data.Name != name {
		centeredText(frame, r.style.detail, frame.Bounds(),
			ellipsis(r.style.detail, data.Name, right-margin), 1340, muted)
	}
	return frame, func() { client.acknowledgeMetamorphosis(device, cache) }
}

func (sync *integrationSync) acknowledgeMetamorphosis(device pairedDevice, shown poseCache) {
	dir := filepath.Dir(sync.statePath)
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || !current.samePairing(device) {
		return
	}
	path := poseCachePath(sync.statePath, device)
	cache := loadPoseCache(path)
	if cache.Species != shown.Species || cache.Phase != shown.Phase || cache.CelebrateUntil != shown.CelebrateUntil {
		return
	}
	cache.CelebrateUntil = 0
	_ = savePoseCache(dir, path, cache)
}
