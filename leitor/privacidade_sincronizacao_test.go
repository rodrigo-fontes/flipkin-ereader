package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testAutoSyncPairing(account, id, token string) pairedDevice {
	return pairedDevice{
		DeviceID:   id,
		Account:    account,
		Token:      token,
		BookSecret: strings.Repeat("a", 64),
	}
}

func newTestAutoSyncReader(t *testing.T, data, state string, device pairedDevice) *reader {
	t.Helper()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	prefs := loadReaderPreferences(data)
	r := &reader{
		data:            data,
		style:           style,
		labels:          translations["pt"],
		panel:           &testDisplay{},
		settings:        settingsAutoSync,
		integrationSync: client,
		autoSync:        prefs.AutoSync,
		network:         &deviceNetwork{state: [2]int{1, 1}, connected: 1},
	}
	r.syncAutoSyncState()
	return r
}

func accountSwitchShowsEnabled(t *testing.T, r *reader) bool {
	t.Helper()
	actual := r.accountCanvas(image.Rectangle{})
	expectedOn := blank()
	paintSettingsSwitch(expectedOn, r.style, accountAuto, "Envio automático", iconSync, true, true, image.Rectangle{})
	expectedOff := blank()
	paintSettingsSwitch(expectedOff, r.style, accountAuto, "Envio automático", iconSync, false, true, image.Rectangle{})

	subActual := actual.SubImage(accountAuto).(*image.Gray)
	onMatch := equalSubImage(subActual, expectedOn.SubImage(accountAuto).(*image.Gray))
	offMatch := equalSubImage(subActual, expectedOff.SubImage(accountAuto).(*image.Gray))
	if onMatch == offMatch {
		t.Fatalf("chave visual em estado ambíguo: ligada=%t desligada=%t", onMatch, offMatch)
	}
	return onMatch
}

func equalSubImage(a, b *image.Gray) bool {
	if a.Rect != b.Rect {
		return false
	}
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		offA := a.PixOffset(a.Rect.Min.X, y)
		offB := b.PixOffset(b.Rect.Min.X, y)
		w := a.Rect.Dx()
		if !bytes.Equal(a.Pix[offA:offA+w], b.Pix[offB:offB+w]) {
			return false
		}
	}
	return true
}

