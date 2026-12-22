package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"
	"time"
)

type audioLibrary struct {
	dir, positions  string
	output          audioOutput
	probe           func(context.Context, bool, headphone) audioProbe
	tracks          []audioTrack
	phones          []headphone
	selected        headphone
	page, phonePage int
	active          int
	streaming       bool
	done            <-chan audioResult
	progress        <-chan time.Duration
	cancel          context.CancelFunc
}

type audioResult struct {
	tracks   []audioTrack
	probe    audioProbe
	position time.Duration
	err      error
}

func (r *reader) audioTitle() string {
	return r.pairingText("Audiolivros", "Audiobooks", "Audiolibros")
}
func (r *reader) phonesTitle() string {
	return r.pairingText("Fones Bluetooth", "Bluetooth headphones", "Auriculares Bluetooth")
}
func (r *reader) kindleForAudio() string {
	return r.pairingText("Ir ao Kindle", "Go to Kindle", "Ir al Kindle")
}

func (r *reader) kindleAudioCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	style, tr := r.listTypography(), r.pairingText
	paintSettingsHeader(canvas, style, r.phonesTitle())
	msg := tr("O Reader vai fechar. Pareie o fone nos ajustes Bluetooth do Kindle. Depois, abra o FlipKin Reader pelo KUAL. A entrada automática continua como está.", "Reader will close. Pair in Kindle Bluetooth settings, then open FlipKin Reader from KUAL. Automatic startup stays unchanged.", "Se cerrará el Reader. Empareja en los ajustes Bluetooth del Kindle y abre FlipKin Reader desde KUAL. El inicio automático no cambiará.")
	for i, line := range wrap(style.detail, msg, right-margin) {
		write(canvas, style.detail, margin, 305+55*i, line.text, ink)
	}
	centeredButton(canvas, style.ui, settingsCancelButton, r.labels.cancel, pressed == settingsCancelButton)
	primaryButton(canvas, style.ui, settingsConfirmButton, r.kindleForAudio(), pressed == settingsConfirmButton)
	paintSettingsText(canvas, style, r.settingsNotice, margin, 840, right-margin)
	return canvas
}

func (r *reader) touchKindleAudio(ctx context.Context, point image.Point) (bool, error) {
	switch {
	case point.In(settingsCancelButton):
		r.settings = settingsHeadphones
		return false, r.show(ctx, false)
	case point.In(settingsConfirmButton):
		if err := r.saveReading(); err != nil {
			r.settingsNotice = r.labels.saveFailed
			return false, r.show(ctx, false)
		}
		return true, nil
	}
	return false, nil
}

func (r *reader) audioMessage(err error) string {
	tr := r.pairingText
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return tr("Pausado.", "Paused.", "En pausa.")
	case errors.Is(err, errDiscovery) && errors.Is(err, errAudioServer):
		return tr("Use os ajustes Bluetooth do Kindle para parear. PulseAudio indisponível para reprodução.", "Pair in Kindle Bluetooth settings. PulseAudio unavailable for playback.", "Empareja en los ajustes Bluetooth del Kindle. PulseAudio no está disponible.")
	case errors.Is(err, errAudioServer):
		return tr("PulseAudio indisponível neste aparelho.", "PulseAudio is unavailable on this device.", "PulseAudio no está disponible en este dispositivo.")
	case errors.Is(err, errAudioPositionReset):
		return tr("Posição inválida. Toque na faixa para ouvir do início.", "Invalid position. Tap the track to play from the start.", "Posición no válida. Toca la pista para escuchar desde el inicio.")
	case errors.Is(err, errAudioPosition):
		return tr("Verifique o armazenamento da posição.", "Check playback position storage.", "Revisa el almacenamiento de la posición.")
	case errors.Is(err, errAudioRoute):
		return tr("Verifique a conexão e o volume do fone. Selecione a saída A2DP novamente.", "Check connection and volume. Select the A2DP output again.", "Revisa la conexión y el volumen. Vuelve a elegir la salida A2DP.")
	case errors.Is(err, errDiscovery):
		return tr("Pareie nos ajustes Bluetooth do Kindle. Volte e toque em Atualizar.", "Pair in Kindle Bluetooth settings. Come back and tap Refresh.", "Empareja en los ajustes Bluetooth del Kindle. Vuelve y toca Actualizar.")
	case errors.Is(err, errHeadphones):
		return tr("Não foi possível conectar. Confira o fone e tente novamente.", "Could not connect. Check headphones and try again.", "No se pudo conectar. Revisa los auriculares y vuelve a intentarlo.")
	default:
		return tr("Confira se o arquivo é MP3 ou WAV PCM de 16 bits.", "Check that the file is MP3 or 16-bit PCM WAV.", "Comprueba que el archivo sea MP3 o WAV PCM de 16 bits.")
	}
}

