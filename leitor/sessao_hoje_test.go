package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const todayAccount = "c_0123456789abcdef"

func todayReader(t *testing.T, dir, account string) *reader {
	t.Helper()
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: account, Token: "teste", BookSecret: strings.Repeat("ab", 32)}
	path := filepath.Join(dir, "estado.json")
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	volume := &book{key: "livro", partialKey: strings.Repeat("12", 16)}
	key, err := integrationBookKey(volume.partialKey, device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	client.replaceEditionLinks(map[string]bool{key: true}, map[string]string{key: "ref"})
	return &reader{data: dir, book: volume, reading: true, labels: translations["pt"], integrationSync: client, session: localReadingSession{last: readSessionSummary(dir)}}
}

func readToday(r *reader, start time.Time, duration time.Duration) {
	r.trackReadingSession(start)
	for at := start.Add(time.Minute); at.Before(start.Add(duration)); at = at.Add(time.Minute) {
		r.trackReadingSession(at)
	}
	r.finishReadingSession(start.Add(duration))
}

func wantToday(t *testing.T, r *reader, now time.Time, want string) {
	t.Helper()
	got := ""
	for _, card := range r.bookRestCards(now) {
		if card.title == "Hoje" {
			got = card.value
		}
	}
	if got != want {
		t.Fatalf("Hoje em %v = %q, esperado %q", now, got, want)
	}
}

func TestHojeIntercalaLivroLocalEReinicio(t *testing.T) {
	dir := t.TempDir()
	r := todayReader(t, dir, todayAccount)
	start := time.Date(2026, 12, 24, 19, 0, 0, 0, time.UTC)
	readToday(r, start, 20*time.Minute)
	wantToday(t, r, start.Add(20*time.Minute), "20 min")
	linked := r.book
	r.book = &book{key: "local", partialKey: strings.Repeat("34", 16)}
	readToday(r, start.Add(20*time.Minute), 2*time.Minute)
	wantToday(t, r, start.Add(22*time.Minute), "")
	r.book = linked
	wantToday(t, r, start.Add(22*time.Minute), "20 min")
	readToday(r, start.Add(22*time.Minute), 5*time.Minute)
	end := start.Add(27 * time.Minute)
	wantToday(t, r, end, "25 min")
	r = todayReader(t, dir, todayAccount)
	wantToday(t, r, end, "25 min")
	if s, ok := r.sessionRest(end); !ok || s.TodaySecs != 1500 || s.Minutes != 5 {
		t.Fatalf("resumo do pet: %+v", s)
	}
}

func TestHojeSeparaContas(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	readToday(todayReader(t, dir, todayAccount), start, 2*time.Minute)
	other := todayReader(t, dir, "c_aaaaaaaaaaaaaaaa")
	wantToday(t, other, start.Add(3*time.Minute), "")
	readToday(other, start.Add(3*time.Minute), 4*time.Minute)
	wantToday(t, other, start.Add(7*time.Minute), "4 min")
	r := todayReader(t, dir, todayAccount)
	wantToday(t, r, start.Add(8*time.Minute), "2 min")
	readToday(r, start.Add(8*time.Minute), time.Minute)
	wantToday(t, r, start.Add(9*time.Minute), "3 min")
}

func TestHojeUsaDiaLocalDeInicio(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 12, 24, 23, 55, 0, 0, time.FixedZone("UTC-3", -3*3600))
	end := start.Add(10 * time.Minute)
	r := todayReader(t, dir, todayAccount)
	readToday(r, start, 10*time.Minute)
	r = todayReader(t, dir, todayAccount)
	wantToday(t, r, start, "10 min")
	wantToday(t, r, end, "")
	if s, ok := r.sessionRest(end); !ok || s.TodaySecs != 0 || s.Minutes != 10 {
		t.Fatalf("minutos do dia anterior no pet: %+v", s)
	}
	readToday(r, end, time.Minute)
	wantToday(t, r, end.Add(time.Minute), "1 min")
}

func TestHojeMigraSegundosLegadosUmaVez(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC)
	raw, err := json.Marshal(sessionSummary{Book: "anterior", Account: todayAccount, Ended: start, Minutes: 2, TodaySecs: 150})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, sessionFile), raw, 0600); err != nil {
		t.Fatal(err)
	}
	r := todayReader(t, dir, todayAccount)
	readToday(r, start, 90*time.Second)
	wantToday(t, r, start.Add(90*time.Second), "4 min")
	r = todayReader(t, dir, todayAccount)
	readToday(r, start.Add(2*time.Minute), time.Minute)
	wantToday(t, r, start.Add(3*time.Minute), "5 min")
}
