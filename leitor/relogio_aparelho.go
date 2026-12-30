package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// O desvio só tem significado durante a inicialização em que foi medido.
type deviceClock struct {
	BootID     string    `json:"boot_id,omitempty"`
	Offset     *int64    `json:"desvio_s,omitempty"`
	ServerBoot time.Time `json:"inicio_boot_servidor,omitzero"`
}

var currentBootID = sync.OnceValue(func() string {
	raw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
})

var deviceUptime = func() (time.Duration, bool) {
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, false
	}
	field, _, _ := strings.Cut(string(raw), " ")
	seconds, err := strconv.ParseFloat(field, 64)
	if err != nil || !(seconds >= 0 && seconds < float64((365*24*time.Hour)/time.Second)) {
		return 0, false
	}
	return time.Duration(seconds * float64(time.Second)), true
}

func (clock *deviceClock) observe(server, received time.Time, boot string) bool {
	if boot == "" || server.IsZero() || received.IsZero() {
		return false
	}
	seconds := int64(server.Sub(received).Round(time.Second) / time.Second)
	uptime, hasUptime := deviceUptime()
	if clock.BootID == boot && clock.Offset != nil && *clock.Offset >= seconds-2 && *clock.Offset <= seconds+2 && (!hasUptime || !clock.ServerBoot.IsZero()) {
		return false
	}
	clock.BootID, clock.Offset, clock.ServerBoot = boot, &seconds, time.Time{}
	if hasUptime {
		clock.ServerBoot = server.UTC().Add(-uptime)
	}
	if seconds > 300 || seconds < -300 {
		log.Printf("desvio_s=%d", seconds)
	}
	return true
}

func (clock deviceClock) stamp(local time.Time, boot string) (time.Time, bool) {
	if boot == "" || clock.BootID != boot || clock.Offset == nil {
		return local, true
	}
	// flipkin#2845: o ano é conferido depois de aplicar o Offset. Com o desvio medido no mesmo boot,
	// um RTC antes de 2026 (bateria zerada) sai corrigido; sem correção válida o carimbo segue incerto.
	corrected := local.Add(time.Duration(*clock.Offset) * time.Second)
	if corrected.UTC().Year() < 2026 {
		return local, true
	}
	return corrected, false
}

// Uma falha ao salvar o desvio não deve transformar um lote aceito em erro.
func saveClockSample(path string, server, received time.Time, boot string) {
	if path == "" || boot == "" {
		return
	}
	unlock, err := lockOfflineQueue(filepath.Dir(path))
	if err != nil {
		return
	}
	defer unlock()
	current, err := loadPairedDevice(path)
	if err == nil && current.observe(server, received, boot) {
		if err := storePairedDevice(path, current); err != nil {
			log.Print("falha ao salvar o desvio de relógio")
		}
	}
}

// Privado da fila. O lote continua a conter apenas criado_em e a marca de incerteza.
type progressBoot struct {
	ID      string        `json:"boot_id"`
	Elapsed time.Duration `json:"desde_boot"`
}

func captureBoot() *progressBoot {
	id := currentBootID()
	if id == "" {
		return nil
	}
	elapsed, ok := deviceUptime()
	if !ok || elapsed < 0 {
		return nil
	}
	return &progressBoot{id, elapsed}
}

// A verificação do aparelho atualiza o relógio antes de vincular a fila.
// Grave a hora resolvida junto do registro para que tentativas futuras
// mantenham a mesma data, inclusive após reiniciar.
func (q *offlineQueue) resolveProgressClock(clock deviceClock) error {
	if len(q.ProgressBoots) == 0 || clock.BootID == "" || clock.BootID != currentBootID() || clock.ServerBoot.IsZero() {
		return nil
	}
	now, ok := deviceUptime()
	if !ok {
		return nil
	}
	for i, raw := range q.Records {
		var record progressRecord
		if err := json.Unmarshal(raw, &record); err != nil {
			return err
		}
		sample, found := q.ProgressBoots[record.ID]
		if !found || record.Type != "progresso" || !record.ClockUncertain || sample.ID != clock.BootID || sample.Elapsed < 0 || sample.Elapsed > now {
			continue
		}
		record.Created = clock.ServerBoot.Add(sample.Elapsed).UTC().Truncate(time.Millisecond)
		record.ClockUncertain = false
		data, err := json.Marshal(record)
		if err != nil {
			return err
		}
		q.Records[i] = data
		delete(q.ProgressBoots, record.ID)
	}
	return nil
}
