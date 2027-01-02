package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type oasisPanel struct {
	dir, orientation, nativeOrientation string
	eips                                string
	nativeRotation                      int
	lastFrameRotated                    bool
	rotated                             *image.Gray
	pngBuffer                           *png.EncoderBuffer
}

func (p *oasisPanel) Get() *png.EncoderBuffer { return p.pngBuffer }

func (p *oasisPanel) Put(buffer *png.EncoderBuffer) { p.pngBuffer = buffer }

func (p *oasisPanel) showRegion(ctx context.Context, canvas *image.Gray, area image.Rectangle) error {
	area = area.Intersect(canvas.Bounds())
	if area.Empty() {
		return nil
	}
	if area == canvas.Bounds() {
		return p.show(ctx, canvas, false)
	}
	region := image.NewGray(area)
	draw.Draw(region, area, canvas, area.Min, draw.Src)
	return p.show(ctx, region, false)
}

func (p *oasisPanel) show(parent context.Context, canvas *image.Gray, full bool) error {
	started := time.Now()
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()

	turn := needsRotation(p.orientation, p.nativeOrientation, p.nativeRotation, framebufferRotation())
	if turn {
		bounds := canvas.Bounds()
		rotatedBounds := image.Rect(width-bounds.Max.X, height-bounds.Max.Y, width-bounds.Min.X, height-bounds.Min.Y)
		rotated := p.rotated
		if rotated == nil || rotated.Bounds() != rotatedBounds {
			rotated = image.NewGray(rotatedBounds)
		}
		if bounds.Size() == image.Pt(width, height) {
			p.rotated = rotated
		}
		rotateGray180(rotated, canvas)
		canvas = rotated
	}
	frame := filepath.Join(p.dir, "quadro.png")
	// eips opens this temporary frame only after the writer has closed it.
	file, err := os.Create(frame)
	if err != nil {
		return err
	}
	encoder := png.Encoder{CompressionLevel: png.BestSpeed, BufferPool: p}
	if err := errors.Join(encoder.Encode(file, canvas), file.Close()); err != nil {
		return err
	}
	args := []string{"-g", frame}
	if origin := canvas.Bounds().Min; origin != (image.Point{}) {
		args = append(args, "-x", strconv.Itoa(origin.X), "-y", strconv.Itoa(origin.Y))
	}
	if full {
		args = append([]string{"-f"}, args...)
	}
	frameReady := time.Now()
	output, err := exec.CommandContext(ctx, p.eips, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("desenho eips: %w: %s", err, output)
	}
	if canvas.Bounds().Size() == image.Pt(width, height) {
		p.lastFrameRotated = turn
	}
	log.Printf("eips (refresco completo=%t, preparar quadro=%d ms, comando=%d ms): %s",
		full, frameReady.Sub(started).Milliseconds(), time.Since(frameReady).Milliseconds(), strings.TrimSpace(string(output)))
	return nil
}

func framebufferRotation() int {
	data, err := os.ReadFile("/sys/class/graphics/fb0/rotate")
	value, parseErr := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || parseErr != nil || value < 0 || value > 3 {
		return -1
	}
	return value
}

func usbFrontlightState() string {
	paths, _ := filepath.Glob("/sys/class/backlight/*/actual_brightness")
	if len(paths) == 0 {
		paths, _ = filepath.Glob("/sys/class/backlight/*/brightness")
	}
	state := "indisponível"
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		level, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 32)
		if err != nil {
			continue
		}
		if level > 0 {
			return "acesa"
		}
		state = "apagada"
	}
	return state
}

func portrait(properties ...string) (string, error) {
	for _, property := range properties {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		output, err := exec.CommandContext(ctx, "lipc-get-prop", "com.lab126.winmgr", property).Output()
		cancel()
		orientation := strings.TrimSpace(string(output))
		if err == nil && (orientation == "U" || orientation == "D") {
			return orientation, nil
		}
	}
	return "", fmt.Errorf("orientação em retrato indisponível")
}

func savedPortrait(filename string) string {
	if filename == "" {
		return ""
	}
	value, err := os.ReadFile(filename)
	if err != nil {
		return ""
	}
	switch orientation := strings.TrimSpace(string(value)); orientation {
	case "U", "D":
		return orientation
	default:
		return ""
	}
}

func savePortrait(filename, orientation string) error {
	if filename == "" {
		return nil
	}
	return writeAtomic(filepath.Dir(filename), filename, func(file *os.File) error {
		_, err := fmt.Fprintln(file, orientation)
		return err
	})
}

const kindlePasswordMarker = "/var/local/system/userpasswdenabled"

// Only a missing marker in an accessible system directory means no passcode.
func kindleProtected(marker string) bool {
	_, err := os.Lstat(marker)
	if !errors.Is(err, os.ErrNotExist) {
		return true
	}
	dir, err := os.Stat(filepath.Dir(marker))
	return err != nil || !dir.IsDir()
}

func nativeEntryRequired(protected bool) bool {
	return protected && os.Getenv("FLIPKIN_AUTOMATICO_COM_SENHA") != "1"
}

func startOasisInputs(devices []device, out chan<- inputEvent) func() {
	done := make(chan struct{})
	for _, dev := range devices {
		go dev.events(done, out)
	}
	return sync.OnceFunc(func() {
		close(done)
		for _, dev := range devices {
			dev.file.Close()
		}
	})
}

