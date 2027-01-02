package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPainelRapidoPreservaPaginaEOFechaSemNavegar(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{
		reading: true, current: 1, saved: 1, pages: make([]page, 3),
		book: &book{}, style: style, labels: translations["pt"], panel: &testDisplay{}, data: t.TempDir(),
	}
	r.position = filepath.Join(r.data, "livro.json")
	ctx := context.Background()
	tap := func(point image.Point) {
		t.Helper()
		if exit, err := r.touch(ctx, point); exit || err != nil {
			t.Fatalf("toque em %v: saída %t, erro %v", point, exit, err)
		}
	}
	top := image.Pt(20, 44)
	alca := image.Pt(width/2, 44)
	initial := r.screenCanvas()
	pixel := image.Pt(quickTab.Min.X, quickTab.Min.Y+quickTab.Dy()/2)
	if initial.GrayAt(pixel.X, pixel.Y) != white {
		t.Fatal("a leitura deve começar com a alça oculta")
	}
	tap(top)
	if r.settings != settingsClosed || r.screenCanvas().GrayAt(pixel.X, pixel.Y) != ink {
		t.Fatal("o primeiro toque deve revelar a alça sem abrir o painel")
	}
	tap(top)
	if r.settings != settingsClosed {
		t.Fatal("um toque fora da alça não deve abrir o painel")
	}
	tap(alca)
	if r.settings != settingsQuick {
		t.Fatal("o toque na alça revelada deve abrir os controles")
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	tap(image.Pt(width-1, height-1))
	if r.settings != settingsClosed || !r.reading || r.current != 1 || r.saved != 1 {
		t.Fatalf("fechar por toque externo alterou a leitura: estado=%d lendo=%t página=%d salva=%d", r.settings, r.reading, r.current, r.saved)
	}
	if !bytes.Equal(initial.Pix, r.screenCanvas().Pix) {
		t.Fatal("fechar deve restaurar a página com a alça oculta")
	}
	tap(image.Pt(width/2, bodyArea.Min.Y))
	if r.current != 2 {
		t.Fatal("o primeiro toque no centro após fechar deve avançar")
	}
	tap(image.Pt(width/3-1, bodyArea.Min.Y+100))
	if r.current != 1 {
		t.Fatal("um toque no terço esquerdo deve voltar")
	}
	if consumed, err := r.settingsGesture(ctx, top, image.Pt(20, 205)); !consumed || err != nil || r.settings != settingsClosed {
		t.Fatalf("arrastar a margem não deve abrir o painel de leitura: %t, %v", consumed, err)
	}
	tap(top)
	tap(alca)
	panel, _, _, _ := r.quickActions()
	tap(quickGripArea(panel).Min)
	if r.settings != settingsClosed {
		t.Fatal("o puxador da borda inferior deve fechar o painel")
	}
	tap(top)
	tap(alca)
	tap(quickClose.Min)
	if r.settings != settingsClosed || r.current != 1 {
		t.Fatal("Fechar deve devolver a página atual pronta para receber toques")
	}
	tap(image.Pt(width-10, bodyArea.Min.Y+100))
	if r.current != 2 {
		t.Fatal("o primeiro toque à direita depois de Fechar deve avançar")
	}
	tap(top)
	tap(alca)
	_, _, settings, _ := r.quickActions()
	tap(settings.Min)
	tap(r.autoSyncArea().Min)
	if r.settings != settingsAutoSync {
		t.Fatalf("sincronização em estado %d", r.settings)
	}
}

func TestPainelRapidoOmiteLinhaCortada(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{reading: true, settings: settingsQuick, book: &book{}, style: style, labels: translations["pt"]}
	panel, _, _, _ := r.quickActions()
	r.pages = []page{{lines: []line{
		{text: "linha cortada", y: panel.Max.Y + 44},
		{text: "linha inteira", y: panel.Max.Y + 140},
	}}}
	canvas := r.quickCanvas(image.Rectangle{})
	inkIn := func(top, bottom int) bool {
		for y := top; y < bottom; y++ {
			for x := 94; x < 420; x++ {
				if canvas.GrayAt(x, y).Y < muted.Y {
					return true
				}
			}
		}
		return false
	}
	if inkIn(panel.Max.Y, panel.Max.Y+62) || !inkIn(panel.Max.Y+92, panel.Max.Y+155) {
		t.Fatal("o painel deve omitir toda a linha cortada e conservar a primeira linha inteira")
	}
}

func TestGradeRapidaPreservaAreasDeToque(t *testing.T) {
	for _, reading := range []bool{false, true} {
		r := reader{reading: reading}
		panel, sync, settings, text := r.quickActions()
		tiles := []image.Rectangle{quickLight, quickAuto, quickWiFi, quickAirplane, sync, settings, quickRotation, quickBluetooth}
		if reading {
			tiles = append(tiles, text)
			if text.Dx() >= panel.Dx()/2 || text.Min.Y != sync.Min.Y || text.Min.Y != settings.Min.Y {
				t.Fatalf("Texto da leitura deveria compartilhar a fileira de ações: %v", text)
			}
		} else if !text.Empty() {
			t.Fatal("a biblioteca não deve reservar espaço para Texto da leitura")
		}
		for i, area := range tiles {
			if !area.In(panel) {
				t.Fatalf("controle fora do painel: %v", area)
			}
			for _, other := range tiles[:i] {
				if area.Overlaps(other) {
					t.Fatalf("controles com áreas de toque sobrepostas: %v e %v", area, other)
				}
			}
		}
	}
}

func TestTravaRotacaoNosControlesRapidosGravaAMesmaPreferencia(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &quickTestDisplay{}
	r := reader{style: style, labels: translations["pt"], panel: panel, data: t.TempDir(),
		settings: settingsQuick, deviceOptions: deviceOptions{PortraitLock: true},
		reading: true, book: &book{}, pages: []page{{progress: fullReadingProgress}},
		volume: &deviceVolume{level: 10}, bluetooth: &deviceBluetooth{value: 1},
	}
	prefs := readerPreferences{AutoSync: true, Device: r.deviceOptions}
	if err := saveReaderPreferences(r.data, prefs); err != nil {
		t.Fatal(err)
	}
	rotation := quickRotation.Add(image.Pt(0, r.quickVolumeOffset()))
	body, _, _, _ := r.quickActions()
	finish := r.quickFinishArea()
	if rotation.Overlaps(finish) || !rotation.In(body) || !finish.In(body) {
		t.Fatalf("a trava e a conclusão devem caber no painel: trava=%v conclusão=%v painel=%v", rotation, finish, body)
	}
	for _, locked := range []bool{false, true} {
		if err := r.touchQuick(context.Background(), rotation.Min); err != nil {
			t.Fatal(err)
		}
		saved := loadReaderPreferences(r.data)
		if r.settings != settingsQuick || r.deviceOptions.PortraitLock != locked || saved.Device.PortraitLock != locked || !saved.AutoSync {
			t.Fatalf("a trava %t não foi aplicada e gravada mantendo as preferências", locked)
		}
	}
	if !slices.Equal(panel.regions, []image.Rectangle{rotation, rotation}) {
		t.Fatalf("áreas redesenhadas ao alternar a trava: %v", panel.regions)
	}
}

func TestIndicadorRapidoDesenhaChevronEmCadaDirecao(t *testing.T) {
	r := reader{quickHandleUntil: time.Now().Add(quickHandleDuration)}
	down, up := blank(), blank()
	r.paintQuickHandle(down)
	paintQuickChevron(up, quickTab, ink, true)
	center := (quickTab.Min.X + quickTab.Max.X) / 2
	corner := center - 12
	top := quickTab.Min.Y + 12
	bottom := top + 12
	if down.GrayAt(corner, top) != ink || down.GrayAt(center, bottom) != ink ||
		up.GrayAt(center, top) != ink || up.GrayAt(corner, bottom) != ink {
		t.Fatal("os chevrons precisam apontar para baixo e para cima")
	}
	r.touchLocked = true
	locked := blank()
	r.paintQuickHandle(locked)
	if locked.GrayAt(corner, top) != white {
		t.Fatal("a alça não deve aparecer com o toque bloqueado")
	}
}

func TestPreferenciaDeSincronizacaoSobreviveReabertura(t *testing.T) {
	data := t.TempDir()
	r := reader{data: data}
	if readAutoSync(r.data) {
		t.Fatal("envio automático deve começar desligado em instalação nova")
	}
	if err := r.setAutoSync(true); err == nil {
		t.Fatal("não deve ativar sem pareamento")
	}
	state := filepath.Join(data, "integracao", "estado.json")
	device := pairedDevice{
		DeviceID:   "ACDEFGHJK7",
		Account:    "c_1234567890abcdef",
		Token:      "fkd_teste",
		BookSecret: strings.Repeat("a", 64),
	}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	r.integrationSync = client
	for _, enabled := range []bool{true, false} {
		if err := r.setAutoSync(enabled); err != nil {
			t.Fatal(err)
		}
		if r.autoSync != enabled || r.autoSyncAuthorized() != enabled || readAutoSync(r.data) != enabled {
			t.Fatalf("não persistiu preferência %t: autoSync=%t autorizado=%t disco=%t",
				enabled, r.autoSync, r.autoSyncAuthorized(), readAutoSync(r.data))
		}
	}
}

func TestFaixaDeLuzSelecionaOsLimites(t *testing.T) {
	_, _, track := lightControls(quickLight)
	for _, tc := range []struct{ x, want int }{
		{track.Min.X - 99, 0},
		{track.Min.X + track.Dx()/2, 12},
		{track.Max.X + 99, 24},
	} {
		if got := sliderValue(track, tc.x); got != tc.want {
			t.Fatalf("nível em %d = %d, esperado %d", tc.x, got, tc.want)
		}
	}
}

type quickTestDisplay struct {
	testDisplay
	regions []image.Rectangle
}

func (d *quickTestDisplay) showRegion(_ context.Context, _ *image.Gray, area image.Rectangle) error {
	d.regions = append(d.regions, area)
	return nil
}

func TestModoAviaoMostraAjustandoNoPrimeiroQuadro(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	var frames []*image.Gray
	panel := &quickTestDisplay{}
	panel.inspect = func(canvas *image.Gray) {
		quadro := image.NewGray(canvas.Bounds())
		copy(quadro.Pix, canvas.Pix)
		frames = append(frames, quadro)
	}
	release := make(chan struct{})
	writes := make(chan int, 1)
	scans := make(chan struct{}, 1)
	state := [2]int{1, 1}
	r := reader{
		settings: settingsQuick, style: style, labels: translations["pt"], panel: panel, shelf: &shelf{},
		network: &deviceNetwork{
			state: state,
			scan: func(context.Context) ([]wifiNetwork, error) {
				scans <- struct{}{}
				return nil, nil
			},
			read: func(_ context.Context, radio networkRadio) (int, error) {
				return state[radio], nil
			},
			write: func(ctx context.Context, radio networkRadio, value int) error {
				writes <- value
				select {
				case <-release:
					state[radio] = value
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		},
	}
	antes := r.quickCanvas(image.Rectangle{})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := r.touchQuick(ctx, quickAirplane.Min); err != nil {
		t.Fatal(err)
	}
	if !r.wifiRadioBusy {
		t.Fatal("o rádio deve ficar ocupado até a confirmação do estado")
	}
	if len(frames) != 1 {
		t.Fatalf("o primeiro quadro de espera não foi desenhado: %d quadros", len(frames))
	}
	select {
	case value := <-writes:
		if value != 0 {
			t.Fatalf("modo avião deveria ligar com valor 0, veio %d", value)
		}
	case <-ctx.Done():
		t.Fatal("o ajuste do rádio não começou")
	}
	if err := r.touchQuick(ctx, quickAirplane.Min); err != nil {
		t.Fatal(err)
	}
	select {
	case value := <-writes:
		t.Fatalf("o segundo toque deveria estar indisponível, mas escreveu %d", value)
	case <-time.After(50 * time.Millisecond):
	}
	if err := r.touchQuick(ctx, quickWiFi.Min); err != nil {
		t.Fatal(err)
	}
	select {
	case <-scans:
		t.Fatal("a busca de redes não pode começar durante o ajuste do rádio")
	case <-time.After(50 * time.Millisecond):
	}
	if r.settings != settingsQuick {
		t.Fatalf("o painel deve continuar aberto durante o ajuste: ajustes=%v", r.settings)
	}

	texto := "Ajustando…"
	x, baseline := quickAirplane.Min.X+96, quickAirplane.Min.Y+95
	referencia := blank()
	write(referencia, style.settingsDetail, x, baseline, texto, color.Gray{Y: 102})
	area := image.Rect(x, baseline-34, x+190, baseline+12)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if frames[0].GrayAt(x, y) != referencia.GrayAt(x, y) {
				t.Fatalf("o primeiro quadro não mostra %q indisponível em (%d,%d)", texto, x, y)
			}
		}
	}
	igual := true
	for y := area.Min.Y; y < area.Max.Y && igual; y++ {
		for x := area.Min.X; x < area.Max.X && igual; x++ {
			igual = frames[0].GrayAt(x, y) == antes.GrayAt(x, y)
		}
	}
	if igual {
		t.Fatal("o controle ocupado ficou idêntico ao controle anterior")
	}

	close(release)
	select {
	case result := <-r.wifiWork:
		if err := r.finishWiFiWork(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("o ajuste do rádio não terminou")
	}
	if r.wifiRadioBusy || r.network.state[wirelessRadio] != 0 {
		t.Fatalf("o controle deve sair do ajuste com o modo avião ligado: ocupado=%t estado=%v", r.wifiRadioBusy, r.network.state)
	}
}

func TestToqueWiFiDuranteAjusteNaoAbreConexao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	writeStarted := make(chan struct{}, 1)
	writeDone := make(chan error, 1)
	state := [2]int{0, 1}
	r := reader{
		settings: settingsQuick, style: style, labels: translations["pt"], panel: &quickTestDisplay{}, shelf: &shelf{},
		network: &deviceNetwork{
			state: state,
			read: func(_ context.Context, radio networkRadio) (int, error) {
				return state[radio], nil
			},
			write: func(ctx context.Context, radio networkRadio, value int) error {
				writeStarted <- struct{}{}
				select {
				case <-release:
					state[radio] = value
					writeDone <- nil
					return nil
				case <-ctx.Done():
					writeDone <- ctx.Err()
					return ctx.Err()
				}
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := r.touchQuick(ctx, quickAirplane.Min); err != nil {
		t.Fatal(err)
	}
	select {
	case <-writeStarted:
	case <-ctx.Done():
		t.Fatal("o ajuste para desligar o modo avião não começou")
	}
	if !r.wifiRadioBusy {
		t.Fatal("o rádio deve ficar ocupado até a confirmação do estado")
	}
	if err := r.touchQuick(ctx, quickWiFi.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsQuick {
		t.Fatalf("o toque no Wi-Fi não pode abrir Conexão durante o ajuste: ajustes=%v", r.settings)
	}
	if !r.wifiRadioBusy {
		t.Fatal("o toque no Wi-Fi cancelou a ocupação do rádio")
	}
	select {
	case err := <-writeDone:
		t.Fatalf("o toque no Wi-Fi cancelou a escrita do rádio: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	select {
	case result := <-r.wifiWork:
		if err := r.finishWiFiWork(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("o ajuste do rádio não terminou")
	}
	if r.wifiRadioBusy || r.network.state[wirelessRadio] != 1 {
		t.Fatalf("o ajuste deve terminar com o modo avião desligado: ocupado=%t estado=%v", r.wifiRadioBusy, r.network.state)
	}
}

func TestPainelRapidoPodeCancelarAntesDeAbrir(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &quickTestDisplay{}
	lookup := make(chan struct{})
	r := reader{style: style, labels: translations["pt"], panel: panel, reading: true, book: &book{}, pages: []page{{}},
		deviceOptions: deviceOptions{QuickControlsOpened: true},
		network: &deviceNetwork{state: [2]int{-1, -1}, read: func(ctx context.Context, _ networkRadio) (int, error) {
			select {
			case <-lookup:
				return 1, nil
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}},
	}
	if err := r.touchQuickHandle(ctx, image.Pt(20, 44)); err != nil {
		t.Fatal(err)
	}
	if err := r.touchQuickHandle(ctx, image.Pt(width/2, 44)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(panel.regions, []image.Rectangle{readingQuickStrip, quickPendingArea}) || len(panel.renders) != 0 || r.settings != settingsQuickPending {
		t.Fatal("a sondagem não deve abrir o painel antes da resposta")
	}
	pending := r.quickProbe
	if err := r.touchSettings(ctx, image.Pt(width/2, height/2)); err != nil {
		t.Fatal(err)
	}
	close(lookup)
	select {
	case result := <-pending:
		if err := r.finishQuickProbe(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("sondagem cancelada não encerrou")
	}
	if r.settings != settingsClosed || r.quickProbe != nil || len(panel.renders) != 0 ||
		!slices.Equal(panel.regions, []image.Rectangle{readingQuickStrip, quickPendingArea, readingQuickStrip}) {
		t.Fatal("uma sondagem cancelada não deve reabrir os controles")
	}
}

func TestPainelRapidoReabreMesmoComToquesDuranteASondagem(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	defer close(release)
	panel := &quickTestDisplay{}
	r := reader{style: style, labels: translations["pt"], panel: panel, reading: true, book: &book{}, pages: []page{{}},
		settings: settingsQuick, deviceOptions: deviceOptions{PortraitLock: true},
		network: &deviceNetwork{state: [2]int{1, 1}, read: func(context.Context, networkRadio) (int, error) {
			<-release
			return 0, nil
		}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	tap := func(point image.Point) {
		t.Helper()
		if exit, err := r.touch(ctx, point); exit || err != nil {
			t.Fatalf("toque em %v: saída %t, erro %v", point, exit, err)
		}
	}
	tap(quickClose.Min)
	handle := image.Pt(width/2, 44)
	tap(handle)
	tap(handle)
	pending := r.quickProbe
	for range 3 {
		tap(handle)
	}
	if r.settings != settingsQuickPending || pending == nil || r.quickProbe != pending {
		t.Fatal("tocar de novo na alça cancelou ou reiniciou a abertura")
	}
	select {
	case result := <-pending:
		if err := r.finishQuickProbe(context.Background(), result, true); err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("a abertura ficou esperando uma consulta que não respondeu")
	}
	if r.settings != settingsQuick || r.network.state != [2]int{1, 1} || !r.deviceOptions.PortraitLock {
		t.Fatalf("painel não reabriu com a trava e o último estado conhecido: estado=%d, rede=%v", r.settings, r.network.state)
	}
}

func TestPainelRapidoPrimeiroQuadroUsaEstadoAtual(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &quickTestDisplay{}
	release := make(chan struct{})
	r := reader{style: style, labels: translations["pt"], panel: panel, shelf: &shelf{},
		network: &deviceNetwork{state: [2]int{-1, -1}, read: func(ctx context.Context, _ networkRadio) (int, error) {
			select {
			case <-release:
				return 1, nil
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}},
	}
	if err := r.openQuick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(panel.renders) != 0 || !slices.Equal(panel.regions, []image.Rectangle{quickPendingArea}) {
		t.Fatal("a abertura deve responder na alça antes de mostrar os controles com o estado atual")
	}
	close(release)
	select {
	case result := <-r.quickProbe:
		if err := r.finishQuickProbe(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("sondagem não respondeu")
	}
	if len(panel.renders) != 1 || r.settings != settingsQuick || r.network.state != [2]int{1, 1} {
		t.Fatalf("primeiro quadro sem o estado da sondagem: telas=%d, estado=%v", len(panel.renders), r.network.state)
	}
}

func TestPainelRapidoNaoAbreQuandoTelaEstaIndisponivel(t *testing.T) {
	r := reader{settings: settingsQuickPending}
	if err := r.finishQuickProbe(context.Background(), quickDeviceSnapshot{target: settingsQuick}, false); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsClosed {
		t.Fatal("a sondagem não deve abrir os controles com a tela indisponível")
	}
}

func TestDicaDosControlesRapidosPersisteAteUsarPainel(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	prefs := readerPreferences{AutoSync: true, Reading: defaultReadingOptions}
	r := reader{
		reading: true, pages: []page{{}}, book: &book{}, readingQuickHint: true,
		style: style, labels: translations["pt"], panel: &testDisplay{}, data: t.TempDir(),
	}
	if err := saveReaderPreferences(r.data, prefs); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := r.show(ctx, true); err != nil {
		t.Fatal(err)
	}
	before := r.screenCanvas()
	if err := r.expireQuickHandle(ctx, r.quickHandleUntil, true); err != nil {
		t.Fatal(err)
	}
	if loadReaderPreferences(r.data).Device.QuickControlsOpened || !r.quickHandleUntil.IsZero() {
		t.Fatal("a alça pode recolher, mas a dica ainda não foi aprendida")
	}
	if bytes.Equal(before.SubImage(readingQuickStrip).(*image.Gray).Pix, r.screenCanvas().SubImage(readingQuickStrip).(*image.Gray).Pix) {
		t.Fatal("a dica e a alça precisam desaparecer após o prazo")
	}
	point := image.Pt(width/2, 44)
	if err := r.touchQuickHandle(ctx, point); err != nil || !r.readingQuickHint {
		t.Fatalf("ao revelar a alça, a dica precisa reaparecer: %v", err)
	}
	if err := r.touchQuickHandle(ctx, point); err != nil || r.settings != settingsQuick {
		t.Fatalf("o segundo toque abre o painel: %v", err)
	}
	saved := loadReaderPreferences(r.data)
	if !saved.Device.QuickControlsOpened || !saved.AutoSync {
		t.Fatal("abrir o painel deve marcar a dica como aprendida e preservar a outra preferência")
	}
}

func TestAlcaDaLeituraRecolheEmCincoSegundos(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &quickTestDisplay{}
	r := reader{
		style: style, labels: translations["pt"], panel: panel,
		book: &book{}, pages: []page{{}, {}}, current: 1, reading: true,
	}
	ctx := context.Background()
	top := image.Pt(width/2, 44)
	before := time.Now()
	if _, err := r.touch(ctx, top); err != nil {
		t.Fatal(err)
	}
	deadline := r.quickHandleUntil
	if deadline.Before(before.Add(5*time.Second)) || deadline.After(time.Now().Add(5*time.Second)) {
		t.Fatalf("prazo da alça fora de cinco segundos: %v", deadline.Sub(before))
	}
	pixel := quickTab.Min.Add(image.Pt(0, quickTab.Dy()/2))
	if err := r.expireQuickHandle(ctx, deadline.Add(-time.Nanosecond), true); err != nil {
		t.Fatal(err)
	}
	if r.screenCanvas().GrayAt(pixel.X, pixel.Y) != ink || len(panel.regions) != 1 {
		t.Fatal("a alça deve continuar visível até o prazo")
	}
	if err := r.expireQuickHandle(ctx, deadline, true); err != nil {
		t.Fatal(err)
	}
	if r.screenCanvas().GrayAt(pixel.X, pixel.Y) != white || r.settings != settingsClosed || r.current != 1 {
		t.Fatal("a alça deve sumir mantendo a página atual")
	}
	if !slices.Equal(panel.regions, []image.Rectangle{readingQuickStrip, readingQuickStrip}) {
		t.Fatalf("a expiração deve atualizar só a margem superior: %v", panel.regions)
	}

	r.panel = &testDisplay{}
	if _, err := r.touch(ctx, top); err != nil {
		t.Fatal(err)
	}
	deadline = r.quickHandleUntil
	if _, err := r.touch(ctx, top); err != nil {
		t.Fatal(err)
	}
	if err := r.expireQuickHandle(ctx, deadline, true); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsQuick || r.current != 1 {
		t.Fatal("o painel aberto deve continuar disponível")
	}
}

func TestAlcaDaBibliotecaRecolheSemFecharBiblioteca(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &quickTestDisplay{}
	r := reader{
		style: style, labels: translations["pt"], panel: panel,
		shelf: &shelf{}, saved: -1, readingQuickHint: true,
	}
	ctx := context.Background()
	point := image.Pt(width/2, quickTab.Min.Y+quickTab.Dy()/2)
	pixel := image.Pt(quickTab.Min.X, point.Y)
	initial := r.screenCanvas().GrayAt(pixel.X, pixel.Y)
	if initial == ink {
		t.Fatal("a Biblioteca deve começar com a alça recolhida")
	}
	if _, err := r.touch(ctx, point); err != nil {
		t.Fatal(err)
	}
	if r.screenCanvas().GrayAt(pixel.X, pixel.Y) != ink || r.settings != settingsClosed {
		t.Fatal("o primeiro toque deve revelar a alça mantendo a Biblioteca aberta")
	}
	if err := r.expireQuickHandle(ctx, r.quickHandleUntil, true); err != nil {
		t.Fatal(err)
	}
	if r.screenCanvas().GrayAt(pixel.X, pixel.Y) != initial || !r.readingQuickHint || r.settings != settingsClosed {
		t.Fatal("ao recolher a alça, a Biblioteca e a dica da primeira leitura precisam ser preservadas")
	}
	if !slices.Equal(panel.regions, []image.Rectangle{readingQuickStrip, readingQuickStrip}) {
		t.Fatalf("a revelação e o recolhimento precisam atualizar só a margem superior: %v", panel.regions)
	}
}

func TestAlcaExpiraComTelaIndisponivel(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now()
	panel := &quickTestDisplay{}
	r := reader{
		style: style, labels: translations["pt"], book: &book{}, pages: []page{{}}, panel: panel,
		reading: true, readingQuickHint: true, quickHandleUntil: deadline,
	}
	ctx := context.Background()
	if err := r.expireQuickHandle(ctx, deadline, false); err != nil {
		t.Fatal(err)
	}
	if r.readingQuickHint || !r.quickHandleUntil.IsZero() || !r.quickHandleRedraw || len(panel.regions) != 0 {
		t.Fatal("a expiração deve recolher a alça e aguardar disponibilidade antes de redesenhar")
	}
	if err := r.expireQuickHandle(ctx, deadline.Add(time.Second), true); err != nil {
		t.Fatal(err)
	}
	if r.quickHandleRedraw || !slices.Equal(panel.regions, []image.Rectangle{readingQuickStrip}) {
		t.Fatalf("a margem deve ser redesenhada na primeira oportunidade: %v", panel.regions)
	}
}

func TestAtualizacoesParciaisAcionamLimpezaPeriodica(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &quickTestDisplay{}
	r := reader{style: style, labels: translations["pt"], panel: panel, book: &book{}, saved: -1}
	for range partialRefreshLimit + 1 {
		if err := r.redrawArea(context.Background(), readingQuickStrip); err != nil {
			t.Fatal(err)
		}
	}
	if len(panel.regions) != partialRefreshLimit || !slices.Equal(panel.renders, []bool{true}) || r.refreshes != 0 {
		t.Fatalf("parciais=%d, quadros completos=%v, contador=%d", len(panel.regions), panel.renders, r.refreshes)
	}
}

func TestSincronizarNosAjustesRespeitaPareamentoEVinculo(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	device := pairedDevice{
		Token: "teste", DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef",
		BookSecret: strings.Repeat("ab", 32),
	}
	volume := &book{title: "Livro de teste", chapters: []chapter{{}}, partialKey: strings.Repeat("ba", 16)}
	key, err := integrationBookKey(volume.partialKey, device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name                 string
		reading, paired      bool
		known, linked, stale bool
		offline              bool
		enabled              bool
	}{
		{name: "biblioteca sem pareamento"},
		{name: "leitura sem pareamento", reading: true},
		{name: "vínculo desconhecido", reading: true, paired: true},
		{name: "livro sem vínculo", reading: true, paired: true, known: true},
		{name: "vínculo de outra conta", reading: true, paired: true, known: true, linked: true, stale: true},
		{name: "livro vinculado", reading: true, paired: true, known: true, linked: true, enabled: true},
		{name: "livro vinculado com rede desconhecida", reading: true, paired: true, known: true, linked: true, offline: true},
		{name: "biblioteca pareada sem vínculos", paired: true, enabled: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &integrationSync{statePath: filepath.Join(t.TempDir(), "conta.json")}
			if test.paired {
				client.device = device
			}
			if test.known {
				client.links = editionLinks{path: pairingCachePath(client.statePath, device, "vinculos"), books: map[string]bool{key: test.linked}}
			}
			if test.stale {
				client.links.path += ".outra-conta"
			}
			r := reader{
				style: style, labels: translations["pt"], book: volume, reading: test.reading,
				pages: []page{{}}, settings: settingsQuick, integrationSync: client, saved: -1,
				network: &deviceNetwork{state: [2]int{1, 1}, connected: 1},
			}
			if test.offline {
				r.network.connected = -1
			}
			if r.quickSyncAvailable() != test.enabled {
				t.Fatalf("botão deveria estar habilitado: %v", test.enabled)
			}
			_, sync, _, _ := r.quickActions()
			probe := image.Pt(sync.Min.X+16, sync.Min.Y+16)
			frame := r.quickCanvas(image.Rectangle{})
			if test.enabled {
				if frame.GrayAt(probe.X, probe.Y) != ink {
					t.Fatal("botão habilitado deve ter o preenchimento da ação principal")
				}
				return
			}
			if frame.GrayAt(probe.X, probe.Y) != white || !bytes.Equal(frame.Pix, r.quickCanvas(sync).Pix) {
				t.Fatal("botão desativado deve ficar claro e ignorar a aparência de toque")
			}
			if err := r.touchQuick(context.Background(), sync.Min); err != nil {
				t.Fatal(err)
			}
			if r.settings != settingsQuick || r.manualSync != nil || !r.lastSyncAt.IsZero() {
				t.Fatal("o toque desativado iniciou uma ação")
			}
			for code, labels := range translations {
				r.labels = labels
				if notice := r.quickNotice(); notice == "" || !r.quickDetailsArea().Empty() {
					t.Errorf("o motivo deve aparecer inteiro em %s: %q", code, notice)
				}
			}
		})
	}
}

func TestViradaNaBordaDoTextoRecolheAlcaEDica(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	var frame *image.Gray
	panel := &testDisplay{inspect: func(canvas *image.Gray) { frame = canvas }}
	r := reader{
		reading: true, pages: make([]page, 2), book: &book{}, readingQuickHint: true,
		style: style, labels: translations["pt"], panel: panel, data: t.TempDir(),
	}
	r.position = filepath.Join(r.data, "livro.json")
	ctx := context.Background()
	if err := r.show(ctx, true); err != nil {
		t.Fatal(err)
	}
	marginPixels := func(canvas *image.Gray) []byte {
		return canvas.Pix[:canvas.PixOffset(0, bodyArea.Min.Y)]
	}
	withHint := bytes.Clone(marginPixels(frame))
	tap := func(x, y, wantPage int, visible bool) {
		t.Helper()
		frame = nil
		point := image.Pt(x, y)
		if exit, err := r.touch(ctx, point); exit || err != nil {
			t.Fatalf("toque em %v: saída %t, erro %v", point, exit, err)
		}
		if r.settings != settingsClosed || r.current != wantPage {
			t.Fatalf("toque em %v: painel %d, página %d, esperava %d", point, r.settings, r.current, wantPage)
		}
		timed := !r.quickHandleUntil.IsZero()
		if frame == nil || r.readingQuickHint != visible || timed != visible {
			t.Fatalf("toque em %v: esperava quadro atualizado com alça e dica visíveis=%t", point, visible)
		}
		if bytes.Equal(marginPixels(frame), withHint) != visible {
			t.Fatalf("toque em %v: margem renderizada não corresponde à visibilidade esperada", point)
		}
	}
	// O primeiro pixel do texto vira a página mesmo com a dica da primeira leitura.
	tap(width/3, bodyArea.Min.Y, 1, false)
	if frame.GrayAt(quickTab.Min.X, quickTab.Min.Y+quickTab.Dy()/2) != white {
		t.Fatal("a alça permaneceu desenhada após o avanço")
	}
	clean := bytes.Clone(marginPixels(frame))
	// O último pixel da margem revela a alça, sem consumir a próxima virada.
	tap(width/2, bodyArea.Min.Y-1, 1, true)
	tap(width/3-1, bodyArea.Min.Y, 0, false)
	if !bytes.Equal(marginPixels(frame), clean) {
		t.Fatal("a margem não voltou ao estado limpo após o retorno")
	}
}

func quickControlsTestReader(t *testing.T) *reader {
	t.Helper()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	return &reader{settings: settingsQuick, saved: -1, reading: true, book: &book{}, pages: []page{{}}, style: style, labels: translations["pt"], panel: &testDisplay{}}
}

func toqueRapido(t *testing.T, r *reader, point image.Point) {
	t.Helper()
	if err := r.touchQuick(context.Background(), point); err != nil {
		t.Fatal(err)
	}
}

func TestControlesRapidosLuzRespeitaDisponibilidade(t *testing.T) {
	_, increase, track := lightControls(quickLight)
	center := image.Pt(track.Min.X+track.Dx()/2, track.Min.Y+track.Dy()/2)
	levelPoints := []image.Point{increase.Min, center}
	novoReader := func(level, auto int) (*reader, *int) {
		writes := new(int)
		r := quickControlsTestReader(t)
		r.lighting = &deviceLighting{
			level: level, auto: auto,
			read: func(_ context.Context, property lightProperty) (int, error) {
				if property == frontlightAuto {
					return auto, nil
				}
				return level, nil
			},
			write: func(_ context.Context, property lightProperty, value int) error {
				*writes++
				if property == frontlightAuto {
					auto = value
				} else {
					level = value
				}
				return nil
			},
		}
		return r, writes
	}
	trilhoVisivel := func(r *reader) bool {
		return r.quickCanvas(image.Rectangle{}).GrayAt(center.X, center.Y) != white
	}
	for _, tc := range []struct {
		nome          string
		level, auto   int
		bloqueio      []image.Point
		permitido     image.Point
		trilho, gesto bool
	}{
		{"nível e automático indisponíveis", -1, -1, append(levelPoints, quickAuto.Min), image.Point{}, false, true},
		{"nível indisponível não bloqueia o automático", -1, 0, levelPoints, quickAuto.Min, false, false},
		{"automático indisponível não bloqueia o nível", 10, -1, []image.Point{quickAuto.Min}, increase.Min, true, false},
	} {
		t.Run(tc.nome, func(t *testing.T) {
			r, writes := novoReader(tc.level, tc.auto)
			for _, point := range tc.bloqueio {
				toqueRapido(t, r, point)
			}
			if tc.gesto {
				if consumed, err := r.settingsGesture(context.Background(), image.Pt(track.Min.X+8, center.Y), image.Pt(track.Min.X+40, center.Y)); consumed || err != nil {
					t.Fatalf("gesto na faixa indisponível: consumido=%t erro=%v", consumed, err)
				}
			}
			if *writes != 0 || trilhoVisivel(r) != tc.trilho {
				t.Fatalf("controle bloqueado: %d escritas, trilho visível=%t", *writes, trilhoVisivel(r))
			}
			if tc.permitido != (image.Point{}) {
				toqueRapido(t, r, tc.permitido)
				if *writes != 1 {
					t.Fatalf("controle disponível ficou bloqueado: %d escritas", *writes)
				}
			}
		})
	}
}

func TestControlesRapidosRadioIndisponivelNaoEscreve(t *testing.T) {
	for _, tc := range []struct {
		nome  string
		valor int
		erro  error
	}{
		{"serviço indisponível", 0, errors.New("serviço indisponível")},
		{"tempo esgotado", 0, context.DeadlineExceeded},
		{"valor fora da faixa", 2, nil},
	} {
		t.Run(tc.nome, func(t *testing.T) {
			writes, scans := 0, 0
			r := quickControlsTestReader(t)
			r.network = &deviceNetwork{
				state: [2]int{-1, -1},
				read:  func(context.Context, networkRadio) (int, error) { return tc.valor, tc.erro },
				write: func(context.Context, networkRadio, int) error { writes++; return nil },
				scan:  func(context.Context) ([]wifiNetwork, error) { scans++; return nil, nil },
			}
			r.network.refresh(context.Background())
			if r.network.state != [2]int{-1, -1} {
				t.Fatalf("leitura inválida não virou indisponível: %v", r.network.state)
			}
			toqueRapido(t, r, quickAirplane.Min)
			toqueRapido(t, r, quickWiFi.Min)
			if writes != 0 || scans != 0 {
				t.Fatalf("rádio indisponível: %d escritas, %d buscas", writes, scans)
			}
		})
	}
}

func TestControlesRapidosBluetoothIndisponivelNaoEscreve(t *testing.T) {
	for _, tc := range []struct {
		valor    int
		airplane bool
	}{
		{-1, false},
		{1, true},
	} {
		nome := "leitura indisponível"
		if tc.airplane {
			nome = "modo avião ligado"
		}
		t.Run(nome, func(t *testing.T) {
			writes := 0
			r := quickControlsTestReader(t)
			wireless := 1
			if tc.airplane {
				wireless = 0
			}
			r.network = &deviceNetwork{state: [2]int{wireless, 1}}
			r.bluetooth = &deviceBluetooth{value: tc.valor, write: func(context.Context, int) error { writes++; return nil }}
			toqueRapido(t, r, quickBluetooth.Min)
			if writes != 0 {
				t.Fatalf("Bluetooth indisponível escreveu %d vez(es)", writes)
			}
		})
	}
}

func TestControlesRapidosVolumeSoExisteComLeituraValida(t *testing.T) {
	novoReader := func(level int, airplane bool) (*reader, *int) {
		writes := new(int)
		wireless := 1
		if airplane {
			wireless = 0
		}
		r := quickControlsTestReader(t)
		r.network = &deviceNetwork{state: [2]int{wireless, 1}}
		r.volume = &deviceVolume{
			level: level,
			read:  func(context.Context) (int, error) { return level, nil },
			write: func(_ context.Context, value int) error {
				*writes++
				level = value
				return nil
			},
		}
		r.volume.refresh(context.Background(), r.airplane())
		return r, writes
	}
	for _, tc := range []struct {
		level    int
		airplane bool
	}{
		{-1, false},
		{101, false},
		{20, true},
	} {
		nome := "leitura indisponível"
		if tc.level == 101 {
			nome = "valor fora da faixa"
		} else if tc.airplane {
			nome = "modo avião ligado"
		}
		t.Run(nome, func(t *testing.T) {
			r, writes := novoReader(tc.level, tc.airplane)
			if r.quickVolumeOffset() != 0 {
				t.Fatalf("volume ficou visível com deslocamento %d", r.quickVolumeOffset())
			}
			toqueRapido(t, r, volumeUp.Min)
			if *writes != 0 {
				t.Fatalf("volume indisponível escreveu %d vez(es)", *writes)
			}
		})
	}
	t.Run("leitura válida fora do modo avião", func(t *testing.T) {
		r, writes := novoReader(20, false)
		if r.quickVolumeOffset() == 0 {
			t.Fatal("volume válido não apareceu nos controles rápidos")
		}
		toqueRapido(t, r, volumeUp.Min)
		if *writes != 1 {
			t.Fatalf("volume válido ficou bloqueado: %d escritas", *writes)
		}
	})
}