func (r *reader) startAudioWork(ctx context.Context, notice string, run func(context.Context) audioResult) error {
	a := &r.audio
	work, cancel := context.WithCancel(ctx)
	done := make(chan audioResult, 1)
	a.done, a.cancel = done, cancel
	r.settingsNotice = notice
	go func() { done <- run(work) }()
	return r.show(ctx, false)
}

func (r *reader) openAudio(ctx context.Context) error {
	r.cancelQuickProbe()
	r.settings = settingsAudiobooks
	a := &r.audio
	a.active, a.page, a.tracks = -1, 0, nil
	a.selected = headphone{}
	dir, positions := a.dir, a.positions
	return r.startAudioWork(ctx, r.pairingText("Procurando faixas…", "Looking for tracks…", "Buscando pistas…"), func(work context.Context) audioResult {
		tracks, err := audioTracks(work, dir, positions)
		return audioResult{tracks: tracks, err: err}
	})
}

func (r *reader) loadPhones(ctx context.Context, scan bool, d headphone) error {
	r.settings = settingsHeadphones
	a := &r.audio
	a.phonePage = 0
	a.phones = nil
	probe := a.probe
	tr := r.pairingText
	notice := tr("Consultando saídas…", "Checking outputs…", "Consultando salidas…")
	if scan {
		notice = tr("Procurando por 10 segundos…", "Scanning for 10 seconds…", "Buscando durante 10 segundos…")
	}
	if d.address != "" {
		notice = tr("Conectando…", "Connecting…", "Conectando…")
	}
	return r.startAudioWork(ctx, notice, func(work context.Context) audioResult {
		res := probe(work, scan, d)
		return audioResult{probe: res, err: res.err}
	})
}

func (r *reader) playAudio(ctx context.Context, index int) error {
	a := &r.audio
	t, dir, addr, output := a.tracks[index], a.dir, a.selected.address, a.output
	progress := make(chan time.Duration, 1)
	a.active, a.progress, a.streaming = index, progress, false
	return r.startAudioWork(ctx, r.pairingText("Preparando áudio…", "Preparing audio…", "Preparando audio…"), func(work context.Context) audioResult {
		current := t.position
		err := playTrack(work, dir, t, addr, output, func(d time.Duration) {
			current = d
			select {
			case progress <- d:
			default:
			}
		})
		if work.Err() != nil && err != errAudioPosition {
			err = work.Err()
		}
		return audioResult{position: current, err: err}
	})
}

func (r *reader) audioProgress(ctx context.Context, d time.Duration) error {
	a := &r.audio
	t := &a.tracks[a.active]
	redraw := !a.streaming || t.position/(10*time.Second) != d/(10*time.Second)
	t.position = d
	if !redraw || d == 0 {
		return nil
	}
	a.streaming = true
	r.settingsNotice = r.pairingText("Áudio em reprodução. Toque na faixa para pausar.", "Playing. Tap the track to pause.", "En reproducción. Toca la pista para pausar.")
	return r.show(ctx, false)
}

