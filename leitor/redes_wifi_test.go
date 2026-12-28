package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"log"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

type wifiRegionDisplay struct {
	testDisplay
	regions []image.Rectangle
	frames  []*image.Gray
}

func (d *wifiRegionDisplay) showRegion(_ context.Context, frame *image.Gray, area image.Rectangle) error {
	d.regions = append(d.regions, area)
	d.frames = append(d.frames, frame)
	return nil
}

func TestTecladoWiFiConfirmaToqueSemRefrescoCompleto(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &wifiRegionDisplay{}
	r := reader{style: style, labels: translations["pt"], panel: panel, settings: settingsWiFiJoin,
		wifiJoin: &wifiJoinForm{network: wifiNetwork{name: "Casa", security: wifiWPA2}},
	}
	var key image.Rectangle
	r.wifiJoin.keys(func(label string, area image.Rectangle) {
		if label == "a" {
			key = area
		}
	})
	ctx := context.Background()
	pressed, err := r.pressWiFiJoinKey(ctx, key.Min)
	if err != nil || pressed != key || len(r.wifiJoin.password) != 0 {
		t.Fatal("pressionar deve realçar a tecla antes de inserir a letra")
	}
	if err := r.touchWiFiJoin(ctx, key.Min); err != nil {
		t.Fatal(err)
	}
	if string(r.wifiJoin.password) != "a" || !reflect.DeepEqual(panel.regions, []image.Rectangle{key, key, keyboardInput}) {
		t.Fatalf("regiões atualizadas: %v", panel.regions)
	}
	if len(panel.renders) != 0 || bytes.Equal(panel.frames[0].Pix, panel.frames[1].Pix) {
		t.Fatal("a tecla deve mudar de aparência por atualização parcial")
	}
	r.refreshes = partialRefreshLimit
	if _, err := r.pressWiFiJoinKey(ctx, key.Min); err != nil || len(panel.regions) != 4 || len(panel.renders) != 0 {
		t.Fatalf("o toque deve dar feedback antes da limpeza: %v", err)
	}
	if err := r.touchWiFiJoin(ctx, key.Min); err != nil || !reflect.DeepEqual(panel.renders, []bool{true}) || r.refreshes != 0 {
		t.Fatalf("o teclado deve limpar os fantasmas assim que o dedo sair: %v", err)
	}
}

func TestOlhoDoWiFiMostraEOcultaSenha(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &wifiRegionDisplay{}
	r := reader{style: style, labels: translations["pt"], panel: panel, settings: settingsWiFiJoin,
		wifiJoin: &wifiJoinForm{network: wifiNetwork{name: "Casa", security: wifiWPA2}, password: []byte("abc123xy")},
	}
	ctx := context.Background()
	for _, want := range []bool{true, false} {
		if err := r.touchWiFiJoin(ctx, wifiPasswordEye.Min); err != nil {
			t.Fatal(err)
		}
		if r.wifiJoin.visible != want || string(r.wifiJoin.password) != "abc123xy" {
			t.Fatal("o olho deve alterar somente a visibilidade")
		}
	}
	if !reflect.DeepEqual(panel.regions, []image.Rectangle{keyboardInput}) || !reflect.DeepEqual(panel.renders, []bool{true}) {
		t.Fatal("revelar pode redesenhar o campo, e ocultar deve limpar o quadro inteiro")
	}
}

func TestListaWiFiExtraiSomenteRedesValidas(t *testing.T) {
	raw := `0:{ essid="Casa 2G" unknown="{field}" known="yes" connected="no" }
1:{ essid="Casa 2G" known="no" connected="yes" }
2:{ essid="José \"Rede\"" known="no" }
3:{ essid="" known="yes" }
4:{ essid="quebra\nlinha" known="yes" }`
	networks, err := parseOasisWiFiNetworks(raw)
	want := []wifiNetwork{{name: "Casa 2G", saved: true, connected: true}, {name: `José "Rede"`}}
	if err != nil || !reflect.DeepEqual(networks, want) {
		t.Fatalf("redes: %+v, erro %v", networks, err)
	}
	if _, err := parseOasisWiFiNetworks("unexpected reply"); err == nil {
		t.Fatal("resposta inválida virou lista vazia")
	}
}