func TestAutoSyncAtivacaoPersistenciaETrocaDeConta(t *testing.T) {
	data := t.TempDir()
	state := filepath.Join(data, "integracao", "estado.json")
	accountA := testAutoSyncPairing("c_1111111111111111", "ACDEFGHJK7", "fkd_token_a")
	accountB := testAutoSyncPairing("c_2222222222222222", "ACDEFGHJK7", "fkd_token_b")

	// 1. Ativar AutoSync com conta A pareada entra em vigor imediatamente e grava vínculo.
	r := newTestAutoSyncReader(t, data, state, accountA)
	if r.autoSyncAuthorized() || accountSwitchShowsEnabled(t, r) {
		t.Fatal("AutoSync deveria iniciar desligado")
	}
	if err := r.touchAccount(context.Background(), accountAuto.Min); err != nil {
		t.Fatal(err)
	}
	prefs := loadReaderPreferences(data)
	if !r.autoSync || !r.autoSyncAuthorized() || !prefs.AutoSync ||
		prefs.AutoSyncAccount != accountA.Account || prefs.AutoSyncDevice != accountA.DeviceID {
		t.Fatalf("ativação com conta A não entrou em vigor: autoSync=%t autorizado=%t prefs=%+v",
			r.autoSync, r.autoSyncAuthorized(), prefs)
	}
	if !accountSwitchShowsEnabled(t, r) {
		t.Fatal("a chave deveria aparecer ligada na tela Conta FlipKin após ativação válida")
	}

	// Reabrir com mesmo pareamento mantém ligado e autorizado.
	reopenedA := newTestAutoSyncReader(t, data, state, accountA)
	if !reopenedA.autoSync || !reopenedA.autoSyncAuthorized() || !accountSwitchShowsEnabled(t, reopenedA) {
		t.Fatal("AutoSync válido da conta A deveria sobreviver à reabertura")
	}

	// 2. Troca para conta B (mesmo com preferência antiga em disco antes de limpar, p.ex. migração/troca externa):
	// fica inativo, exibido como desligado, e 1 único toque de B ativa para B.
	if err := saveReaderPreferences(data, readerPreferences{
		AutoSync:        true,
		AutoSyncAccount: accountA.Account,
		AutoSyncDevice:  accountA.DeviceID,
		Reading:         defaultReaderProfile,
	}); err != nil {
		t.Fatal(err)
	}
	reopenedB := newTestAutoSyncReader(t, data, state, accountB)
	if reopenedB.autoSync || reopenedB.autoSyncAuthorized() {
		t.Fatal("preferência da conta A não pode ficar ativa com conta B pareada")
	}
	if accountSwitchShowsEnabled(t, reopenedB) {
		t.Fatal("interface não pode exibir Envio automático ligado para a conta B")
	}
	if err := reopenedB.touchAccount(context.Background(), accountAuto.Min); err != nil {
		t.Fatal(err)
	}
	prefsB := loadReaderPreferences(data)
	if !reopenedB.autoSync || !reopenedB.autoSyncAuthorized() ||
		prefsB.AutoSyncAccount != accountB.Account || prefsB.AutoSyncDevice != accountB.DeviceID ||
		!accountSwitchShowsEnabled(t, reopenedB) {
		t.Fatalf("primeiro toque da conta B deveria ativar para B: autoSync=%t autorizado=%t prefs=%+v",
			reopenedB.autoSync, reopenedB.autoSyncAuthorized(), prefsB)
	}

	// Outro aparelho_id bloqueia o vínculo anterior.
	otherDeviceB := testAutoSyncPairing(accountB.Account, "K7MQ3TW4XA", "fkd_token_b2")
	reopenedOtherID := newTestAutoSyncReader(t, data, state, otherDeviceB)
	if reopenedOtherID.autoSync || reopenedOtherID.autoSyncAuthorized() || accountSwitchShowsEnabled(t, reopenedOtherID) {
		t.Fatal("troca de aparelho_id deveria desautorizar e exibir desligado")
	}
}