// Closing the input files drops the exclusive grabs. The native keypad must
// work even while we wait for an existing manual sync to finish.
func (s *restSync) syncBeforeProtectedExit(parent context.Context, app *reader, releaseInputs func()) {
	releaseInputs()
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	if app.manualSync != nil {
		select {
		case <-ctx.Done():
			app.cancelManualSync()
			return
		case completed := <-app.manualSync:
			cancelled := app.manualSyncCancelled
			if app.finishManualSync(ctx, completed, false) != nil || cancelled || completed.err != nil || completed.blocked != "" {
				return
			}
		}
	}
	if ctx.Err() != nil || !app.autoSyncAuthorized() || app.updateRequired || app.integrationSync == nil ||
		app.shelf == nil || app.shelf.dir == "" || app.network == nil {
		return
	}
	client := app.integrationSync.captureAuthorizedPairing()
	if client.quotaWaitAt(time.Now()) > 0 || !client.pendingAutoProgress() {
		return
	}
	radio := *app.network
	radio.refresh(ctx)
	if ctx.Err() != nil || radio.state != [2]int{1, 1} || radio.connected != 1 {
		return
	}
	current, err := loadPairedDevice(client.statePath)
	if err != nil || !current.samePairing(client.device) || !app.autoSyncAuthorizedFor(client.device) {
		return
	}
	result, moves, err := client.sendManual(ctx, app.shelf)
	s.finish(app, manualSyncResult{client: &client, result: result, moves: moves, err: err})
}