func (r *reader) finishAudio(result audioResult) {
	a := &r.audio
	a.cancel()
	a.cancel, a.done, a.progress = nil, nil, nil
	r.settingsNotice = r.audioMessage(result.err)
	switch {
	case a.active >= 0:
		a.tracks[a.active].position = result.position
		a.active, a.streaming = -1, false
		if result.err == nil {
			r.settingsNotice = r.pairingText("Fim da faixa.", "End of track.", "Fin de la pista.")
		}
		if result.err == errAudioRoute || result.err == errAudioServer {
			a.selected = headphone{}
		}
	case r.settings == settingsHeadphones:
		a.phones = result.probe.phones
		a.selected = headphone{}
	default:
		a.tracks = result.tracks
		if errors.Is(result.err, errAudioPosition) {
			r.settingsNotice = r.pairingText("As faixas sem posição válida começam do início.", "Tracks without a valid position start from the beginning.", "Las pistas sin una posición válida empiezan desde el inicio.")
		}
	}
}

// Ao sair durante a busca, descarta a resposta. Na reprodução aguarda a
// gravação atômica da posição para não concorrer com outra retomada.
func (r *reader) stopAudio() {
	a := &r.audio
	if a.cancel == nil {
		return
	}
	a.cancel()
	if a.active >= 0 {
		r.finishAudio(<-a.done)
		return
	}
	a.done, a.cancel = nil, nil
	r.settingsNotice = ""
}

func (r *reader) closeAudio() {
	if r.settings == settingsAudiobooks || r.settings == settingsHeadphones || r.settings == settingsKindleAudio {
		r.stopAudio()
		r.audio.selected = headphone{}
		r.audio.phones, r.audio.tracks = nil, nil
		r.settings, r.settingsNotice = settingsClosed, ""
	}
}

const audioPageSize = 5

var (
	audioKindle  = image.Rect(margin, 1240, right, 1354)
	audioScan    = image.Rect(margin, 232, 752, 374)
	audioRefresh = image.Rect(774, 232, right, 374)
)

func (r *reader) audioPages() (*int, int) {
	a := &r.audio
	if r.settings == settingsHeadphones {
		return &a.phonePage, len(a.phones)
	}
	return &a.page, len(a.tracks)
}

func (r *reader) turnAudio(ctx context.Context, delta int) error {
	page, n := r.audioPages()
	next := *page + delta
	if r.audio.done != nil || next < 0 || next*audioPageSize >= n {
		return nil
	}
	*page = next
	return r.show(ctx, false)
}

func audioTime(d time.Duration) string {
	s := int(d / time.Second)
	return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
}

