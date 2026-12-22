package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/jfreymuth/pulse/proto"
)

func trackWAV(seconds int) []byte {
	size := seconds * 16000
	b := make([]byte, 44+size)
	copy(b, "RIFF")
	copy(b[8:], "WAVEfmt ")
	copy(b[36:], "data")
	for offset, value := range map[int]int{4: 36 + size, 16: 16, 20: 0x10001, 24: 8000, 28: 16000, 32: 0x100002, 40: size} {
		binary.LittleEndian.PutUint32(b[offset:], uint32(value))
	}
	for i := 44; i < len(b); i++ {
		b[i] = byte((i - 44) / 16000)
	}
	return b
}

func TestAudiolivrosPosicaoPorFaixa(t *testing.T) {
	ctx := context.Background()
	dir, pos := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Livro"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Livro/01.wav", "Livro/02.WAV", "Livro/03.aax", "Livro/04.m4b", ".oculta.wav", "texto.epub"} {
		if err := os.WriteFile(filepath.Join(dir, name), trackWAV(20), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "Livro/01.wav"), filepath.Join(dir, "link.wav")); err != nil {
		t.Fatal(err)
	}
	load := func() []audioTrack {
		tracks, err := audioTracks(ctx, dir, pos)
		if err != nil || len(tracks) != 2 {
			t.Fatal(tracks, err)
		}
		return tracks
	}
	first := load()[0]
	fail := func(_ context.Context, _ string, p audioPCM, report func(int64) error) error {
		if p.length != 320000 || p.channels != 1 || p.rate != 8000 {
			t.Fatal(p)
		}
		if err := report(11 * p.bytesPerSecond()); err != nil {
			t.Fatal(err)
		}
		if load()[0].position != 11*time.Second {
			t.Error("sem posição intermediária")
		}
		if err := report(13 * p.bytesPerSecond()); err != nil {
			t.Fatal(err)
		}
		return errAudioRoute
	}
	if err := playTrack(ctx, dir, first, "", fail, func(time.Duration) {}); err != errAudioRoute {
		t.Fatal(err)
	}
	list := load()
	if list[0].position != 13*time.Second || list[1].position != 0 {
		t.Fatal(list)
	}
	resume := func(_ context.Context, _ string, p audioPCM, _ func(int64) error) error {
		b := make([]byte, 2)
		if _, err := io.ReadFull(p.samples, b); err != nil || b[0] != 13 || p.length != 7*p.bytesPerSecond() {
			t.Fatal("retomada", p, b, err)
		}
		return nil
	}
	if err := playTrack(ctx, dir, list[0], "", resume, func(time.Duration) {}); err != nil {
		t.Fatal(err)
	}
	if load()[0].position != 0 {
		t.Fatal("posição ao concluir")
	}
	if err := os.WriteFile(filepath.Join(dir, first.file), trackWAV(10), 0600); err != nil {
		t.Fatal(err)
	}
	if err := playTrack(ctx, dir, first, "", resume, func(time.Duration) {}); err != errAudioFile {
		t.Fatal("troca de arquivo", err)
	}
}

func TestAudiolivrosWAVInvalido(t *testing.T) {
	for _, offset := range []int{0, 8, 20, 22, 32, 34, 40} {
		b := trackWAV(1)
		b[offset] = 255
		if _, err := readWAV(bytes.NewReader(b), int64(len(b))); err == nil {
			t.Fatal(offset)
		}
	}
}

