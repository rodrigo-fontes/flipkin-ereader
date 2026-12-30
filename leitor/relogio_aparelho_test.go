package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRelogioPorInicializacao(t *testing.T) {
	local := time.Date(2026, 12, 18, 13, 30, 0, 0, time.UTC)
	var clock deviceClock
	if _, uncertain := clock.stamp(local, "boot"); !uncertain {
		t.Fatal("sem contato anterior, falta sinal de incerteza")
	}
	for _, delta := range []time.Duration{2 * time.Hour, -72 * time.Hour, 0} {
		server := local.Add(delta)
		if !clock.observe(server, local, "boot") {
			t.Fatal("medição perdida")
		}
		if got, uncertain := clock.stamp(local, "boot"); uncertain || !got.Equal(server) {
			t.Fatal("desvio incorreto")
		}
		if clock.observe(server.Add(2*time.Second), local, "boot") {
			t.Fatal("regravou estado dentro da tolerância")
		}
		if got, uncertain := clock.stamp(local, "outro"); !uncertain || !got.Equal(local) {
			t.Fatal("usou desvio de outro boot")
		}
		if got, uncertain := clock.stamp(time.Unix(0, 0), "boot"); !uncertain || got.Unix() != 0 {
			t.Fatal("corrigiu hora anterior a 2026")
		}
	}
	if !clock.observe(local.Add(3*time.Second), local, "boot") {
		t.Fatal("não atualizou desvio maior que 2 segundos")
	}
}

func TestRelogioCorrigidoComRtcAntesDe2026(t *testing.T) {
	// flipkin#2845: RTC em 1970, desvio de ~56 anos medido no mesmo boot — o carimbo sai corrigido.
	rtc := time.Date(1970, 1, 1, 0, 5, 0, 0, time.UTC)
	server := time.Date(2026, 12, 29, 14, 0, 0, 0, time.UTC)
	var clock deviceClock
	if !clock.observe(server, rtc, "boot") {
		t.Fatal("medição perdida")
	}
	got, uncertain := clock.stamp(rtc, "boot")
	if uncertain {
		t.Fatal("com Offset medido no mesmo boot, o carimbo não devia sair incerto")
	}
	if got.UTC().Year() != 2026 || !got.Equal(server) {
		t.Fatalf("carimbo corrigido incorreto: %v", got)
	}
	// Sem medição no mesmo boot, o RTC em 1970 continua incerto e sem correção.
	var empty deviceClock
	if got, uncertain := empty.stamp(rtc, "boot"); !uncertain || !got.Equal(rtc) {
		t.Fatal("sem desvio medido, devia seguir incerto com a hora local")
	}
	// Correção que ainda cai antes de 2026 segue incerta (RTC quebrado além do desvio medido).
	var small deviceClock
	near := time.Date(1970, 1, 1, 0, 5, 0, 0, time.UTC)
	if !small.observe(near.Add(2*time.Hour), near, "boot") {
		t.Fatal("medição perdida")
	}
	if got, uncertain := small.stamp(near, "boot"); !uncertain || !got.Equal(near) {
		t.Fatal("correção que não alcança 2026 devia seguir incerta")
	}
}

