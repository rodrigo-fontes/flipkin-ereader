package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCancelUnpairKeepsPendingCompletion(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{
		DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef",
		BookSecret: strings.Repeat("ab", 32),
	}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, integrationSync: client, settings: settingsDisconnectAccount}
	if r.unsentCompletionWarning(device) != "" {
		t.Fatal("o aviso exige um término pendente")
	}
	if err := client.queueCompletion(&book{key: "livro", partialKey: strings.Repeat("cd", 16)}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if warning := r.unsentCompletionWarning(device); !strings.Contains(warning, "Cancele para sincronizar primeiro") {
		t.Fatal("o aviso precisa indicar como sincronizar antes de desparear")
	}
	if err := r.touchAccountDisconnect(context.Background(), accountCancel.Min); err != nil || r.settings != settingsAutoSync {
		t.Fatalf("cancelar deve voltar à conta: %v", err)
	}
	pending, err := loadPendingCompletions(completionQueuePath(path, device))
	if err != nil || len(pending) != 1 {
		t.Fatalf("cancelar descartou o término pendente: %v", err)
	}
	if current, err := loadPairedDevice(path); err != nil || !current.samePairing(device) {
		t.Fatalf("cancelar alterou o pareamento: %v", err)
	}
}
