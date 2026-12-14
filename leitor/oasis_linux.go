package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type oasisPanel struct {
	dir, orientation, nativeOrientation string
	eips                                string
	nativeRotation                      int
	rotated                             *image.Gray
	pngBuffer                           *png.EncoderBuffer
}

func (p *oasisPanel) Get() *png.EncoderBuffer { return p.pngBuffer }

func (p *oasisPanel) Put(buffer *png.EncoderBuffer) { p.pngBuffer = buffer }

func (p *oasisPanel) show(parent context.Context, canvas *image.Gray, full bool) error {
	started := time.Now()
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()

	if needsRotation(p.orientation, p.nativeOrientation, p.nativeRotation, framebufferRotation()) {
		if p.rotated == nil || p.rotated.Bounds() != canvas.Bounds() {
			p.rotated = image.NewGray(canvas.Bounds())
		}
		for i, pixel := range canvas.Pix {
			p.rotated.Pix[len(p.rotated.Pix)-1-i] = pixel
		}
		canvas = p.rotated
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
	if full {
		args = append([]string{"-f"}, args...)
	}
	frameReady := time.Now()
	output, err := exec.CommandContext(ctx, p.eips, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("desenho eips: %w: %s", err, output)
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

func needsRotation(logical, native string, base, current int) bool {
	nativeTurned := base >= 0 && current >= 0 && (current+4-base)%4 == 2
	return (logical != native) != nativeTurned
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

func runOasis(ctx context.Context, app *reader, lease, marker, orientationState string) error {
	if lease == "" {
		return fmt.Errorf("diretório de controle de tela ausente")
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
	app.restartDevice = func(ctx context.Context) error {
		if marker != "" {
			if available, _ := automaticMarkerStatus(marker); !available {
				return fmt.Errorf("volume de livros indisponível")
			}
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
	done := make(chan struct{})
	defer func() {
		close(done)
		for _, dev := range devices {
			dev.file.Close()
		}
	}()
	for _, dev := range devices {
		go dev.events(done, out)
	}
	power, err := watchPower(ctx)
	if err != nil {
		return err
	}
	stock := nativeDisplay{lease: lease}
	defer func() {
		if err := stock.release(); err != nil {
			log.Printf("restaurar interface nativa: %v", err)
		}
	}()
	readOrientation := func() (string, error) {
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
	if err := takeDisplay(); err != nil {
		return err
	}
	if orientation := physicalPortrait(devices); orientation != "" && orientation != panel.orientation {
		origin, _ = readOrientation()
	}
	log.Printf("orientação inicial: %s", panel.orientation)
	if err := app.show(ctx, true); err != nil {
		return err
	}
	app.recordProof("orientação inicial: %s (%s), nativa=%s, framebuffer=%d",
		panel.orientation, origin, panel.nativeOrientation, panel.nativeRotation)

	var markerCheck <-chan time.Time
	var ticker *time.Ticker
	if marker != "" {
		ticker = time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		markerCheck = ticker.C
	}
	var wake, usbRefresh <-chan time.Time
	var asleep, usb, returningFromUSB bool
	var usbAttempts int
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-markerCheck:
			available, enabled := automaticMarkerStatus(marker)
			switch {
			case !available && !usb:
				usb, returningFromUSB, wake, usbRefresh = true, true, nil, nil
				usbAttempts = 0
				ticker.Reset(100 * time.Millisecond)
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
				if !asleep {
					wake = time.After(0)
				}
			}
		case event, open := <-power:
			if !open {
				return fmt.Errorf("monitor de descanso encerrado")
			}
			switch event {
			case "goingToScreenSaver":
				asleep, wake, usbRefresh = true, nil, nil
				if err := stock.release(); err != nil {
					return err
				}
			case "outOfScreenSaver", "exitingScreenSaver":
				if asleep {
					asleep = false
					if !usb {
						delay := 2 * time.Second
						if event == "exitingScreenSaver" {
							delay = 350 * time.Millisecond
						}
						wake = time.After(delay)
					}
				}
			}
		case <-wake:
			wake = nil
			_, _ = readOrientation()
			if err := takeDisplay(); err != nil {
				if returningFromUSB && usbAttempts < 4 {
					usbAttempts++
					log.Printf("aguardando a tela após o USB: %v", err)
					if releaseErr := stock.release(); releaseErr != nil {
						return releaseErr
					}
					wake = time.After(250 * time.Millisecond)
					continue
				}
				return err
			}
			if returningFromUSB {
				app.refreshShelf()
			}
			if err := app.show(ctx, true); err != nil {
				return err
			}
			if returningFromUSB {
				app.recordProof("retorno do USB (%s): %s", panel.orientation, app.screenPosition())
				returningFromUSB = false
				// Uma atualização nativa já enfileirada pode terminar depois da tomada da tela.
				usbRefresh = time.After(350 * time.Millisecond)
			} else {
				app.recordProof("retorno do descanso (%s): %s", panel.orientation, app.screenPosition())
			}
		case <-usbRefresh:
			usbRefresh = nil
			if err := app.show(ctx, true); err != nil {
				return err
			}
			app.recordProof("refresco após USB (%s): %s", panel.orientation, app.screenPosition())
		case event := <-out:
			if event.err != nil {
				return event.err
			}
			if event.orientation != "" && event.orientation != panel.orientation {
				panel.orientation = event.orientation
				if err := savePortrait(orientationState, panel.orientation); err != nil {
					log.Printf("salvar orientação do leitor: %v", err)
				}
				if asleep || usb || wake != nil {
					continue
				}
				log.Printf("orientação: %s", panel.orientation)
				if err := app.show(ctx, true); err != nil {
					return err
				}
				app.recordProof("rotação (%s): %s", panel.orientation, app.screenPosition())
			}
			if asleep || usb || wake != nil {
				continue
			}
			switch event.key {
			case keyForward, keyBack:
				started := time.Now()
				direction := pageDirection(event.key, panel.orientation)
				wasReading, previous := app.reading, app.current
				if err := app.turn(ctx, direction); err != nil {
					return err
				}
				log.Printf("botão físico %d: %d ms", event.key, time.Since(started).Milliseconds())
				if wasReading && app.saved == app.current && app.pages[previous].chapter != app.pages[app.current].chapter {
					app.recordProof("botão %d (%s): %d/%d → %s", event.key, panel.orientation,
						previous+1, len(app.pages), app.screenPosition())
				}
			}
			if event.tap != nil {
				started := time.Now()
				point := logicalTouch(*event.tap, *event.rawTouch, panel.orientation)
				log.Printf("toque: %d,%d", point.X, point.Y)
				exit, err := app.touch(ctx, point)
				log.Printf("tempo de resposta ao toque: %d ms", time.Since(started).Milliseconds())
				if err != nil || exit {
					return err
				}
			}
		}
	}
}

func watchPower(ctx context.Context) (<-chan string, error) {
	cmd := exec.CommandContext(ctx, "lipc-wait-event", "-m", "com.lab126.powerd",
		"goingToScreenSaver,outOfScreenSaver,exitingScreenSaver")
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
				case "goingToScreenSaver", "outOfScreenSaver", "exitingScreenSaver":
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

func pageDirection(key uint16, orientation string) int {
	if (key == keyForward) != (orientation == "D") {
		return 1
	}
	return -1
}

func logicalTouch(raw image.Point, limits touchInfo, orientation string) image.Point {
	x := normalize(raw.X, limits.x, width)
	y := normalize(raw.Y, limits.y, height)
	if limits.x.maximum-limits.x.minimum > limits.y.maximum-limits.y.minimum {
		x, y = normalize(raw.Y, limits.y, width), normalize(raw.X, limits.x, height)
	}
	if orientation == "D" {
		x, y = width-1-x, height-1-y
	}
	return image.Pt(x, y)
}

func normalize(value int, limits axis, size int) int {
	return max(0, min(size-1, (value-int(limits.minimum))*(size-1)/int(limits.maximum-limits.minimum)))
}