func TestAutoSyncLegadoPareamentoIlegivelEDespareamento(t *testing.T) {
	t.Run("legado sem vinculo fica desligado na tela e exige um toque", func(t *testing.T) {
		data := t.TempDir()
		state := filepath.Join(data, "integracao", "estado.json")
		accountA := testAutoSyncPairing("c_1111111111111111", "ACDEFGHJK7", "fkd_token_a")
		// JSON legado com sincronizacao_automatica: true sem conta/aparelho.
		legacy := []byte(`{"sincronizacao_automatica":true}`)
		if err := os.WriteFile(filepath.Join(data, settingsFilename), legacy, 0600); err != nil {
			t.Fatal(err)
		}
		if readAutoSync(data) {
			t.Fatal("readAutoSync não deve tratar preferência legada sem vínculo como ativa")
		}
		r := newTestAutoSyncReader(t, data, state, accountA)
		if r.autoSync || r.autoSyncAuthorized() || accountSwitchShowsEnabled(t, r) {
			t.Fatal("preferência legada sem vínculo deve iniciar inativa e exibida como desligada")
		}
		if err := r.touchAccount(context.Background(), accountAuto.Min); err != nil {
			t.Fatal(err)
		}
		if !r.autoSync || !r.autoSyncAuthorized() || !accountSwitchShowsEnabled(t, r) {
			t.Fatal("um único toque deve ativar e gravar o vínculo da conta atual")
		}
	})

	t.Run("pareamento ilegivel bloqueia envio automatico", func(t *testing.T) {
		data := t.TempDir()
		state := filepath.Join(data, "integracao", "estado.json")
		accountA := testAutoSyncPairing("c_1111111111111111", "ACDEFGHJK7", "fkd_token_a")
		if err := saveReaderPreferences(data, readerPreferences{
			AutoSync:        true,
			AutoSyncAccount: accountA.Account,
			AutoSyncDevice:  accountA.DeviceID,
			Reading:         defaultReaderProfile,
		}); err != nil {
			t.Fatal(err)
		}
		r := newTestAutoSyncReader(t, data, state, accountA)
		if !r.autoSyncAuthorized() || !accountSwitchShowsEnabled(t, r) {
			t.Fatal("AutoSync válido deveria estar autorizado e exibido como ligado antes da corrupção")
		}
		if err := os.WriteFile(state, []byte("{corrompido"), 0600); err != nil {
			t.Fatal(err)
		}
		if r.autoSyncAuthorized() || accountSwitchShowsEnabled(t, r) {
			t.Fatal("pareamento ilegível deve bloquear autorização e exibir desligado")
		}
	})

	t.Run("desparear limpa vinculo mesmo se a mesma conta parear de novo", func(t *testing.T) {
		data := t.TempDir()
		state := filepath.Join(data, "integracao", "estado.json")
		accountA := testAutoSyncPairing("c_1111111111111111", "ACDEFGHJK7", "fkd_token_a")
		r := newTestAutoSyncReader(t, data, state, accountA)
		if err := r.setAutoSync(true); err != nil {
			t.Fatal(err)
		}
		// Desparear offline.
		r.network = &deviceNetwork{state: [2]int{0, 0}, connected: 0}
		r.settings = settingsDisconnectAccount
		if err := r.touchAccountDisconnect(context.Background(), accountConfirm.Min); err != nil {
			t.Fatal(err)
		}
		if r.autoSync || r.autoSyncAuthorized() || readAutoSync(data) {
			t.Fatal("desparear deve limpar a preferência de envio automático")
		}
		// Parear a mesma conta A novamente com novo token exige nova ativação explícita.
		exchange := pairingExchange{
			Status:     "pareado",
			Token:      "fkd_token_a_novo",
			Account:    accountA.Account,
			BookSecret: accountA.BookSecret,
		}
		if err := r.installReaderPairing(exchange); err != nil {
			t.Fatal(err)
		}
		if r.autoSync || r.autoSyncAuthorized() || accountSwitchShowsEnabled(t, r) {
			t.Fatal("reparear a mesma conta após desparear deve exigir nova ativação explícita")
		}
		reopened := newTestAutoSyncReader(t, data, state, r.accountDevice())
		if reopened.autoSync || reopened.autoSyncAuthorized() || accountSwitchShowsEnabled(t, reopened) {
			t.Fatal("reabrir após repareamento da mesma conta não deve reativar AutoSync sem escolha")
		}
	})

	t.Run("401 cancelado apaga pareamento antes de reparear", func(t *testing.T) {
		data := t.TempDir()
		state := filepath.Join(data, "integracao", "estado.json")
		accountA := testAutoSyncPairing("c_1111111111111111", "ACDEFGHJK7", "fkd_token_a")
		r := newTestAutoSyncReader(t, data, state, accountA)
		if err := r.setAutoSync(true); err != nil {
			t.Fatal(err)
		}
		// O 401 remove o estado do disco; o cancelamento deixa a preferência antiga.
		if err := os.Remove(state); err != nil {
			t.Fatal(err)
		}
		// O novo pareamento começa com um estado local pendente para o mesmo aparelho.
		if err := storePairedDevice(state, pairedDevice{DeviceID: accountA.DeviceID}); err != nil {
			t.Fatal(err)
		}
		exchange := pairingExchange{Status: "pareado", Token: "fkd_token_a_novo", Account: accountA.Account, BookSecret: accountA.BookSecret}
		if err := r.installReaderPairing(exchange); err != nil {
			t.Fatal(err)
		}
		if r.autoSync || r.autoSyncAuthorized() || accountSwitchShowsEnabled(t, r) || readAutoSync(data) {
			t.Fatal("reparear após 401 cancelado deve exigir nova ativação explícita")
		}
	})

	t.Run("falha ao limpar AutoSync nao instala pareamento nem reativa envio", func(t *testing.T) {
		data := t.TempDir()
		state := filepath.Join(data, "integracao", "estado.json")
		accountA := testAutoSyncPairing("c_1111111111111111", "ACDEFGHJK7", "fkd_token_a")
		r := newTestAutoSyncReader(t, data, state, accountA)
		if err := r.setAutoSync(true); err != nil {
			t.Fatal(err)
		}
		// 401 remove o pareamento no disco; a preferência antiga fica gravada.
		cleared := pairedDevice{DeviceID: accountA.DeviceID, Revoked: true}
		if err := storePairedDevice(state, cleared); err != nil {
			t.Fatal(err)
		}
		// Torna a gravação da preferência impossível; a pasta de integração segue gravável.
		if err := os.Chmod(data, 0555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(data, 0755) })
		exchange := pairingExchange{Status: "pareado", Token: "fkd_token_a_novo", Account: accountA.Account, BookSecret: accountA.BookSecret}
		err := r.installReaderPairing(exchange)
		_ = os.Chmod(data, 0755)
		if err == nil {
			t.Fatal("installReaderPairing deve falhar quando não consegue limpar o AutoSync")
		}
		if r.autoSync || r.autoSyncAuthorized() {
			t.Fatal("falha ao limpar AutoSync não pode reativar envio automático")
		}
		prefs := loadReaderPreferences(data)
		device, loadErr := loadPairedDevice(state)
		if loadErr == nil && prefs.autoSyncMatches(device) {
			t.Fatal("não pode deixar pareamento instalado com preferência antiga de AutoSync ativa")
		}
	})
}