func TestFonesParearEReconectar(t *testing.T) {
	const adapter dbus.ObjectPath = "/org/bluez/hci0"
	const device dbus.ObjectPath = "/org/bluez/hci0/dev_00_11_22_33_44_55"
	v := dbus.MakeVariant
	props := map[string]dbus.Variant{"Adapter": v(adapter), "Paired": v(false), "Connected": v(false), "Alias": v("Fone"), "Address": v("00:11:22:33:44:55"), "UUIDs": v([]string{audioSinkUUID})}
	tree := bluezTree{adapter: {bluezAdapter: {"Powered": v(true)}}, device: {bluezDevice: props}}
	var methods []string
	ctx := context.Background()
	call := bluezCall(func(ctx context.Context, path dbus.ObjectPath, method string, args ...any) *dbus.Call {
		switch method {
		case "org.freedesktop.DBus.ObjectManager.GetManagedObjects":
			return &dbus.Call{Body: []any{tree}}
		case bluezDevice + ".Pair":
			props["Paired"] = v(true)
		case bluezDevice + ".ConnectProfile":
			if len(args) != 1 || args[0] != audioSinkUUID {
				t.Fatal(args)
			}
			props["Connected"] = v(true)
		default:
			t.Fatal("operação inesperada", method)
		}
		if path != device {
			t.Fatal(path)
		}
		methods = append(methods, method)
		return &dbus.Call{}
	})
	list, err := call.headphones(ctx, false, headphone{})
	if err != nil || len(list) != 1 || list[0].paired || list[0].route {
		t.Fatal(list, err)
	}
	list, err = call.headphones(ctx, false, list[0])
	if err != nil || len(list) != 1 || !list[0].connected || !list[0].paired || list[0].route {
		t.Fatal(list, err)
	}
	props["Connected"] = v(false)
	if _, err := call.headphones(ctx, false, list[0]); err != nil {
		t.Fatal(err)
	}
	props["Paired"] = v(false)
	if _, err := call.headphones(ctx, false, list[0]); err != errHeadphones {
		t.Fatal("pareou novamente sem pedir", err)
	}
	if !slices.Equal(methods, []string{bluezDevice + ".Pair", bluezDevice + ".ConnectProfile", bluezDevice + ".ConnectProfile"}) {
		t.Fatal(methods)
	}
}

func TestFonesPerfilEIdentidade(t *testing.T) {
	for _, test := range []struct {
		name, profile string
		ok            bool
	}{
		{"bluez_output.00_11_22_33_44_55.a2dp_sink", "", true},
		{"bluez_sink.00_11_22_33_44_55", "a2dp", true},
		{"bluez_output.00_11_22_33_44_55.a2dp_sink", "hfp", false},
		{"bluez_output.00_11_22_33_44_55", "", false},
		{"bluez_output.fone.a2dp_sink", "", false},
		{"alsa_output.00_11_22_33_44_55", "a2dp", false},
	} {
		s := &proto.GetSinkInfoReply{SinkName: test.name}
		if test.profile != "" {
			s.Properties = proto.PropList{"bluetooth.protocol": proto.PropListString(test.profile)}
		}
		if (a2dpAddress(s) == "00:11:22:33:44:55") != test.ok {
			t.Error(test)
		}
	}
	if conf := pulseStreamConfig(12, audioPCM{rate: 44100, channels: 2}); !conf.NoMove || conf.SinkIndex != 12 {
		t.Fatal(conf)
	}
	t.Setenv("PULSE_SERVER", "tcp:example.invalid")
	if pulseSocket(context.Background()) != "" {
		t.Error("aceitou servidor remoto")
	}
}

func TestAudiolivrosTelaEPausa(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	dir, pos := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Faixa.wav"), trackWAV(10), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	r := reader{settings: settingsReady, style: style, labels: translations["pt"], panel: &testDisplay{}}
	r.audio = audioLibrary{dir: dir, positions: pos, probe: func(context.Context, bool, headphone) audioProbe {
		return audioProbe{phones: []headphone{{address: "A", route: true}, {address: "B", route: true}}}
	}, output: func(ctx context.Context, address string, p audioPCM, report func(int64) error) error {
		if address != "B" {
			return errors.New("saída incorreta")
		}
		if err := report(3 * p.bytesPerSecond()); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}}
	tap := func(area image.Rectangle) {
		if err := r.touchSettings(ctx, area.Min); err != nil {
			t.Fatal(err)
		}
	}
	finish := func() {
		select {
		case res := <-r.audio.done:
			r.finishAudio(res)
		case <-time.After(2 * time.Second):
			t.Fatal("sem resposta")
		}
	}
	tap(settingsBluetoothArea)
	finish()
	tap(settingsRow(1))
	finish()
	if r.settings != settingsHeadphones || r.audio.selected.route {
		t.Fatal("saída escolhida sem ação explícita")
	}
	tap(settingsRow(2))
	if r.settings != settingsAudiobooks || r.audio.selected.address != "B" {
		t.Fatal("segunda saída")
	}
	tap(settingsRow(1))
	select {
	case d := <-r.audio.progress:
		if err := r.audioProgress(ctx, d); err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("sem andamento")
	}
	tap(settingsRow(1))
	if r.audio.done != nil || r.audio.tracks[0].position != 3*time.Second {
		t.Fatal("pausa", r.audio.tracks)
	}
	tap(settingsRow(1))
	r.closeAudio()
	if r.settings != settingsClosed || r.audio.done != nil {
		t.Fatal("saída USB")
	}
	list, err := audioTracks(ctx, dir, pos)
	if err != nil || list[0].position < 3*time.Second {
		t.Fatal(list, err)
	}
}