func TestListaWiFiMostraEsperaEConectaRedeSalva(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	scanStarted := make(chan struct{})
	allowResults := make(chan struct{})
	var connected string
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, settings: settingsNetwork,
		network: &deviceNetwork{state: [2]int{1, 1},
			scan: func(ctx context.Context) ([]wifiNetwork, error) {
				close(scanStarted)
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-allowResults:
					return []wifiNetwork{{name: "Salva", saved: true}, {name: "Nova"}}, nil
				}
			},
			connect: func(_ context.Context, name string) error { connected = name; return nil },
		},
	}
	if err := r.touchNetwork(ctx, networkBrowse.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsWiFiNetworks || r.settingsNotice != r.wifiWords().scanning || r.wifiWork == nil {
		t.Fatal("busca sem retorno visual enquanto o aparelho procura")
	}
	select {
	case <-scanStarted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(allowResults)
	waitWork := func() {
		t.Helper()
		select {
		case result := <-r.wifiWork:
			if err := r.finishWiFiWork(ctx, result, true); err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	waitWork()
	if err := r.touchWiFiNetworks(ctx, r.wifiRow(1).Min); err != nil {
		t.Fatal(err)
	}
	if r.settingsNotice != r.wifiWords().setup || connected != "" {
		t.Fatal("uma rede de tipo desconhecido deveria explicar o limite sem sair do FlipKin Reader")
	}
	if err := r.touchWiFiNetworks(ctx, r.wifiRow(0).Min); err != nil {
		t.Fatal(err)
	}
	if r.settingsNotice != r.wifiWords().connecting {
		t.Fatal("falta feedback para a conexão")
	}
	waitWork()
	if connected != "Salva" || r.settings != settingsNetwork || r.network.connected != 1 || r.settingsNotice != "Conectado à rede Salva" {
		t.Fatal("a rede salva não foi confirmada")
	}
	r.settings = settingsWiFiNetworks
	if err := r.finishWiFiWork(ctx, wifiResult{err: errors.New("interface indisponível")}, true); err != nil {
		t.Fatal(err)
	}
	if r.settingsNotice != r.wifiWords().scanFailed {
		t.Fatal("falha de busca sem mensagem específica")
	}
}

func TestRedesAlternativasPreservamPerfilSalvo(t *testing.T) {
	scan := "bssid / frequency / signal level / flags / ssid\n00:11:22:33:44:55\t2412\t-59\t[WPA2-PSK-CCMP][ESS]\tCasa 2G\n01:11:22:33:44:55\t2412\t-71\t[ESS]\tCasa 2G\n03:11:22:33:44:55\t2412\t-79\t[ESS]\tCaf\\xc3\\xa9\n"
	saved := "network id / ssid / bssid / flags\n3\tCasa 2G\tany\t[CURRENT]\n"
	networks, err := parseSupplicantNetworks(scan, saved)
	want := []wifiNetwork{{name: "Casa 2G", saved: true, connected: true, security: wifiWPA2, signalDBm: -59}, {name: "Café", security: wifiOpen, signalDBm: -79}}
	if err != nil || !reflect.DeepEqual(networks, want) {
		t.Fatalf("redes: %+v, erro %v", networks, err)
	}
}

func TestReaderCadastraRedeNovaEConfirmaConexao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	newNetwork := wifiNetwork{name: "Casa nova", security: wifiWPA2}
	var submitted string
	attempts := 0
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, settings: settingsWiFiNetworks,
		wifiNetworks: []wifiNetwork{newNetwork}, network: &deviceNetwork{
			join: func(ctx context.Context, network wifiNetwork, password string) error {
				if network != newNetwork {
					return errors.New("rede errada")
				}
				submitted = password
				attempts++
				if attempts == 1 {
					return errors.New("o aparelho recusou a conexão")
				}
				return nil
			},
		},
	}
	tap := func(point image.Point) {
		t.Helper()
		if _, err := r.touch(ctx, point); err != nil {
			t.Fatal(err)
		}
	}
	tap(r.wifiRow(0).Min)
	if r.settings != settingsWiFiJoin {
		t.Fatal("rede nova não abriu o formulário do FlipKin Reader")
	}
	tap(keyboardSubmit.Min)
	if r.wifiWork != nil || r.settingsNotice != r.wifiJoinWords().invalid {
		t.Fatal("senha curta deveria ser recusada antes de tentar conectar")
	}
	for _, key := range "abc123xy" {
		var area image.Rectangle
		r.wifiJoin.keys(func(label string, bounds image.Rectangle) {
			if string(key) == label {
				area = bounds
			}
		})
		if area.Empty() {
			t.Fatalf("tecla %c indisponível", key)
		}
		tap(area.Min)
	}
	finish := func() {
		t.Helper()
		select {
		case result := <-r.wifiWork:
			if err := r.finishWiFiWork(ctx, result, true); err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	tap(keyboardSubmit.Min)
	finish()
	if r.settings != settingsWiFiJoin || r.settingsNotice != r.wifiJoinWords().failed {
		t.Fatal("a tentativa recusada deveria manter o formulário e explicar a falha")
	}
	tap(keyboardSubmit.Min)
	finish()
	if submitted != "abc123xy" || r.settings != settingsNetwork || r.wifiJoin != nil || r.settingsNotice != "Conectado à rede Casa nova" {
		t.Fatal("o fluxo não cadastrou a rede e confirmou a associação")
	}
}

func TestPerfilWiFiPreparaChaveSemEnviarSenhaEmClaro(t *testing.T) {
	profile, err := newWiFiProfile(wifiNetwork{name: "IEEE", security: wifiWPA2}, "password")
	const expected = "f42c6fc52df0ebef9ebb4b90b38a5f902e83fe1b135a70e23aed762e9710a12e"
	if err != nil || !strings.Contains(profile.nativeRecord(), expected) || strings.Contains(profile.nativeRecord(), "password") {
		t.Fatal("perfil WPA2 não produziu a chave esperada")
	}
	profile, err = newWiFiProfile(wifiNetwork{name: `Rede "pública"`, security: wifiOpen}, "")
	if err != nil || !strings.Contains(profile.nativeRecord(), `essid="Rede \"pública\""`) || strings.Contains(profile.nativeRecord(), "psk=") {
		t.Fatal("perfil aberto contém campos inesperados ou nome sem escape")
	}
}

func TestPerfilWiFiSobreviveAReabertura(t *testing.T) {
	dir := t.TempDir()
	profile, err := newWiFiProfile(wifiNetwork{name: "Casa / sala", security: wifiWPA2}, "password")
	if err != nil {
		t.Fatal(err)
	}
	if err := rememberWiFiProfile(dir, profile); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadWiFiProfile(dir, profile.Name)
	if err != nil || loaded != profile {
		t.Fatal("o perfil persistido não pode reconstruir a conexão")
	}
	path := wifiProfilePath(dir, profile.Name)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("o perfil com a chave derivada deve ter permissões privadas")
	}
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte("password")) {
		t.Fatal("o perfil armazenado contém a senha original")
	}
}

func TestStatusDoPerfilNaoSubstituiAssociacaoWiFi(t *testing.T) {
	name, connected, known := supplicantAssociation("ssid=Casa\nwpa_state=DISCONNECTED\n")
	if name != "" || connected || !known {
		t.Fatalf("associação desligada: %q, %t, %t", name, connected, known)
	}
	name, connected, known = supplicantAssociation("ssid=Caf\\xc3\\xa9\nwpa_state=COMPLETED\n")
	if name != "Café" || !connected || !known {
		t.Fatalf("associação ativa: %q, %t, %t", name, connected, known)
	}
}

func TestWiFiDesconectaEReconectaSemApagarPerfil(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	associated := true
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, settings: settingsNetwork,
		network: &deviceNetwork{state: [2]int{1, 1}, connected: 1,
			connection: func(context.Context) (bool, error) { return associated, nil },
			disconnect: func(context.Context) error { associated = false; return nil },
			scan: func(context.Context) ([]wifiNetwork, error) {
				return []wifiNetwork{{name: "Casa", saved: true, connected: associated}}, nil
			},
			connect: func(_ context.Context, name string) error { associated = name == "Casa"; return nil },
		},
	}
	finish := func() {
		t.Helper()
		select {
		case result := <-r.wifiWork:
			if err := r.finishWiFiWork(ctx, result, true); err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if err := r.touchNetwork(ctx, networkDisconnect.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsDisconnectWiFi {
		t.Fatal("a desconexão deve pedir confirmação")
	}
	if err := r.touchSettings(ctx, settingsConfirmButton.Min); err != nil {
		t.Fatal(err)
	}
	if !r.wifiDisconnecting || r.settingsNotice != r.wifiWords().disconnecting {
		t.Fatal("faltou feedback durante a desconexão")
	}
	finish()
	if r.network.connected != 0 || r.settingsNotice != "" {
		t.Fatal("a desconexão confirmada não atualizou a tela")
	}
	if err := r.touchNetwork(ctx, networkBrowse.Min); err != nil {
		t.Fatal(err)
	}
	finish()
	if len(r.wifiNetworks) != 1 || !r.wifiNetworks[0].saved || r.wifiNetworks[0].connected {
		t.Fatalf("rede após desconectar: %+v", r.wifiNetworks)
	}
	if err := r.touchWiFiNetworks(ctx, r.wifiRow(0).Min); err != nil {
		t.Fatal(err)
	}
	finish()
	if r.settings != settingsNetwork || r.network.connected != 1 {
		t.Fatal("a conexão confirmada não voltou à tela de conectividade")
	}
}

func TestCartaoRapidoWiFiAbreBuscaSemAlterarRadio(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, settings: settingsQuick,
		network: &deviceNetwork{state: [2]int{1, 1}, scan: func(context.Context) ([]wifiNetwork, error) { return nil, nil },
			write: func(context.Context, networkRadio, int) error { t.Error("cartão Wi-Fi alterou o rádio"); return nil },
		},
	}
	if err := r.touchQuick(ctx, quickWiFi.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsWiFiNetworks || r.settingsNotice != r.wifiWords().scanning {
		t.Fatal("cartão Wi-Fi não abriu a busca")
	}
	select {
	case result := <-r.wifiWork:
		if err := r.finishWiFiWork(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestVoltarDuranteCadastroWiFiDescartaConexaoTardia(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cancelled, release := make(chan struct{}), make(chan struct{})
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, settings: settingsWiFiNetworks,
		wifiNetworks: []wifiNetwork{{name: "A", security: wifiWPA2}, {name: "B", security: wifiWPA2}},
		network: &deviceNetwork{join: func(work context.Context, n wifiNetwork, _ string) error {
			if n.name == "B" {
				return errors.New("senha recusada")
			}
			<-work.Done()
			close(cancelled)
			// Simula um adaptador que ainda responde com sucesso após o cancelamento.
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}},
	}
	tap := func(p image.Point) {
		t.Helper()
		if _, err := r.touch(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	tap(r.wifiRow(0).Min)
	password := []byte("exemplo1")
	r.wifiJoin.password = password
	tap(keyboardSubmit.Min)
	old := r.wifiWork
	tap(wifiPasswordEye.Min)
	if old == nil || r.wifiWork != old || r.wifiJoin.visible {
		t.Fatal("controles ativos durante a conexão")
	}
	tap(footerArea.Min)
	if r.settings != settingsWiFiNetworks || r.settingsNotice != "" || r.wifiJoin != nil || r.wifiWork != nil || r.wifiCancel != nil || !bytes.Equal(password, make([]byte, len(password))) {
		t.Fatal("Voltar deveria cancelar a tentativa, limpar a senha e exibir a lista")
	}
	select {
	case <-cancelled:
	case <-ctx.Done():
		t.Fatal("o adaptador não recebeu o cancelamento")
	}
	tap(r.wifiRow(1).Min)
	if len(r.wifiJoin.password) != 0 {
		t.Fatal("a senha anterior reapareceu")
	}
	r.wifiJoin.password = []byte("incorreta")
	tap(keyboardSubmit.Min)
	close(release)
	select {
	case late := <-old:
		if late.err != nil || late.target != "A" {
			t.Fatal("resposta tardia inesperada")
		}
	case <-ctx.Done():
		t.Fatal("a primeira tentativa não terminou")
	}
	select {
	case current := <-r.wifiWork:
		if err := r.finishWiFiWork(ctx, current, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("segunda tentativa sem resposta")
	}
	if r.settings != settingsWiFiJoin || r.wifiJoin.network.name != "B" || r.network.connectedName != "" || r.settingsNotice != r.wifiJoinWords().failed {
		t.Fatal("somente o erro da rede B deveria aparecer")
	}
	tap(footerArea.Min)
	if r.settings != settingsWiFiNetworks || r.settingsNotice != "" {
		t.Fatal("Voltar após erro não limpou o aviso")
	}
}

func TestEsquecerWiFiConfirmacao(t *testing.T) {
	var logs bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logs)
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const name = "Café \"5G\""
	const escaped = `Caf\xc3\xa9 \"5G\"`
	for _, lang := range []string{"pt", "en", "es"} {
		t.Run(lang, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			calls, active := 0, ""
			store := &wifiProfileStore{dir: t.TempDir(), deleteProfile: func(_ context.Context, ssid string) error {
				calls++
				if ssid != name {
					return errors.New("SSID incorreto")
				}
				if calls == 1 {
					return errors.New("erro do serviço com senha-teste")
				}
				return nil
			}}
			profile := wifiProfile{Name: name, Security: wifiWPA2, Key: strings.Repeat("a", 64)}
			if err := rememberWiFiProfile(store.dir, profile); err != nil {
				t.Fatal(err)
			}
			networks, err := parseOasisWiFiNetworks(`{essid="Café \"5G\"",known=no}{essid="Café \"5G\"",known=yes}`)
			if err != nil || len(networks) != 1 {
				t.Fatal("rede duplicada ou aspas perdidas")
			}
			profiles := supplicantProfiles("network id / ssid / bssid / flags\n1\t" + escaped + "\tany\t[CURRENT]\n")
			r := reader{style: style, language: lang, labels: translations[lang], panel: &testDisplay{}, settings: settingsWiFiNetworks,
				wifiNetworks: store.includeSaved(networks, profiles), network: &deviceNetwork{
					association: func(context.Context) (string, bool, error) { return active, active != "", nil },
					disconnect:  func(context.Context) error { active = ""; return nil },
				}}
			open := func() {
				t.Helper()
				if err := r.touchWiFiNetworks(ctx, wifiForgetArea(r.wifiRow(0)).Min); err != nil || r.wifiJoin == nil || r.wifiWork != nil {
					t.Fatal("não abriu a confirmação")
				}
			}
			touch := func(area image.Rectangle) {
				t.Helper()
				if err := r.touchWiFiJoin(ctx, area.Min); err != nil {
					t.Fatal(err)
				}
			}
			finish := func() {
				t.Helper()
				touch(wifiForgetConfirm)
				touch(wifiForgetConfirm)
				select {
				case result := <-r.wifiWork:
					if result.err != nil && strings.Contains(result.err.Error(), "senha-teste") {
						t.Fatal("erro bruto exposto")
					}
					if err := r.finishWiFiWork(ctx, result, true); err != nil {
						t.Fatal(err)
					}
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			intact := func() {
				t.Helper()
				if got, err := loadWiFiProfile(store.dir, name); err != nil || got != profile || len(r.wifiNetworks) != 1 || !r.wifiNetworks[0].saved {
					t.Fatal("perfil ou lista alterados")
				}
			}
			for _, cancelArea := range []image.Rectangle{wifiForgetCancel, footerArea} {
				open()
				touch(cancelArea)
				intact()
				if calls != 0 || r.settings != settingsWiFiNetworks || r.wifiJoin != nil {
					t.Fatal("cancelamento")
				}
			}
			open()
			saved := r.wifiJoinCanvas(image.Rectangle{})
			active, _, _ = supplicantAssociation("wpa_state=COMPLETED\nssid=" + escaped + "\n")
			if active != name || len(r.wifiNetworks) != 1 {
				t.Fatal("a associação e a lista devem identificar a mesma rede")
			}
			finish()
			if calls != 0 || !r.wifiJoin.network.connected || bytes.Equal(saved.Pix, r.wifiJoinCanvas(image.Rectangle{}).Pix) {
				t.Fatal("faltou avisar que a rede passou a ser ativa")
			}
			intact()
			finish()
			if calls != 1 || active != name || r.settingsNotice == "" || strings.Contains(r.settingsNotice, "senha-teste") || strings.Contains(logs.String(), "senha-teste") {
				t.Fatal("recusa do Kindle")
			}
			intact()
			finish()
			if calls != 2 || active != "" || r.network.connected != 0 || len(r.wifiNetworks) != 0 || r.settingsNotice != r.wifiWords().empty || r.wifiJoin != nil {
				t.Fatal("não concluiu a remoção")
			}
			if _, err := os.Stat(wifiProfilePath(store.dir, name)); !os.IsNotExist(err) {
				t.Fatal("cache preservado após confirmação")
			}
		})
	}
}

func TestEsquecerWiFiForaDeAlcance(t *testing.T) {
	ctx := context.Background()
	var deleted string
	store := &wifiProfileStore{dir: t.TempDir(), deleteProfile: func(_ context.Context, ssid string) error { deleted = ssid; return nil }}
	if err := rememberWiFiProfile(store.dir, wifiProfile{Name: "Local", Security: wifiOpen}); err != nil {
		t.Fatal(err)
	}
	stored := supplicantProfiles("network id / ssid / bssid / flags\n1\tCaf\\xc3\\xa9\tany\t\n2\tCasa\tany\t[CURRENT]\n")
	networks := store.includeSaved([]wifiNetwork{{name: "Casa", connected: true}}, stored)
	if len(networks) != 3 || networks[1].name != "Café" || networks[2].name != "Local" {
		t.Fatal("rede ausente ou duplicada")
	}
	for _, n := range networks {
		if !n.saved || n.store == nil {
			t.Fatal("rede sem opção de esquecer")
		}
	}
	r := reader{wifiNetworks: networks, network: &deviceNetwork{connected: 1, connectedName: "Casa",
		association: func(context.Context) (string, bool, error) { return "Casa", true, nil },
		disconnect:  func(context.Context) error { t.Fatal("desconectou outra rede"); return nil },
	}}
	r.wifiJoin = &wifiJoinForm{network: networks[1]}
	result := networks[1].forget(ctx, *r.network)
	r.finishForget(result)
	if result.err != nil || deleted != "Café" || len(r.wifiNetworks) != 2 || r.network.connectedName != "Casa" || !r.wifiNetworks[0].connected {
		t.Fatal("remoção da rede salva")
	}
	if _, err := loadWiFiProfile(store.dir, "Local"); err != nil {
		t.Fatal("apagou outro perfil")
	}
}

func TestEsquecerWiFiUltimaPagina(t *testing.T) {
	r := reader{wifiPage: 1, wifiNetworks: make([]wifiNetwork, wifiRows), network: &deviceNetwork{}}
	target := wifiNetwork{name: "Última", saved: true, connected: true}
	r.wifiNetworks = append(r.wifiNetworks, target)
	r.wifiJoin = &wifiJoinForm{network: target}
	r.finishForget(wifiResult{forgetting: true, target: target.name})
	if r.wifiPage != 0 || len(r.wifiNetworks) != wifiRows {
		t.Fatal("a página vazia não voltou para a anterior")
	}
}

func TestSSIDDecodificaUmaVez(t *testing.T) {
	for raw, want := range map[string]string{
		`Casa "5G"`: `Casa "5G"`, `Casa \"5G\"`: `Casa "5G"`,
		`Casa \\\"5G\\\"`: `Casa \"5G\"`, `Casa \\x41`: `Casa \x41`,
		`Casa \xG1`: `Casa \xG1`,
	} {
		if got := supplicantName(raw); got != want {
			t.Errorf("%q: obtido %q, esperado %q", raw, got, want)
		}
	}
}
