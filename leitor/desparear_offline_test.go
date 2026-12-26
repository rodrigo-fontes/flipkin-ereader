package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDesparearSemRedeNoReader(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "teste", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.queue.store("md5p:0123456789abcdef0123456789abcdef", 1500, time.Now()); err != nil {
		t.Fatal(err)
	}
	queue, err := os.ReadFile(client.queue.filename)
	if err != nil {
		t.Fatal(err)
	}
	pos := filepath.Join(dir, "posicao.json")
	if err := os.WriteFile(pos, []byte("posição local"), 0600); err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, integrationSync: client, settings: settingsAutoSync, network: &deviceNetwork{}}
	ctx := context.Background()
	if err := r.touchAccount(ctx, accountDisconnect.Min); err != nil || r.settings != settingsDisconnectAccount {
		t.Fatal("desparear inacessível sem rede", err)
	}
	if cur, err := loadPairedDevice(path); err != nil || !cur.samePairing(device) {
		t.Fatal("despareou antes de confirmar", err)
	}
	r.updateRequired = true
	if err := r.touchAccountDisconnect(ctx, accountConfirm.Min); err != nil || !r.accountDevice().samePairing(device) {
		t.Fatal("ignorou atualização obrigatória", err)
	}
	r.updateRequired = false
	if err := r.touchAccountDisconnect(ctx, accountConfirm.Min); err != nil {
		t.Fatal(err)
	}
	cur, err := loadPairedDevice(path)
	if err != nil || cur.Token != "" || cur.BookSecret != "" || cur.Account != "" || cur.Revoked || cur.DeviceID != device.DeviceID || !r.needsPairing() {
		t.Fatal("estado local incorreto", err)
	}
	if r.settings != settingsAutoSync || !strings.Contains(r.settingsNotice, "app") || !strings.Contains(r.settingsNotice, "Revogue") {
		t.Fatalf("aviso inesperado %q", r.settingsNotice)
	}
	for file, want := range map[string][]byte{pos: []byte("posição local"), client.queue.filename: queue} {
		if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, want) {
			t.Fatal("perdeu dados locais", err)
		}
	}
}

func TestAvisosDesparearCabemNaTela(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"pt", "en", "es"} {
		r := reader{style: style, labels: translations[lang]}
		for _, msg := range []string{r.unpairWarning(), r.unpairedOfflineNotice()} {
			if lines := wrap(style.detail, msg, right-margin); len(lines) == 0 || len(lines) > 2 {
				t.Errorf("%s: aviso cortado em %d linhas", lang, len(lines))
			}
		}
	}
}

func TestCondicaoRetomadaDesparearNaoCorta(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"pt", "en", "es"} {
		r := reader{style: style, labels: translations[lang]}
		texto := r.unpairRetainedText()
		want := wrap(style.detail, texto, right-margin)
		got := clippedLinesMax(style.detail, texto, right-margin, 3)
		if len(got) != len(want) {
			t.Errorf("%s: condição de retomada cortada em %d de %d linhas", lang, len(got), len(want))
			continue
		}
		for i, line := range want {
			if got[i] != line.text {
				t.Errorf("%s: linha %d diverge: %q != %q", lang, i, got[i], line.text)
			}
		}
		if strings.HasSuffix(got[len(got)-1], "…") {
			t.Errorf("%s: condição de retomada termina em reticências", lang)
		}
	}

	legado := "Tus libros y tu posición de lectura se quedan en el FlipKin Reader. Para volver a sincronizar, empareja el dispositivo con la misma cuenta."
	linhas := clippedLinesMax(style.detail, legado, right-margin, 3)
	if len(linhas) != 3 || strings.HasSuffix(linhas[2], "…") {
		t.Fatalf("a área deve aceitar a condição em três linhas sem reticências: %v", linhas)
	}
}

func TestDesparearOfflineNaoRemovePareamentoNovoNemCancelado(t *testing.T) {
	path := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "teste", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result := client.disconnectWithNetwork(ctx, errWiFiNotConfirmed); result.localErr == nil {
		t.Fatal("ignorou cancelamento")
	}
	if cur, err := loadPairedDevice(path); err != nil || !cur.samePairing(device) {
		t.Fatal("cancelamento removeu pareamento", err)
	}
	device.Token = "novo"
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	if result := client.disconnectWithNetwork(context.Background(), errWiFiNotConfirmed); result.localErr == nil {
		t.Fatal("ignorou troca de pareamento")
	}
	if cur, err := loadPairedDevice(path); err != nil || !cur.samePairing(device) {
		t.Fatal("removeu pareamento novo", err)
	}
}
