package main

import (
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jfreymuth/pulse/proto"
)

// Somente sockets locais. Usa pactl, quando disponível, só para localizar o
// servidor de uma sessão cujo diretório de execução não foi exportado.
func pulseSocket(ctx context.Context) string {
	server := os.Getenv("PULSE_SERVER")
	if server == "" {
		for _, dir := range []string{os.Getenv("XDG_RUNTIME_DIR"), "/var/run"} {
			file := filepath.Join(dir, "pulse/native")
			if info, err := os.Stat(file); filepath.IsAbs(file) && err == nil && info.Mode()&os.ModeSocket != 0 {
				return file
			}
		}
		probe, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		cmd := exec.CommandContext(probe, "pactl", "info")
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		b, err := cmd.Output()
		if err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if path, ok := strings.CutPrefix(line, "Server String: "); ok {
					server = path
					break
				}
			}
		}
	}
	server = strings.TrimPrefix(server, "unix:")
	if !filepath.IsAbs(server) || len(strings.Fields(server)) != 1 {
		return ""
	}
	return server
}

type pulseSession struct {
	*proto.Client
	close    func()
	requests chan uint32
	stopped  chan struct{}
}

func openPulse(ctx context.Context) (*pulseSession, error) {
	socket := pulseSocket(ctx)
	if socket == "" {
		return nil, errAudioServer
	}
	d := net.Dialer{Timeout: time.Second}
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, errAudioServer
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	p := &pulseSession{&proto.Client{}, func() { stop(); conn.Close() }, make(chan uint32, 32), make(chan struct{}, 1)}
	p.Callback = func(v any) {
		switch e := v.(type) {
		case *proto.Request:
			select {
			case p.requests <- e.Length:
				return
			default:
			}
		case *proto.PlaybackStreamSuspended:
			if !e.Suspended {
				return
			}
		case *proto.PlaybackStreamKilled, *proto.PlaybackStreamMoved, *proto.Overflow, *proto.ConnectionClosed:
		default:
			return
		}
		select {
		case p.stopped <- struct{}{}:
		default:
		}
	}
	p.SetTimeout(2 * time.Second)
	p.Open(conn)
	cookie := os.Getenv("PULSE_COOKIE")
	if cookie == "" {
		cookie = filepath.Join(os.Getenv("HOME"), ".config/pulse/cookie")
	}
	auth := make([]byte, 256)
	if filepath.IsAbs(cookie) {
		if f, err := os.Open(cookie); err == nil {
			_, _ = io.ReadFull(f, auth)
			f.Close()
		}
	}
	var reply proto.AuthReply
	if p.Request(&proto.Auth{Version: p.Version(), Cookie: auth}, &reply) != nil || reply.Version.Version() < 19 {
		p.close()
		return nil, errAudioServer
	}
	p.SetVersion(reply.Version)
	if p.Request(&proto.SetClientName{Props: proto.PropList{"application.name": proto.PropListString("FlipKin Reader")}}, nil) != nil {
		p.close()
		return nil, errAudioServer
	}
	return p, nil
}

func a2dpAddress(s *proto.GetSinkInfoReply) string {
	parts := strings.Split(s.SinkName, ".")
	if len(parts) < 2 || (parts[0] != "bluez_sink" && parts[0] != "bluez_output") {
		return ""
	}
	addr := strings.ReplaceAll(parts[1], "_", ":")
	mac, err := net.ParseMAC(addr)
	if err != nil || len(mac) != 6 {
		return ""
	}
	for _, key := range []string{"api.bluez5.address", "device.string"} {
		if prop, ok := s.Properties[key]; ok && !strings.EqualFold(prop.String(), mac.String()) {
			return ""
		}
	}
	profile := false
	for _, key := range []string{"bluetooth.protocol", "api.bluez5.profile"} {
		if prop, ok := s.Properties[key]; ok {
			switch prop.String() {
			case "a2dp", "a2dp_sink", "a2dp-sink":
				profile = true
			default:
				return ""
			}
		}
	}
	if len(parts) > 2 {
		switch parts[2] {
		case "a2dp_sink", "a2dp-sink":
			profile = true
		case "headset_head_unit", "headset-head-unit", "handsfree_head_unit", "handsfree-head-unit":
			return ""
		}
	}
	if !profile {
		return ""
	}
	return strings.ToUpper(mac.String())
}

func (p *pulseSession) sinks() (map[string]*proto.GetSinkInfoReply, error) {
	var list proto.GetSinkInfoListReply
	if p.Request(&proto.GetSinkInfoList{}, &list) != nil {
		return nil, errAudioServer
	}
	byAddress := map[string]*proto.GetSinkInfoReply{}
	for _, s := range list {
		if addr := a2dpAddress(s); addr != "" {
			if _, dup := byAddress[addr]; dup {
				byAddress[addr] = nil
			} else {
				byAddress[addr] = s
			}
		}
	}
	for k, s := range byAddress {
		if s == nil {
			delete(byAddress, k)
		}
	}
	return byAddress, nil
}

