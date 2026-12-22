package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPerfilDeLeituraPadraoEPreservacaoDasPreferencias(t *testing.T) {
	data := t.TempDir()
	fresh := loadReaderPreferences(data).Reading
	if fresh.Family != charisFamily || fresh.Size != 48 || fresh.Align != alignJustified ||
		fresh.margin() != 94 || fresh.lineSpacing() != 69 || fresh.gapAfterParagraph() != 13 ||
		fresh.firstLineIndent() != 48 || fresh.Intensity != 0 || fresh.WordSpacing != 0 || fresh.NoHyphenation {
		t.Fatalf("perfil de instalação nova: %+v", fresh)
	}
	file := filepath.Join(data, settingsFilename)
	if err := os.WriteFile(file, []byte(`{"idioma":"es","sincronizacao_automatica":true,"leitura":{"fonte":2,"tamanho":53,"alinhamento":1},"aparelho":{"modo_escuro":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	saved := loadReaderPreferences(data)
	if saved.Reading != (readingOptions{Family: 2, Size: 53, Align: alignRight, Spacing: 1, Margins: 1}) ||
		saved.Language != "es" || !saved.AutoSync || !saved.Device.Dark {
		t.Fatalf("preferências antigas alteradas: %+v", saved)
	}
	saved.Reading = fresh
	if err := saveReaderPreferences(data, saved); err != nil {
		t.Fatal(err)
	}
	if got := loadReaderPreferences(data); got != saved {
		t.Fatalf("preferências alteradas ao gravar e recarregar: %+v", got)
	}
}

func TestEnvioAutomaticoRespeitaContaEIdentidadeDoAparelho(t *testing.T) {
	a := pairedDevice{Token: "teste-a", Account: "c_1234567890abcdef", DeviceID: "ACDEFGHJK7"}
	b := pairedDevice{Token: "teste-b", Account: "c_2234567890abcdef", DeviceID: "ACDEFGHJK7"}
	r := reader{data: t.TempDir(), integrationSync: &integrationSync{device: a}, autoSync: true}
	if r.autoSyncEnabled() {
		t.Fatal("preferência antiga sem conta identificada não deve ativar a sincronização")
	}
	if err := r.setAutoSync(true); err != nil || !r.autoSyncEnabled() {
		t.Fatalf("preferência da conta atual não foi ativada: %v", err)
	}
	prefs := loadReaderPreferences(r.data)
	r = reader{data: r.data, integrationSync: &integrationSync{device: a},
		autoSync: prefs.AutoSync, autoSyncAccount: prefs.AutoSyncAccount, autoSyncDevice: prefs.AutoSyncDevice}
	if !r.autoSyncEnabled() {
		t.Fatal("a preferência deve sobreviver ao reinício com o mesmo pareamento")
	}
	r.integrationSync.device = b
	if r.autoSyncEnabled() {
		t.Fatal("outra conta não deve herdar o envio automático")
	}
	r.integrationSync.device = a
	r.integrationSync.device.DeviceID = "ACDEFGHJK8"
	if r.autoSyncEnabled() {
		t.Fatal("outro pareamento não deve herdar o envio automático")
	}
}