func TestAutoSyncBloqueiaTrocaDeContaConcorrente(t *testing.T) {
	data := t.TempDir()
	state := filepath.Join(data, "integracao", "estado.json")
	accountA := testAutoSyncPairing("c_1111111111111111", "ACDEFGHJK7", "fkd_token_a")
	accountB := testAutoSyncPairing("c_2222222222222222", "ACDEFGHJK7", "fkd_token_b")

	var requestsB atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") == "Bearer "+accountB.Token {
			requestsB.Add(1)
		}
		reply := map[string]any{
			"hora_servidor": "2026-12-23T19:05:00Z",
			"aparelho_id":   accountA.DeviceID,
			"lista":         "igual",
			"versao":        "sem_pet",
			"sem_pet":       true,
			"png_bytes":     0,
		}
		_ = json.NewEncoder(w).Encode(reply)
	}))
	defer server.Close()

	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	if err := storePairedDevice(state, accountA); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{data: data, integrationSync: client}
	if err := r.setAutoSync(true); err != nil {
		t.Fatal(err)
	}

	// Captura cópia do cliente autorizado para A (como restSync.wake / syncBeforeProtectedExit fazem)
	// e simula despareamento de A + pareamento de B com fila pendente de B antes do envio disparar.
	worker := r.integrationSync.captureAuthorizedPairing()
	if err := storePairedDevice(state, accountB); err != nil {
		t.Fatal(err)
	}
	clientB, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	if err := clientB.queue.store("md5p:"+strings.Repeat("b", 32), 1500, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	if r.autoSyncAuthorizedFor(worker.device) {
		t.Fatal("autoSyncAuthorizedFor deveria recusar após troca para conta B")
	}
	if worker.pendingAutoProgress() {
		t.Fatal("worker capturado para conta A não pode enxergar progresso pendente da conta B")
	}
	if _, _, err := worker.sendManual(context.Background(), &shelf{dir: data, data: data}); err == nil {
		t.Fatal("worker capturado para conta A não pode enviar após troca de pareamento para conta B")
	}
	if requestsB.Load() != 0 {
		t.Fatalf("nenhuma chamada HTTP com token da conta B pode ocorrer: %d chamadas", requestsB.Load())
	}
}