func TestFonesVoltarAoKindle(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, automatic := range []bool{true, false} {
		r := reader{settings: settingsHeadphones, style: style, automatic: automatic, labels: translations["pt"], panel: &testDisplay{}}
		tap := func(area image.Rectangle, wantExit bool) {
			exit, err := r.touch(context.Background(), area.Min)
			if exit != wantExit || err != nil || r.automatic != automatic {
				t.Fatalf("saída %v, erro %v, automático %v", exit, err, r.automatic)
			}
		}
		tap(audioKindle, false)
		if r.settings != settingsKindleAudio {
			t.Fatal("faltou confirmação")
		}
		tap(settingsCancelButton, false)
		tap(audioKindle, false)
		r.readingPending = true
		r.position = t.TempDir()
		r.saved = -1
		r.pages = []page{{start: anchor{Chapter: "teste"}}}
		tap(settingsConfirmButton, false)
		if r.settingsNotice != r.labels.saveFailed {
			t.Fatal("não bloqueou saída")
		}
		r.position = filepath.Join(t.TempDir(), "posicao")
		tap(settingsConfirmButton, true)
		if r.readingPending {
			t.Fatal("saída sem gravar posição")
		}
	}
}

func TestAudiolivrosPosicaoInvalidaNaoInterrompeCatalogo(t *testing.T) {
	ctx := context.Background()
	dir, pos := t.TempDir(), t.TempDir()
	for _, name := range []string{"01.wav", "02.wav", "03.wav"} {
		if err := os.WriteFile(filepath.Join(dir, name), trackWAV(2), 0600); err != nil {
			t.Fatal(err)
		}
	}
	tracks, err := audioTracks(ctx, dir, pos)
	if err != nil || len(tracks) != 3 {
		t.Fatal(tracks, err)
	}
	if err := tracks[2].save(time.Second); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"abc", "-1", "31536000001", string(bytes.Repeat([]byte{'0'}, 128))} {
		if err := os.WriteFile(tracks[1].bookmark, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		list, err := audioTracks(ctx, dir, pos)
		if err != errAudioPosition || len(list) != 3 || list[1].position != 0 || list[2].position != time.Second {
			t.Fatalf("a posição inválida afetou o catálogo: %v, %v", list, err)
		}
		r := reader{settings: settingsAudiobooks, labels: translations["pt"], audio: audioLibrary{active: -1, cancel: func() {}}}
		r.finishAudio(audioResult{tracks: list, err: err})
		if len(r.audio.tracks) != 3 || r.settingsNotice == "" {
			t.Fatal("faltou indicar a falha de posição mantendo as faixas disponíveis")
		}
	}

	tracks[1].position = 2 * time.Second
	if err := tracks[1].save(tracks[1].position); err != nil {
		t.Fatal(err)
	}
	current := tracks[1].position
	err = playTrack(ctx, dir, tracks[1], "", nil, func(d time.Duration) { current = d })
	if err != errAudioPositionReset || current != 0 {
		t.Fatal("posição além do fim", current, err)
	}
	list, err := audioTracks(ctx, dir, pos)
	if err != nil || len(list) != 3 || list[1].position != 0 || list[2].position != time.Second {
		t.Fatal(list, err)
	}
}