func pulseStreamConfig(sink uint32, pcm audioPCM) *proto.CreatePlaybackStream {
	channels := proto.ChannelMap{proto.ChannelMono}
	if pcm.channels == 2 {
		channels = proto.ChannelMap{proto.ChannelLeft, proto.ChannelRight}
	}
	return &proto.CreatePlaybackStream{
		SinkIndex: sink, NoMove: true,
		SampleSpec: proto.SampleSpec{Format: proto.FormatInt16LE, Channels: byte(pcm.channels), Rate: uint32(pcm.rate)},
		ChannelMap: channels, ChannelVolumes: make(proto.ChannelVolumes, pcm.channels),
		BufferMaxLength: proto.Undefined, BufferTargetLength: uint32(pcm.bytesPerSecond() / 2), BufferPrebufferLength: proto.Undefined, BufferMinimumRequest: proto.Undefined,
		Properties: proto.PropList{"media.name": proto.PropListString("FlipKin Reader")},
	}
}

func audible(v proto.ChannelVolumes) bool {
	for _, level := range v {
		if level > 0 && level <= proto.VolumeMax {
			return true
		}
	}
	return false
}

// Mede o índice lido pelo servidor, descontando a fila do dispositivo. A
// quantidade enviada ao socket não prova que a faixa chegou à saída escolhida.
func (p *pulseSession) progress(stream proto.CreatePlaybackStreamReply, addr string, pcm audioPCM) (int64, error) {
	var sink proto.GetSinkInfoReply
	var input proto.GetSinkInputInfoReply
	var clock proto.GetPlaybackLatencyReply
	if p.Request(&proto.GetSinkInfo{SinkIndex: stream.SinkIndex}, &sink) != nil ||
		sink.SinkName != stream.SinkName || sink.SinkIndex != stream.SinkIndex || a2dpAddress(&sink) != addr || sink.Mute || !audible(sink.ChannelVolumes) ||
		p.Request(&proto.GetSinkInputInfo{SinkInputIndex: stream.SinkInputIndex}, &input) != nil ||
		input.SinkIndex != sink.SinkIndex || input.SinkInputIndex != stream.SinkInputIndex || input.Corked || input.Muted || !audible(input.ChannelVolumes) ||
		p.Request(&proto.GetPlaybackLatency{StreamIndex: stream.StreamIndex}, &clock) != nil {
		return 0, errAudioRoute
	}
	const pulseSinkRunning = 0
	if sink.State != pulseSinkRunning || !clock.Running || clock.Latency > 10_000_000 {
		return 0, nil
	}
	return max(int64(0), clock.ReadIndex-int64(clock.Latency)*pcm.bytesPerSecond()/1_000_000), nil
}

func playPulse(ctx context.Context, addr string, pcm audioPCM, report func(int64) error) error {
	p, err := openPulse(ctx)
	if err != nil {
		return err
	}
	defer p.close()
	sinks, err := p.sinks()
	if err != nil {
		return err
	}
	sink := sinks[addr]
	if sink == nil || sink.Mute || !audible(sink.ChannelVolumes) {
		return errAudioRoute
	}
	var stream proto.CreatePlaybackStreamReply
	if p.Request(pulseStreamConfig(sink.SinkIndex, pcm), &stream) != nil || stream.SinkIndex != sink.SinkIndex || stream.SinkName != sink.SinkName {
		return errAudioRoute
	}
	if stream.Missing > 0 {
		select {
		case p.requests <- stream.Missing:
		default:
			return errAudioRoute
		}
	}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	checked := time.Now()
	// Uma cauda de silêncio permite verificar o fluxo mesmo em trechos
	// menores que o intervalo de consulta. Nunca conta como posição ouvida.
	total := max(pcm.length, pcm.bytesPerSecond()*2)
	var sent, played int64
	buf := make([]byte, 32<<10)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.stopped:
			return errAudioRoute
		case <-ticker.C:
			n, err := p.progress(stream, addr, pcm)
			if err != nil {
				return err
			}
			if n > played && n <= sent {
				if n < pcm.length {
					if err := report(n); err != nil {
						return err
					}
				}
				played, checked = n, time.Now()
			} else if time.Since(checked) > 4*time.Second {
				return errAudioRoute
			}
		case want := <-p.requests:
			remaining := min(int64(want), total-sent)
			for remaining > 0 {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				n := min(int64(len(buf)), remaining)
				real := min(n, max(0, pcm.length-sent))
				if _, err := io.ReadFull(pcm.samples, buf[:real]); err != nil {
					return errAudioFile
				}
				clear(buf[real:n])
				if err := p.Send(stream.StreamIndex, buf[:n]); err != nil {
					return errAudioRoute
				}
				sent += n
				remaining -= n
			}
			if sent == total {
				if p.Request(&proto.DrainPlaybackStream{StreamIndex: stream.StreamIndex}, nil) != nil || played == 0 {
					return errAudioRoute
				}
				// O fluxo pode parar ou ficar mudo durante a drenagem. Ao fim,
				// Running pode já estar falso, mas a rota deve ser a mesma.
				if _, err := p.progress(stream, addr, pcm); err != nil {
					return err
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-p.stopped:
					return errAudioRoute
				default:
					return nil
				}
			}
		}
	}
}
