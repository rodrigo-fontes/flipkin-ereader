package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRevogacaoDuranteVinculo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "teste", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(&deviceAPI{}, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.queue.store("md5p:0123456789abcdef0123456789abcdef", 1500, time.Now()); err != nil {
		t.Fatal(err)
	}
	r := reader{integrationSync: client, bookLink: &bookLinkView{}, labels: translations["pt"]}
	if err := r.finishBookLink(context.Background(), bookLinkResult{device: device, err: errDeviceToken}, false); err != nil {
		t.Fatal(err)
	}
	saved, err := loadPairedDevice(path)
	if err != nil {
		t.Fatal(err)
	}
	if r.bookLink.notice != r.revokedMessage() || r.bookLinkActionAvailable(r.bookLink) || !saved.Revoked || saved.Token != "" || !r.needsPairing() {
		t.Errorf("aviso %q, novo pareamento disponível = %t, revogação persistida = %t", r.bookLink.notice, r.needsPairing(), saved.Revoked)
	}
	q, _, err := readOfflineQueue(accountQueuePath(filepath.Dir(path), device.Account, device.DeviceID), device.Account)
	if err != nil || len(q.Records) != 1 {
		t.Fatal("fila alterada", err)
	}

	// Uma resposta atrasada não invalida um novo pareamento, nem quando
	// a tela ainda usa o estado antigo e só o disco já mudou.
	fresh := device
	fresh.Token = "novo"
	if err := storePairedDevice(path, fresh); err != nil {
		t.Fatal(err)
	}
	for _, current := range []pairedDevice{device, fresh} {
		client.device = current
		if err := r.finishBookLink(context.Background(), bookLinkResult{device: device, err: errDeviceToken}, false); err != nil {
			t.Fatal(err)
		}
		saved, err = loadPairedDevice(path)
		if err != nil || !saved.samePairing(fresh) || !r.accountDevice().samePairing(fresh) || r.bookLink.notice == r.revokedMessage() {
			t.Fatal("resposta antiga afetou novo pareamento", err)
		}
	}
}