func (r *reader) audioCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	style, tr := r.listTypography(), r.pairingText
	a := &r.audio
	phones := r.settings == settingsHeadphones
	page, n := r.audioPages()
	notice := r.settingsNotice
	if phones {
		paintSettingsHeader(canvas, style, r.phonesTitle())
		if a.done == nil {
			centeredButton(canvas, style.ui, audioScan, tr("Buscar fones", "Find headphones", "Buscar auriculares"), pressed == audioScan)
			centeredButton(canvas, style.ui, audioRefresh, tr("Atualizar", "Refresh", "Actualizar"), pressed == audioRefresh)
			if notice == "" {
				notice = tr("Para adicionar um fone, ative o modo de pareamento e toque em Buscar fones.", "Put headphones in pairing mode, then tap Find headphones.", "Activa el modo de emparejamiento y toca Buscar auriculares.")
			}
		}
	} else {
		paintSettingsHeader(canvas, style, r.audioTitle())
		detail := tr("Escolha a saída de áudio.", "Choose an audio output.", "Elige una salida de audio.")
		if a.selected.route {
			detail = a.selected.name + " · A2DP"
		}
		paintSettingsEntry(canvas, style, settingsRow(0), r.phonesTitle(), ellipsis(style.settingsDetail, detail, right-margin-205), iconBluetooth, pressed)
		if n == 0 && notice == "" {
			notice = tr("Copie arquivos MP3 ou WAV PCM de 16 bits para a pasta audiolivros do Reader.", "Copy MP3 or 16-bit PCM WAV files to the Reader’s audiolivros folder.", "Copia archivos MP3 o WAV PCM de 16 bits en la carpeta audiolivros del Reader.")
		}
	}
	for i := *page * audioPageSize; i < min(n, (*page+1)*audioPageSize); i++ {
		area := settingsRow(i%audioPageSize + 1)
		if phones {
			d := a.phones[i]
			detail := tr("Parear e conectar", "Pair and connect", "Emparejar y conectar")
			switch {
			case d.route:
				detail = tr("Selecionar saída A2DP", "Select A2DP output", "Elegir salida A2DP")
			case d.connected:
				detail = tr("Conectado sem A2DP · Reconectar", "Connected without A2DP · Reconnect", "Conectado sin A2DP · Reconectar")
			case d.paired:
				detail = tr("Pareado · Reconectar", "Paired · Reconnect", "Emparejado · Reconectar")
			}
			if len(d.address) >= 5 {
				detail += " · " + d.address[len(d.address)-5:]
			}
			paintSettingsEntry(canvas, style, area, strings.Join(strings.Fields(d.name), " "), detail, iconBluetooth, pressed)
		} else {
			t := a.tracks[i]
			action := tr("Tocar", "Play", "Reproducir")
			if t.position > 0 {
				action = tr("Retomar", "Resume", "Reanudar")
			}
			if a.active == i {
				action = tr("Pausar", "Pause", "Pausar")
			}
			paintSettingsEntry(canvas, style, area, strings.Join(strings.Fields(t.file), " "), action+" · "+audioTime(t.position), iconReading, pressed)
		}
	}
	noticeY := 1305
	if phones && a.done == nil {
		centeredButton(canvas, style.ui, audioKindle, r.kindleForAudio(), pressed == audioKindle)
		noticeY = 1410
	}
	paintSettingsText(canvas, style, notice, margin, noticeY, right-margin)
	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
	if n > audioPageSize && a.done == nil {
		write(canvas, style.settingsDetail, 525, 1552, fmt.Sprintf("%d/%d", *page+1, (n+audioPageSize-1)/audioPageSize), muted)
		if *page > 0 {
			centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, pressed == chaptersPrevious)
		}
		if (*page+1)*audioPageSize < n {
			centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, pressed == chaptersNext)
		}
	}
	return canvas
}

func (r *reader) touchAudio(ctx context.Context, point image.Point) error {
	a := &r.audio
	phones := r.settings == settingsHeadphones
	if point.In(footerArea) {
		r.stopAudio()
		if phones {
			r.settings, r.settingsNotice = settingsAudiobooks, ""
			return r.show(ctx, false)
		}
		return r.selectSettings(ctx, settingsReady, footerArea)
	}
	if a.done != nil {
		if a.active >= 0 && point.In(settingsRow(a.active%audioPageSize+1)) {
			r.stopAudio()
			return r.show(ctx, false)
		}
		return nil
	}
	if point.In(chaptersPrevious) {
		return r.turnAudio(ctx, -1)
	}
	if point.In(chaptersNext) {
		return r.turnAudio(ctx, 1)
	}
	if phones && point.In(audioKindle) {
		r.settings, r.settingsNotice = settingsKindleAudio, ""
		return r.show(ctx, false)
	}
	if r.airplane() {
		r.settingsNotice = r.pairingText(
			"Desative o modo avião para usar fones Bluetooth.",
			"Turn off airplane mode to use Bluetooth headphones.",
			"Desactiva el modo avión para usar auriculares Bluetooth.",
		)
		return r.show(ctx, false)
	}
	if phones {
		if point.In(audioScan) || point.In(audioRefresh) {
			return r.loadPhones(ctx, point.In(audioScan), headphone{})
		}
	} else if point.In(settingsRow(0)) {
		return r.loadPhones(ctx, false, headphone{})
	}
	page, n := r.audioPages()
	for i := *page * audioPageSize; i < min(n, (*page+1)*audioPageSize); i++ {
		if !point.In(settingsRow(i%audioPageSize + 1)) {
			continue
		}
		if phones {
			d := a.phones[i]
			if !d.route {
				return r.loadPhones(ctx, false, d)
			}
			a.selected = d
			r.settings, r.settingsNotice = settingsAudiobooks, ""
			return r.show(ctx, false)
		}
		if !a.selected.route {
			return r.loadPhones(ctx, false, headphone{})
		}
		return r.playAudio(ctx, i)
	}
	return nil
}