func TestRelogioCapturadoUmaVez(t *testing.T) {
	path := filepath.Join(t.TempDir(), "estado.json")
	client, err := newIntegrationSync(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	local := time.Date(2026, 12, 18, 13, 30, 0, 0, time.UTC)
	const key = "md5p:0123456789abcdef0123456789abcdef"
	if err := client.queue.store(key, 40, local); err != nil {
		t.Fatal(err)
	}
	boot := currentBootID()
	if boot == "" {
		boot = "outro-boot"
	}
	saveClockSample(path, local.Add(2*time.Hour), local, boot)
	state, err := loadPairedDevice(path)
	if err != nil || state.Offset == nil || *state.Offset != 7200 || state.BootID != boot {
		t.Fatal("desvio persistido incorretamente")
	}
	if err := client.queue.store(key, 41, local); err != nil {
		t.Fatal(err)
	}
	queue, _, err := readOfflineQueue(client.queue.filename, "")
	if err != nil || len(queue.Records) != 2 {
		t.Fatal("fila alterada")
	}
	for i, raw := range queue.Records {
		var record progressRecord
		if err := json.Unmarshal(raw, &record); err != nil {
			t.Fatal(err)
		}
		uncertainty := i == 0 || currentBootID() == ""
		want := local
		if !uncertainty {
			want = local.Add(2 * time.Hour)
		}
		if record.ClockUncertain != uncertainty || !record.Created.Equal(want) {
			t.Fatal("hora recriada ou incerteza perdida")
		}
	}
}

func TestRevogacaoRemotaMantemLeitura(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"erro": "token_invalido", "hora_servidor": time.Now().UTC()})
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	dir := t.TempDir()
	path := filepath.Join(dir, "estado.json")
	old := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(path, old); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(api, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.queue.store("md5p:0123456789abcdef0123456789abcdef", 4200, time.Now()); err != nil {
		t.Fatal(err)
	}
	position := filepath.Join(dir, "posicao.json")
	if err := os.WriteFile(position, []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	worker := *client
	_, err = worker.send(context.Background(), &shelf{})
	if !errors.Is(err, errDeviceToken) {
		t.Fatal("revogação não identificada")
	}
	r := reader{integrationSync: client, settings: settingsQuick, manualSyncBack: settingsQuick, labels: translations["pt"], position: position}
	if err := r.finishManualSync(context.Background(), manualSyncResult{client: &worker, err: err}, false); err != nil {
		t.Fatal(err)
	}
	if !r.needsPairing() || !r.accountDevice().Revoked || r.quickNotice() != r.revokedMessage() {
		t.Fatal("faltou aviso ou acesso ao pareamento")
	}
	queue, _, err := readOfflineQueue(client.queue.filename, old.Account)
	if err != nil || len(queue.Records) != 1 {
		t.Fatal("perdeu fila")
	}
	if raw, err := os.ReadFile(position); err != nil || string(raw) != "local" {
		t.Fatal("perdeu posição")
	}
	if err := r.installReaderPairing(pairingExchange{Status: "pareado", Account: old.Account, Token: "nova", BookSecret: old.BookSecret}); err != nil {
		t.Fatal(err)
	}
	if r.accountDevice().Revoked || r.needsPairing() {
		t.Fatal("aviso de revogação persistiu após parear")
	}
}

// A captura ocorre aos dois minutos de atividade e a verificação aos cinco.
// Não dependa de /proc do computador que executa os testes.
type progressClockCase struct {
	name, captureBoot, sendBoot string
}

func testProgressClocks(t *testing.T, prefix string, check func(*testing.T, progressClockCase)) {
	t.Helper()
	for _, c := range []progressClockCase{
		{"sem amostra", "", ""},
		{"reinício", "anterior", "atual"},
		{"mesmo boot", "atual", "atual"},
	} {
		t.Run(prefix+c.name, func(t *testing.T) {
			id, uptime := currentBootID, deviceUptime
			t.Cleanup(func() { currentBootID, deviceUptime = id, uptime })
			currentBootID = func() string { return c.captureBoot }
			deviceUptime = func() (time.Duration, bool) { return 2 * time.Minute, c.captureBoot != "" }
			check(t, c)
		})
	}
}

func (c progressClockCase) startSend() {
	currentBootID = func() string { return c.sendBoot }
	deviceUptime = func() (time.Duration, bool) { return 5 * time.Minute, c.sendBoot != "" }
}

func (c progressClockCase) resolves() bool {
	return c.captureBoot != "" && c.captureBoot == c.sendBoot
}

// Antes de /lote, /aparelho/verificar fornece a hora do servidor. Só a
// correção do relógio no mesmo boot pode mudar os bytes da fila original.
func (c progressClockCase) expectedQueue(t *testing.T, before []byte, server time.Time) []byte {
	t.Helper()
	if !c.resolves() {
		return before
	}
	var q offlineQueue
	var rec progressRecord
	if json.Unmarshal(before, &q) != nil || len(q.Records) != 1 || json.Unmarshal(q.Records[0], &rec) != nil ||
		!rec.ClockUncertain || len(q.ProgressBoots) != 1 || q.ProgressBoots[rec.ID] != (progressBoot{c.captureBoot, 2 * time.Minute}) {
		t.Fatal("esperava um progresso com hora incerta e a amostra da captura")
	}
	rec.Created, rec.ClockUncertain = server.Add(-3*time.Minute), false
	q.ProgressBoots = nil
	var err error
	q.Records[0], err = json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	return append(data, '\n')
}