func readerSleepScreenAllowed(parent context.Context) bool {
	if kindleProtected(kindlePasswordMarker) {
		return false
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	modules, err := exec.CommandContext(ctx, "lipc-get-prop", "com.lab126.blanket", "load").Output()
	return err == nil && len(strings.TrimSpace(string(modules))) > 0 && !strings.Contains(string(modules), "ad_screensaver")
}

func runOasis(ctx context.Context, app *reader, lease, bootMarker, volumeMarker, orientationState string) error {
	if lease == "" {
		return fmt.Errorf("diretório de controle de tela ausente")
	}
	// Also protect devices whose installed startup job predates this check.
	if (bootMarker != "" || app.automatic) && nativeEntryRequired(kindleProtected(kindlePasswordMarker)) {
		return nil
	}
	var usbCanvas *image.Gray
	canDrawUSB := bootMarker != "" || volumeMarker != ""
	earlyBoot := false
	if bootMarker != "" {
		_, err := os.Stat(filepath.Join(filepath.Dir(bootMarker), "abertura-antecipada"))
		earlyBoot = err == nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	dir, err := os.MkdirTemp("/tmp", "flipkin-reader-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	eips, err := exec.LookPath("eips")
	if err != nil {
		return err
	}
	panel := &oasisPanel{dir: dir, eips: eips}
	app.panel = panel
	app.deferPageSave = true
	app.lighting = oasisLighting()
	app.network = oasisNetwork()
	// Bluetooth e volume ficam ocultos até a integração de áudio voltar a ser testada.
	app.discoverBluetooth = nil
	app.volume = nil
	app.deviceStorage = oasisFreeSpace
	app.batteryHealth = func() int { return batteryHealthFromSupply("/sys/class/power_supply") }
	app.batteryLevel = func(ctx context.Context) int {
		value, err := readOasisSetting(ctx, "com.lab126.powerd", "battLevel")
		if err != nil || value < 0 || value > 100 {
			return -1
		}
		return value
	}
	app.restartDevice = func(ctx context.Context) error {
		if available, _ := readingVolumeStatus(bootMarker, volumeMarker); !available {
			return fmt.Errorf("volume de livros indisponível")
		}
		ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, "/sbin/shutdown", "-r", "now").CombinedOutput()
		if err != nil {
			return fmt.Errorf("solicitar reinício ao sistema: %w: %s", err, output)
		}
		return nil
	}

	devices, err := inputDevices()
	if err != nil {
		return err
	}
	out := make(chan inputEvent, 32)
	releaseInputs := startOasisInputs(devices, out)
	defer releaseInputs()
	power, err := watchPower(ctx)
	if err != nil {
		return err
	}
	stock := nativeDisplay{lease: lease}
	useReaderSleepScreen := readerSleepScreenAllowed(ctx)
	defer func() {
		if err := stock.release(); err != nil {
			log.Printf("restaurar interface nativa: %v", err)
		}
	}()
	applyOrientation := func(orientation string) bool {
		if !portraitChanged(panel.orientation, orientation, app.deviceOptions.PortraitLock) {
			return false
		}
		panel.orientation = orientation
		if err := savePortrait(orientationState, orientation); err != nil {
			log.Printf("salvar orientação do leitor: %v", err)
		}
		return true
	}
	readOrientation := func() (string, error) {
		if app.deviceOptions.PortraitLock {
			if saved := savedPortrait(orientationState); saved != "" {
				panel.orientation = saved
				return "trava de retrato", nil
			}
		}
		if orientation := physicalPortrait(devices); orientation != "" {
			panel.orientation = orientation
			if orientationState != "" && savedPortrait(orientationState) != orientation {
				if err := savePortrait(orientationState, orientation); err != nil {
					log.Printf("salvar orientação do leitor: %v", err)
				}
			}
			return "sensor físico", nil
		}
		if orientation := savedPortrait(orientationState); orientation != "" {
			panel.orientation = orientation
			return "última rotação física", nil
		}
		orientation, err := portrait("accelerometer", "orientation")
		if err == nil {
			panel.orientation = orientation
		}
		return "sensor da interface nativa", err
	}
	origin, err := readOrientation()
	if err != nil {
		return err
	}
	takeDisplay := func() error {
		panel.nativeOrientation = panel.orientation
		if native, err := portrait("orientation"); err == nil {
			panel.nativeOrientation = native
		}
		panel.nativeRotation = framebufferRotation()
		if err := stock.acquire(ctx); err != nil {
			return err
		}
		log.Printf("tela reservada: orientação=%s orientação nativa=%s framebuffer=%d",
			panel.orientation, panel.nativeOrientation, panel.nativeRotation)
		return nil
	}
	defer app.cancelBookOpen()
	defer app.cancelPDF()
	defer app.cancelLibraryContentSearch()
	defer app.cancelDictionary()
	defer app.cancelTypographyWork()
	defer app.cancelReaderPairing()
	defer app.cancelAccountDisconnect()
	defer app.cancelAccountProfile()
	if err := app.resumePendingBook(ctx); err != nil {
		return err
	}
	firstDisplayStart := time.Now()
	if err := takeDisplay(); err != nil {
		return err
	}
	firstDisplayAcquired := time.Now()
	if orientation := physicalPortrait(devices); portraitChanged(panel.orientation, orientation, app.deviceOptions.PortraitLock) {
		origin, _ = readOrientation()
	}
	log.Printf("orientação inicial: %s", panel.orientation)
	if err := app.show(ctx, true); err != nil {
		return err
	}
	app.trackReadingSession(time.Now())
	defer func() {
		if available, _ := readingVolumeStatus(bootMarker, volumeMarker); available {
			app.finishReadingSession(time.Now())
		}
	}()
	app.recordProof("primeira atualização: controle em %d ms, quadro desenhado em %d ms desde a tentativa de assumir a tela",
		firstDisplayAcquired.Sub(firstDisplayStart).Milliseconds(), time.Since(firstDisplayStart).Milliseconds())
	app.recordProof("FlipKin Reader iniciado até o primeiro quadro: %d ms", time.Since(app.launchedAt).Milliseconds())
	app.recordProof("API do aparelho configurada: %t", app.integrationSync != nil)
	app.recordProof("orientação inicial: %s (%s), nativa=%s, framebuffer=%d",
		panel.orientation, origin, panel.nativeOrientation, panel.nativeRotation)
	app.recordProof("tela própria de descanso habilitada: %t", useReaderSleepScreen)

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	var wake, transitionRefresh <-chan time.Time
	var asleep, usb, returningFromUSB, readerSleepScreenShown, usbDisplayHeld bool
	var sleepFrame *image.Gray
	var sleepCoverPending bool
	batterySamples := make(chan int, 1)
	var nextBatterySample time.Time
	batterySampling := false
	redrawTransition := func() {
		frame := orientationTransitionFrame(asleep, usb, usbDisplayHeld, sleepFrame, usbCanvas)
		if frame == nil || !stock.stillOwnsScreen() {
			return
		}
		if err := panel.show(ctx, frame, true); err != nil {
			log.Printf("atualizar orientação da tela de transição: %v", err)
		}
	}
	var retryUSBCatalog bool
	var usbBootActionsLog string
	var usbResumeStarted time.Time
	const usbResumeTraceWindow = 8 * time.Second
	traceUSBResume := func(format string, args ...any) {
		if usbResumeStarted.IsZero() || time.Since(usbResumeStarted) > usbResumeTraceWindow {
			return
		}
		fields := append([]any{time.Since(usbResumeStarted).Milliseconds()}, args...)
		app.recordProof("USB +%d ms: "+format, fields...)
	}
	traceUSBFrame := func(stage string) {
		if !usbResumeStarted.IsZero() && time.Since(usbResumeStarted) <= usbResumeTraceWindow {
			traceUSBResume("%s, orientação=%s, sensor=%q, framebuffer=%d, luz=%s",
				stage, panel.orientation, physicalPortrait(devices), framebufferRotation(), usbFrontlightState())
		}
	}
	var takeoverAttempts int
	var transitionStart time.Time
	var firstFrameElapsed time.Duration
	var transitionSource string
	var usbFinalRefresh bool
	var libraryPress time.Time
	var touchStart *image.Point
	var touchLandscape bool
	var selection highlightGesture
	var wifiKeyPress image.Rectangle
	var settingsBackPress settingsState
	paintSettingsBack := func(pressed bool) error {
		area := image.Rectangle{}
		if pressed {
			area = footerArea
		}
		return panel.showRegion(ctx, app.displayFrame(app.settingsCanvas(area)), footerButtonRegion())
	}
	var pairingWake <-chan time.Time
	var scheduledPairingWake time.Time
	var heartbeat <-chan time.Time
	var heartbeatPath string
	if bootMarker == "" && volumeMarker != "" {
		heartbeatPath = filepath.Join(lease, "pulso-leitor")
		if err := os.WriteFile(heartbeatPath, nil, 0600); err != nil {
			return fmt.Errorf("iniciar o pulso do leitor: %w", err)
		}
		pulse := time.NewTicker(15 * time.Second)
		defer pulse.Stop()
		heartbeat = pulse.C
	}
	var petPrepared <-chan *preparedRestPet
	var nextPetPreparation time.Time
	var sleepSync restSync
	var restAlarmWake time.Time
	var restPersonInput, usbEjectionWake bool
	defer sleepSync.stop()
	var libraryCovers shelfCoverLoader
	defer libraryCovers.schedule(nil)
	defer app.cancelBookSearch()
	defer app.idleSleepCover.schedule(sleepCoverSource{})
	for {
		if deadline := app.pairingWakeAt(!asleep && !usb && wake == nil); deadline != scheduledPairingWake {
			scheduledPairingWake, pairingWake = deadline, nil
			if !deadline.IsZero() {
				pairingWake = time.After(time.Until(deadline))
			}
		}
		if !asleep && !usb && wake == nil {
			if client := app.integrationSync; client != nil && client.device.Token != "" &&
				app.deviceOptions.restMode() == restPet && petPrepared == nil && !time.Now().Before(nextPetPreparation) {
				nextPetPreparation = time.Now().Add(10 * time.Second)
				results := make(chan *preparedRestPet, 1)
				petPrepared = results
				go func(path string, previous *preparedRestPet) { results <- loadPreparedRestPet(path, previous) }(client.statePath, client.preparedPet)
			}
			if _, showBook := app.sleepBookPosition(); showBook && app.book.coverPath != "" && app.deviceOptions.restMode() != restDiscrete {
				app.idleSleepCover.schedule(sleepCoverSource{app.bookPath, app.book.coverPath})
			} else {
				app.idleSleepCover.schedule(sleepCoverSource{})
			}
		}
		libraryAvailable := !asleep && !usb && wake == nil && app.shelf != nil && app.settings == settingsClosed && app.shelfSearch == nil && app.bookOpen == nil
		showCovers := libraryAvailable && !app.reading
		var coverJobs []shelfCoverJob
		if showCovers {
			coverJobs = app.shelf.pendingCovers()
		}
		if libraryAvailable && len(coverJobs) == 0 && touchStart == nil {
			coverJobs = app.shelf.prefetchCovers()
		}
		libraryCovers.schedule(coverJobs)
		var nightWork <-chan nightResult
		if !usb && !returningFromUSB {
			nightWork = app.nightWork
		}
		select {
		case prepared := <-petPrepared:
			petPrepared = nil
			if app.integrationSync != nil {
				app.integrationSync.preparedPet = prepared
			}
		case <-app.idleSleepCover.delay:
			app.idleSleepCover.start(ctx)
		case result := <-app.idleSleepCover.finished:
			app.idleSleepCover.finish(result)
			if asleep && !usb && readerSleepScreenShown && sleepCoverPending && app.book != nil {
				cover, ready := app.idleSleepCover.get(sleepCoverSource{app.bookPath, app.book.coverPath})
				if ready {
					sleepCoverPending = false
					if cover != nil {
						sleepFrame = app.paintSleepCanvas(func() *image.Gray { return cover })
						redrawTransition()
					}
				}
			}
		case <-libraryCovers.delay:
			libraryCovers.start(ctx)
		case covers := <-libraryCovers.done:
			changed := libraryCovers.finish(app.shelf, covers)
			if showCovers && !changed.Empty() {
				if err := app.redrawArea(ctx, changed); err != nil && ctx.Err() == nil {
					log.Printf("capas da Biblioteca: %v", err)
				}
			}
		case now := <-heartbeat:
			if err := os.Chtimes(heartbeatPath, now, now); err != nil {
				return fmt.Errorf("atualizar o pulso do leitor: %w", err)
			}
		case <-ctx.Done():
			if !usb && app.reading {
				if available, _ := readingVolumeStatus(bootMarker, volumeMarker); available {
					if app.progressCapture != nil {
						app.captureReading()
					} else {
						app.flushReading()
					}
				}
			}
			return nil
		case result := <-nightWork:
			if err := app.finishNightLighting(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case <-app.lightWrites.delay:
			app.startLightUpdate(ctx)
		case result := <-app.lightWrites.running:
			if err := app.endLightUpdate(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.typographyWork:
			if err := app.finishTypographyWork(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.dictionaryWork:
			if err := app.finishDictionary(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.bookLinkWork():
			if err := app.finishBookLink(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.bookOpen:
			if err := app.finishBookOpen(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.pdf.work:
			if err := app.finishPDF(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.libraryContent.work:
			if err := app.finishLibraryContentSearch(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.bookSearchWork:
			if err := app.finishBookSearch(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.pageSaveWork:
			before := app.notice
			app.finishPageSave(result)
			if !asleep && !usb && wake == nil && app.reading && app.settings == settingsClosed {
				if app.canApplyDeferredMove() {
					if err := app.show(ctx, false); err != nil {
						return err
					}
				} else if before != app.notice {
					if err := app.redrawReadingFooter(ctx); err != nil {
						return err
					}
				}
			}
		case <-pairingWake:
			scheduledPairingWake, pairingWake = time.Time{}, nil
			if err := app.tickReaderPairing(ctx, time.Now(), !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.pairingWork:
			if err := app.completeReaderPairing(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case online := <-sleepSync.probe:
			if asleep && !usb {
				sleepSync.finishProbe(ctx, online)
			}
		case result := <-sleepSync.finished:
			if asleep && !usb {
				sleepSync.finish(app, result)
			}
		case result := <-app.manualSync:
			redraw := !asleep && !usb && wake == nil
			recoverDisplay := redraw && !stock.stillOwnsScreen()
			if err := app.finishManualSync(ctx, result, redraw && !recoverDisplay); err != nil {
				return err
			}
			if recoverDisplay {
				if err := takeDisplay(); err != nil {
					return err
				}
				if err := app.show(ctx, true); err != nil {
					return err
				}
				app.recordProof("controle da tela retomado após sincronização manual")
			}
		case result := <-app.accountProfileWork:
			if err := app.finishAccountProfile(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.disconnectWork:
			if err := app.finishAccountDisconnect(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.wipeWork:
			if err := app.finishLocalWipe(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case snapshot := <-app.quickProbe:
			if err := app.finishQuickProbe(ctx, snapshot, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case result := <-app.wifiWork:
			if err := app.finishWiFiWork(ctx, result, !asleep && !usb && wake == nil); err != nil {
				return err
			}
		case level := <-batterySamples:
			batterySampling = false
			if level == app.deviceBattery {
				continue
			}
			app.deviceBattery = level
			if !asleep && !usb && wake == nil && touchStart == nil && app.settings == settingsClosed && stock.stillOwnsScreen() {
				if err := app.redrawArea(ctx, readerBatteryArea); err != nil {
					return err
				}
			}
		case <-ticker.C:
			now := time.Now()
			if app.quickHandleRedraw || !app.quickHandleUntil.IsZero() && !now.Before(app.quickHandleUntil) {
				visible := !asleep && !usb && wake == nil && !returningFromUSB && stock.stillOwnsScreen()
				if err := app.expireQuickHandle(ctx, now, visible); err != nil {
					return err
				}
			}
			if !asleep && !usb {
				hadFocus := app.focus.active()
				app.expireReadingSession(now)
				if hadFocus && app.reading && !app.touchLocked && app.settings == settingsClosed && wake == nil &&
					!returningFromUSB && stock.stillOwnsScreen() {
					if err := app.refreshFocusFooter(ctx, now); err != nil {
						return err
					}
				}
			}
			if !asleep && !usb && !batterySampling && !now.Before(nextBatterySample) {
				batterySampling = true
				nextBatterySample = now.Add(time.Minute)
				go func() {
					sample, stop := context.WithTimeout(ctx, time.Second)
					defer stop()
					batterySamples <- app.batteryLevel(sample)
				}()
			}
			available, enabled := readingVolumeStatus(bootMarker, volumeMarker)
			if available && usbBootActionsLog != "" {
				app.recordProof("BootActions na entrada USB")
				usbBootActionsLog = ""
			}
			switch {
			case !available && !usb:
				selection.cancel(app)
				app.cancelBookSearch()
				if app.wifiJoin != nil {
					app.wifiJoin.visible = false
				}
				app.focus = readingFocus{}
				app.session = localReadingSession{last: app.session.last, lastLocalPath: app.session.lastLocalPath, lastLocalSource: app.session.lastLocalSource}
				sleepSync.stop()
				app.cancelManualSync()
				app.cancelReaderPairing()
				app.cancelAccountDisconnect()
				app.cancelAccountProfile()
				if app.settings == settingsPairing || app.settings == settingsBookFinish || app.settings == settingsBookSearch || app.settings == settingsPositionRecovery {
					app.settings = settingsClosed
					app.finishBook = bookFinish{}
					app.settingsNotice = ""
					app.bookSearch = bookSearch{}
				}
				app.cancelWiFiWork()
				app.cancelBookOpen()
				if app.settings == settingsPDF {
					app.cancelPDF()
					app.pdf = pdfReading{}
					app.settings = settingsClosed
				}
				if app.settings == settingsLibraryContentSearch {
					app.cancelLibraryContentSearch()
					app.settings = settingsClosed
				}
				switch app.settings {
				case settingsShelfOrganization, settingsCollectionName, settingsCollectionMembers:
					app.shelfOrganization = shelfOrganization{}
					app.settings = settingsClosed
				}
				if app.settings == settingsDictionary || app.settings == settingsHighlight {
					app.cancelDictionary()
					app.highlightDraft = highlightSelection{}
					app.settings, app.settingsNotice = settingsClosed, ""
				}
				if app.typographyWork != nil {
					app.cancelTypographyWork()
					app.settingsNotice = ""
				}
				app.idleSleepCover.schedule(sleepCoverSource{})
				app.cancelQuickProbe()
				showReaderScreen := canDrawUSB && !asleep && stock.stillOwnsScreen()
				usbResumeStarted = time.Time{}
				usb, returningFromUSB, wake, transitionRefresh = true, true, nil, nil
				readerSleepScreenShown, usbDisplayHeld, retryUSBCatalog = false, false, false
				sleepFrame, sleepCoverPending = nil, false
				libraryPress = time.Time{}
				settingsBackPress = settingsClosed
				touchStart = nil
				wifiKeyPress = image.Rectangle{}
				ticker.Reset(100 * time.Millisecond)
				if earlyBoot {
					result := "FlipKin Reader sem controle da tela para desenhar o quadro USB"
					if showReaderScreen {
						var err error
						result, err = stopBootProgressBar(ctx, "/var/local/decanter/KPP_SPLASH_STARTED")
						if err != nil {
							result = "falha"
						}
					}
					usbBootActionsLog = fmt.Sprintf("BootActions na entrada USB (%s): %s", time.Now().Format("15:04:05.000"), result)
					log.Print(usbBootActionsLog)
				}
				if showReaderScreen {
					// O firmware monta a unidade enquanto o FlipKin Reader mantém o controle da tela.
					applyOrientation(physicalPortrait(devices))
					usbCanvas = app.usbCanvas()
					if err := panel.show(ctx, usbCanvas, true); err == nil {
						usbDisplayHeld = true
						continue
					} else {
						log.Printf("tela USB do FlipKin Reader: %v", err)
					}
				}
				log.Print("partição de livros indisponível: cedendo a tela ao firmware")
				if err := stock.release(); err != nil {
					return err
				}
			case available && !enabled:
				log.Print("entrada automática desabilitada")
				return nil
			case available && usb:
				usb = false
				ticker.Reset(500 * time.Millisecond)
				log.Print("partição de livros disponível após USB")
				if earlyBoot {
					usbResumeStarted = time.Now()
					traceUSBFrame("volume disponível")
				}
				if !asleep {
					usbEjectionWake = true
					transitionStart, takeoverAttempts = time.Now(), 0
					wake = time.After(0)
				}
			}
			if available && !usb && !asleep && wake == nil {
				app.startPageSave(now, storeAnchor)
			}
			// Reconcilie o sensor e o framebuffer só enquanto a interface é do Reader.
			activeDisplay := !usb && !asleep || usbDisplayHeld || readerSleepScreenShown
			if activeDisplay && wake == nil && touchStart == nil && stock.stillOwnsScreen() {
				changed := !app.deviceOptions.PortraitLock && applyOrientation(physicalPortrait(devices))
				current := framebufferRotation()
				frameTurned := current >= 0 && panel.lastFrameRotated != needsRotation(panel.orientation, panel.nativeOrientation, panel.nativeRotation, current)
				if changed || frameTurned {
					if usb || asleep {
						redrawTransition()
					} else if err := app.show(ctx, true); err != nil {
						return err
					}
				}
			}
		case event, open := <-power:
			if !open {
				return fmt.Errorf("monitor de descanso encerrado")
			}
			if !usbResumeStarted.IsZero() && time.Since(usbResumeStarted) <= usbResumeTraceWindow {
				traceUSBResume("evento de energia=%s, luz=%s", event, usbFrontlightState())
			}
			switch event {
			case "goingToScreenSaver":
				if asleep {
					continue
				}
				restAlarmWake, restPersonInput, usbEjectionWake = time.Time{}, false, false
				enteredRest := time.Now()
				if app.settings == settingsQuickPending {
					app.cancelQuickProbe()
				}
				app.cancelBookSearch()
				if app.wifiJoin != nil {
					app.wifiJoin.visible = false
				}
				var persistSession func()
				if !usb {
					persistSession = app.prepareReadingSessionEnd(enteredRest)
				}
				selection.cancel(app)
				asleep, wake, transitionRefresh = true, nil, nil
				sleepFrame, sleepCoverPending = nil, false
				app.touchLocked = false
				libraryPress = time.Time{}
				settingsBackPress = settingsClosed
				touchStart = nil
				wifiKeyPress = image.Rectangle{}
				// Manual entry is valid only until the next lock. Do not paint
				// a cover or retain the display over the native lock screen.
				protected := kindleProtected(kindlePasswordMarker)
				if !protected && (useReaderSleepScreen || app.deviceOptions.restMode() != restPet) && !usb && stock.stillOwnsScreen() {
					began := time.Now()
					applyOrientation(physicalPortrait(devices))
					frame, acknowledge := app.metamorphosisCanvas(began)
					if frame == nil {
						frame = app.paintSleepCanvas(func() *image.Gray {
							if app.book.coverPath == "" {
								return nil
							}
							cover, ready := app.idleSleepCover.get(sleepCoverSource{app.bookPath, app.book.coverPath})
							sleepCoverPending = !ready
							return cover
						})
					}
					composed := time.Since(began)
					if err := panel.show(ctx, frame, true); err == nil {
						shown := time.Now()
						readerSleepScreenShown = true
						sleepFrame = frame
						app.recordProof("tela de descanso do FlipKin Reader exibida: primeiro quadro em %d ms, compor %d ms, exibir %d ms", shown.Sub(enteredRest).Milliseconds(), composed.Milliseconds(), (shown.Sub(began) - composed).Milliseconds())
						if acknowledge != nil {
							acknowledge()
						}
					} else {
						log.Printf("tela de descanso do FlipKin Reader: %v", err)
					}
				}
				var releaseErr error
				if !readerSleepScreenShown {
					releaseErr = stock.release()
					usbDisplayHeld = false
				}
				if persistSession != nil {
					persistSession()
				}
				if !usb {
					app.saveRecentShelf()
				}
				if releaseErr != nil {
					return releaseErr
				}
				if !usb && (app.readingPending || app.progressCapture != nil && app.reading) {
					if available, _ := readingVolumeStatus(bootMarker, volumeMarker); available {
						if app.progressCapture != nil && app.reading {
							app.captureReading()
						} else {
							app.flushReading()
						}
					}
				}
				if nativeEntryRequired(protected) {
					if available, _ := readingVolumeStatus(bootMarker, volumeMarker); !usb && available {
						sleepSync.syncBeforeProtectedExit(ctx, app, releaseInputs)
					}
					return nil
				}
				if !usb {
					sleepSync.start(ctx, app, enteredRest)
				}
			case "readyToSuspend":
				if asleep && !usb {
					// Pode haver um quadro nativo já enfileirado ao bloquear.
					// Mantém a composição para redesenhar quando o sensor voltar a emitir.
					applyOrientation(physicalPortrait(devices))
					redrawTransition()
					sleepSync.arm(ctx, time.Now())
				}
			case "wakeupFromSuspend":
				if (asleep || usb) && applyOrientation(physicalPortrait(devices)) {
					redrawTransition()
				}
				if asleep && !usb {
					now := time.Now()
					if despertarPorAlarme(sleepSync.alarm, sleepSync.due, now, restPersonInput) {
						restAlarmWake = now
					}
					sleepSync.wake(ctx, app, now)
				}
			case "outOfScreenSaver", "exitingScreenSaver":
				if now := time.Now(); asleep && !usb && despertarPorAlarme(sleepSync.alarm, sleepSync.due, now, restPersonInput) {
					restAlarmWake = now
				}
				sleepFrame, sleepCoverPending = nil, false
				sleepSync.stop()
				if asleep {
					asleep = false
					if !usb {
						transitionStart, takeoverAttempts = time.Now(), 0
						wake = time.After(0)
					}
				}
			}
		case <-wake:
			if nativeEntryRequired(kindleProtected(kindlePasswordMarker)) {
				return nil
			}
			wake = nil
			transitionSource = "descanso"
			if returningFromUSB {
				transitionSource = "USB"
			}
			var displayErr error
			if (readerSleepScreenShown || usbDisplayHeld) && stock.stillOwnsScreen() {
				applyOrientation(physicalPortrait(devices))
			} else {
				usbDisplayHeld = false
				if !app.deviceOptions.PortraitLock {
					_, _ = readOrientation()
				}
				displayErr = takeDisplay()
			}
			readerSleepScreenShown = false
			if displayErr != nil {
				if takeoverAttempts < 4 {
					takeoverAttempts++
					log.Printf("aguardando a tela após %s: %v", transitionSource, displayErr)
					if releaseErr := stock.release(); releaseErr != nil {
						return releaseErr
					}
					wake = time.After(250 * time.Millisecond)
					continue
				}
				return displayErr
			}
			now := time.Now()
			if !returningFromUSB {
				app.suggestNight(now)
			}
			alarme := alarmeDoDespertar(restAlarmWake, now)
			if despertarParaRetomada(returningFromUSB, usbEjectionWake, alarme, restPersonInput) {
				app.prepararRetomadaLeitura(now)
			}
			restAlarmWake, restPersonInput, usbEjectionWake = time.Time{}, false, false
			if err := app.show(ctx, true); err != nil {
				return err
			}
			if !app.retomada.ativa {
				app.trackReadingSession(time.Now())
			}
			firstFrameElapsed = time.Since(transitionStart)
			// Um refresco nativo já enfileirado pode terminar depois da tomada da tela.
			usbFinalRefresh = returningFromUSB
			transitionRefresh = time.After(350 * time.Millisecond)
			if returningFromUSB {
				traceUSBFrame("primeiro quadro")
				// A leitura do volume pode esperar até o FlipKin Reader estar visível.
				if usbDisplayHeld {
					app.recordProof("tela USB direta do FlipKin Reader exibida com controle de tela mantido até a ejeção")
				}
				start := time.Now()
				wasReading := app.reading
				app.refreshAfterUSB()
				retryUSBCatalog = app.notice == app.labels.shelfFailed
				if wasReading && !app.reading {
					if err := app.show(ctx, true); err != nil {
						return err
					}
				}
				log.Printf("USB: atualizar catálogo e leitura após primeiro quadro: %d ms", time.Since(start).Milliseconds())
				returningFromUSB, usbDisplayHeld = false, false
			}
		case <-transitionRefresh:
			transitionRefresh = nil
			if touchStart != nil || settingsBackPress != settingsClosed || !libraryPress.IsZero() {
				transitionRefresh = time.After(150 * time.Millisecond)
				continue
			}
			if !stock.stillOwnsScreen() {
				log.Printf("gerenciador de janelas retomou a tela após %s", transitionSource)
				if err := takeDisplay(); err != nil {
					return err
				}
			}
			if retryUSBCatalog && transitionSource == "USB" {
				retryUSBCatalog = false
				app.refreshAfterUSB()
				if app.reading && app.notice == app.labels.shelfFailed {
					app.leaveUnavailableBook()
				}
			}
			if err := app.show(ctx, true); err != nil {
				return err
			}
			elapsed := time.Since(transitionStart)
			app.recordProof("retorno após %s (%s, primeiro quadro em %d ms, refresco em %d ms): %s",
				transitionSource, panel.orientation, firstFrameElapsed.Milliseconds(), elapsed.Milliseconds(), app.screenKind())
			if transitionSource == "USB" {
				log.Printf("refresco completo após USB em %d ms (final=%t)", elapsed.Milliseconds(), !usbFinalRefresh)
				traceUSBFrame("refresco completo após USB")
			}
			if usbFinalRefresh {
				// A Biblioteca do Kindle pode concluir um refresco parcial tardio ao desmontar a tela USB.
				usbFinalRefresh = false
				transitionRefresh = time.After(1250 * time.Millisecond)
			}
		case <-selection.timer:
			// Antes de abrir a seleção, respeite um movimento ou uma
			// soltura já registrados durante o desenho anterior.
			if len(out) != 0 {
				selection.timer = time.After(10 * time.Millisecond)
				continue
			}
			if _, err := selection.update(ctx, app, selection.start, selection.deadline, false); err != nil {
				return err
			}
		case event := <-out:
			if event.key != 0 || event.tap != nil || event.orientation != "" {
				libraryCovers.pausePrefetch()
			}
			if event.err != nil {
				return event.err
			}
			if (asleep || wake != nil) && (event.key != 0 || event.tap != nil) {
				restPersonInput = true
			}
			if event.key == keyPower && asleep {
				sleepSync.stop()
			}
			if event.key == keyPower && usb && usbDisplayHeld {
				if err := stock.release(); err != nil {
					return err
				}
				usbDisplayHeld = false
				continue
			}
			previousOrientation := panel.orientation
			if applyOrientation(event.orientation) {
				selection.cancel(app)
				traceUSBResume("evento de orientação %s → %s", previousOrientation, panel.orientation)
				libraryPress = time.Time{}
				settingsBackPress = settingsClosed
				touchStart = nil
				wifiKeyPress = image.Rectangle{}
				if asleep || usb {
					redrawTransition()
					continue
				}
				if wake != nil {
					continue
				}
				log.Printf("orientação: %s", panel.orientation)
				if err := app.show(ctx, true); err != nil {
					return err
				}
				app.recordProof("rotação (%s): %s", panel.orientation, app.screenKind())
			}
			if asleep || usb || wake != nil || retryUSBCatalog {
				continue
			}
			if event.touchLost {
				if selection.cancel(app) {
					if err := app.show(ctx, false); err != nil {
						return err
					}
				}
				touchStart = nil
				if !wifiKeyPress.Empty() && app.settings == settingsWiFiJoin {
					if err := app.redrawWiFiJoin(ctx, image.Rectangle{}, wifiKeyPress); err != nil {
						return err
					}
				}
				wifiKeyPress = image.Rectangle{}
				if settingsBackPress != settingsClosed && app.settings == settingsBackPress {
					if err := paintSettingsBack(false); err != nil {
						return err
					}
				}
				settingsBackPress = settingsClosed
			}
			if event.touchLost && !libraryPress.IsZero() {
				libraryPress = time.Time{}
				if err := app.show(ctx, false); err != nil {
					return err
				}
			}
			switch event.key {
			case keyForward, keyBack:
				if selection.captured || !libraryPress.IsZero() {
					continue
				}
				if selection.timer != nil {
					selection.cancel(app)
					touchStart = nil
				}
				direction := pageDirection(event.key, panel.orientation)
				if app.deviceOptions.ReverseButtons {
					direction = -direction
				}
				if err := app.turn(ctx, direction); err != nil {
					return err
				}
			}
			if event.tap != nil && !app.touchLocked {
				point := app.screenTouch(logicalTouch(*event.tap, *event.rawTouch, panel.orientation))
				isLibrary := app.libraryFooterPress(point)
				if event.touchDown {
					touchStart = &point
					touchLandscape = app.onLandscapePage()
					if !app.retomada.ativa {
						selection.begin(app, point, event.enqueuedAt)
					}
					if app.settings == settingsWiFiJoin {
						pressed, err := app.pressWiFiJoinKey(ctx, point)
						if err != nil {
							return err
						}
						wifiKeyPress = pressed
					}
					if app.hasSettingsBack() && point.In(footerArea) {
						if err := paintSettingsBack(true); err != nil {
							log.Printf("feedback parcial do botão Voltar: %v", err)
						} else {
							settingsBackPress = app.settings
							app.refreshes++
						}
					}
					if isLibrary {
						if err := panel.show(ctx, app.displayFrame(app.screenGeometry().footerButtonFrame(app.style, app.readingDestination(), true)), false); err != nil {
							log.Printf("confirmação parcial da Biblioteca: %v", err)
						} else {
							app.refreshes++
							libraryPress = time.Now().Add(buttonFeedbackDuration)
						}
					}
					continue
				}
				// Ignore a soltura de um contato perdido durante rotação, USB ou sono.
				if touchStart == nil || touchLandscape != app.onLandscapePage() {
					// Um painel pode abrir em retrato enquanto o dedo ainda toca a página.
					touchStart = nil
					selection.cancel(app)
					libraryPress = time.Time{}
					settingsBackPress = settingsClosed
					continue
				}
				start := touchStart
				if !event.touchMove {
					touchStart = nil
				}
				consumed, err := selection.update(ctx, app, point, event.enqueuedAt, !event.touchMove)
				if err != nil {
					return err
				}
				if event.touchMove || consumed {
					continue
				}
				pressedKey := wifiKeyPress
				wifiKeyPress = image.Rectangle{}
				if app.settings == settingsWiFiJoin && app.wifiWork == nil {
					releasedKey, _ := app.wifiJoin.keyAt(point)
					if pressedKey != releasedKey || event.touchDragged {
						if !pressedKey.Empty() {
							if err := app.redrawWiFiJoin(ctx, image.Rectangle{}, pressedKey); err != nil {
								return err
							}
						}
						if !pressedKey.Empty() || !releasedKey.Empty() {
							continue
						}
					}
				}
				if settingsBackPress != settingsClosed {
					pressedOn := settingsBackPress
					settingsBackPress = settingsClosed
					if app.settings != pressedOn {
						continue
					}
					if !point.In(footerArea) || event.touchDragged {
						if err := paintSettingsBack(false); err != nil {
							return err
						}
						continue
					}
				}
				if libraryPress.IsZero() && !app.retomada.ativa {
					consumed, err := app.settingsGesture(ctx, *start, point)
					if err != nil {
						return err
					}
					if consumed {
						continue
					}
				}
				if !libraryPress.IsZero() {
					deadline := libraryPress
					libraryPress = time.Time{}
					if isLibrary {
						if err := app.openHome(ctx, deadline, false); err != nil {
							return err
						}
						continue
					}
					if err := panel.show(ctx, app.displayFrame(app.screenGeometry().footerButtonFrame(app.style, app.readingDestination(), false)), false); err != nil {
						if err := app.show(ctx, false); err != nil {
							return err
						}
					} else {
						app.refreshes++
					}
				}
				if event.touchDragged && app.reading && app.settings == settingsClosed && start.In(app.screenGeometry().body()) {
					continue
				}
				exit, err := app.touch(ctx, point)
				if err != nil || exit {
					return err
				}
			}
		}
	}
}

func watchPower(ctx context.Context) (<-chan string, error) {
	cmd := exec.CommandContext(ctx, "lipc-wait-event", "-m", "com.lab126.powerd",
		"goingToScreenSaver,outOfScreenSaver,exitingScreenSaver,readyToSuspend,wakeupFromSuspend")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	events := make(chan string, 4)
	go func() {
		defer close(events)
		scanner := bufio.NewScanner(pipe)
		for scanner.Scan() {
			for _, field := range strings.Fields(scanner.Text()) {
				switch field {
				case "goingToScreenSaver", "outOfScreenSaver", "exitingScreenSaver", "readyToSuspend", "wakeupFromSuspend":
					select {
					case events <- field:
					case <-ctx.Done():
						_ = cmd.Wait()
						return
					}
				}
			}
		}
		if err := cmd.Wait(); err != nil && ctx.Err() == nil {
			log.Printf("eventos de energia: %v", err)
		}
	}()
	return events, nil
}
