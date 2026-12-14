package main

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

type reader struct {
	book           *book
	shelf          *shelf
	bookPath       string
	data           string
	style          *typography
	labels         words
	pages          []page
	position       string
	current        int
	saved          int
	reading        bool
	readingPending bool
	automatic      bool
	notice         string
	proofLog       string
	started        bool
	refreshes      int
	panel          display
	settings       settingsState
	settingsNotice string
	restartDevice  func(context.Context) error
}

type display interface {
	show(context.Context, *image.Gray, bool) error
}

type pngDisplay string

func (display pngDisplay) show(_ context.Context, canvas *image.Gray, _ bool) error {
	return writeAtomic(filepath.Dir(string(display)), string(display), func(file *os.File) error {
		encoder := png.Encoder{CompressionLevel: png.BestSpeed}
		return encoder.Encode(file, canvas)
	})
}

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func automaticMarkerStatus(marker string) (available, enabled bool) {
	if _, err := os.Stat(marker); err == nil {
		return true, true
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, false
	}
	// O firmware desmonta a partição de livros enquanto ela está exposta por USB.
	_, err := os.Stat(filepath.Join(filepath.Dir(marker), "iniciar.sh"))
	return err == nil, false
}

func run() error {
	epub := flag.String("epub", "o-mapa-das-mares.epub", "EPUB local")
	library := flag.String("library", "", "diretório de EPUBs da estante")
	data := flag.String("data", "posicoes", "diretório de posições")
	info := flag.Bool("epub-info", false, "exibe metadados e progresso local do EPUB em JSON")
	lang := flag.String("lang", "pt", "pt, en ou es")
	preview := flag.String("preview", "", "simula a tela num PNG e recebe comandos pela entrada padrão")
	automatic := flag.Bool("automatic", false, "abre a última leitura e oculta a saída de desenvolvimento")
	launchLog := flag.String("launch-log", "", "registra os marcos da sessão automática")
	displayLease := flag.String("display-lease", "", "diretório temporário do controle de tela")
	bootMarker := flag.String("boot-marker", "", "arquivo que mantém a sessão automática ativa")
	orientationState := flag.String("orientation-state", "", "posição física verificada do Oasis")
	flag.Parse()

	labels, ok := translations[*lang]
	if !ok {
		return fmt.Errorf("idioma inválido: %s", *lang)
	}
	style, err := newTypography()
	if err != nil {
		return err
	}
	app := reader{style: style, labels: labels, data: *data, saved: -1, automatic: *automatic, proofLog: *launchLog}
	if *info {
		return app.writeEPUBInfo(os.Stdout, *epub)
	}
	if *library != "" {
		app.shelf = &shelf{dir: filepath.Clean(*library), sample: filepath.Clean(*epub), data: *data}
		app.labels.home = labels.library
		app.restoreLibrary()
	} else {
		if err := app.chooseBook(*epub); err != nil {
			return err
		}
		if app.automatic && app.saved >= 0 {
			app.current, app.reading = app.saved, true
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer stop()
	if *preview != "" {
		app.panel = pngDisplay(*preview)
		return app.simulate(ctx)
	}
	return runOasis(ctx, &app, *displayLease, *bootMarker, *orientationState)
}

func (r *reader) writeEPUBInfo(output io.Writer, filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return err
	}
	archive, err := zip.NewReader(file, stat.Size())
	if err != nil {
		return err
	}
	volume, err := readBook(archive)
	if err != nil {
		return err
	}
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return err
	}
	info := struct {
		Title      string           `json:"titulo"`
		Author     string           `json:"autor,omitempty"`
		ISBN       string           `json:"isbn,omitempty"`
		Format     string           `json:"formato"`
		FileSHA256 string           `json:"sha256_arquivo"`
		Pages      int              `json:"paginas_wing"`
		Progress   *readingProgress `json:"progresso_local_bp,omitempty"`
	}{
		Title: volume.title, Author: volume.author, ISBN: volume.isbn, Format: "epub",
		FileSHA256: hex.EncodeToString(digest.Sum(nil)), Pages: len(paginate(volume, r.style)),
	}
	position, err := loadAnchor(filepath.Join(r.data, volume.key+".json"))
	if err == nil {
		if progress, valid := volume.progressForAnchor(position); valid {
			info.Progress = &progress
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		log.Printf("retomada: %v", err)
	}
	return json.NewEncoder(output).Encode(info)
}

func (r *reader) show(ctx context.Context, flash bool) error {
	return r.present(ctx, r.screenCanvas(), flash)
}

func (r *reader) screenCanvas() *image.Gray {
	if r.settings != settingsClosed {
		return r.settingsCanvas(image.Rectangle{})
	}
	if r.reading {
		return paintPage(r.style, r.labels, r.book, r.pages, r.current, false)
	}
	if r.shelf != nil {
		r.shelf.loadVisibleDetails(r.style)
		return r.shelfCanvas(shelfReady)
	}
	return r.homeCanvas(homeReady)
}

func (r *reader) homeCanvas(feedback homeFeedback) *image.Gray {
	var progress *page
	if r.saved >= 0 {
		progress = &r.pages[r.saved]
	}
	return paintHome(r.style, r.labels, r.book, progress, r.notice, !r.automatic, feedback)
}

func (r *reader) showShelf(ctx context.Context, feedback shelfFeedback, flash bool) error {
	return r.present(ctx, r.shelfCanvas(feedback), flash)
}

func (r *reader) shelfCanvas(feedback shelfFeedback) *image.Gray {
	return paintShelf(r.style, r.labels, r.shelf, r.notice, !r.automatic, feedback)
}

func (r *reader) present(ctx context.Context, canvas *image.Gray, flash bool) error {
	full := flash || r.refreshes >= 5
	if err := r.panel.show(ctx, canvas, full); err != nil {
		return err
	}
	if full {
		r.refreshes = 0
	} else {
		r.refreshes++
	}
	if r.reading {
		log.Printf("%s · %d/%d · %d%%", r.pages[r.current].start.Chapter, r.current+1, len(r.pages), r.pages[r.current].progress.percent())
	}
	if !r.started {
		r.started = true
		r.recordProof("primeira tela: %s", r.screenPosition())
	}
	return nil
}

func (r *reader) screenPosition() string {
	if r.settings != settingsClosed {
		return "configurações"
	}
	if !r.reading {
		return "estante"
	}
	position := r.pages[r.current].start
	return fmt.Sprintf("leitura %d/%d, %s, parágrafo %d, byte %d",
		r.current+1, len(r.pages), position.Chapter, position.Paragraph, position.Byte)
}

func (r *reader) recordProof(format string, args ...any) {
	if r.proofLog == "" {
		return
	}
	file, err := os.OpenFile(r.proofLog, os.O_WRONLY|os.O_APPEND, 0600)
	if err == nil {
		message := fmt.Sprintf(format, args...)
		_, err = fmt.Fprintf(file, "%s · %s\n", time.Now().Format(time.RFC3339), message)
		err = errors.Join(err, file.Sync(), file.Close())
	}
	if err != nil {
		log.Printf("registrar prova: %v", err)
	}
}

func (r *reader) showAndSave(ctx context.Context, flash bool) error {
	if err := r.show(ctx, flash); err != nil {
		return err
	}
	r.readingPending = true
	r.notice = ""
	r.flushReading()
	return nil
}

func (r *reader) flushReading() {
	if err := r.saveReading(); err != nil {
		log.Printf("salvar posição: %v", err)
		r.notice = r.labels.saveFailed
	} else if r.notice == r.labels.saveFailed {
		r.notice = ""
	}
}

func (r *reader) saveReading() error {
	if !r.readingPending {
		return nil
	}
	// A âncora salva pode indicar um ponto dentro da página atual.
	if r.current != r.saved {
		if err := storeAnchor(r.position, r.pages[r.current].start); err != nil {
			return err
		}
		r.saved = r.current
		r.updateShelfProgress()
	}
	if err := r.rememberBook(); err != nil {
		return err
	}
	r.readingPending = false
	return nil
}

func (r *reader) activate(ctx context.Context, flash bool) error {
	r.current = max(r.saved, 0)
	r.reading = true
	return r.showAndSave(ctx, flash)
}

func (r *reader) turn(ctx context.Context, delta int) error {
	if r.settings != settingsClosed {
		return nil
	}
	if !r.reading {
		if r.shelf != nil {
			return r.navigateShelf(ctx, delta)
		}
		if delta > 0 {
			return r.openFromHome(ctx)
		}
		return nil
	}
	next := r.current + delta
	if next < 0 || next >= len(r.pages) {
		return nil
	}
	r.current = next
	return r.showAndSave(ctx, false)
}

func (r *reader) home(ctx context.Context) error {
	var deadline time.Time
	if r.reading {
		canvas := paintPage(r.style, r.labels, r.book, r.pages, r.current, true)
		var err error
		deadline, err = r.showButtonPress(ctx, canvas)
		if err != nil {
			return err
		}
	}
	return r.openHome(ctx, deadline)
}

func (r *reader) openHome(ctx context.Context, deadline time.Time) error {
	r.reading = false
	r.refreshShelf()
	r.flushReading()
	canvas := r.screenCanvas()
	if err := waitForButton(ctx, deadline); err != nil {
		return err
	}
	return r.present(ctx, canvas, false)
}

const buttonFeedbackDuration = 120 * time.Millisecond

func (r *reader) showButtonPress(ctx context.Context, canvas *image.Gray) (time.Time, error) {
	if err := r.panel.show(ctx, canvas, false); err != nil {
		return time.Time{}, err
	}
	r.refreshes++
	// Prepare the destination while the pressed state is visible.
	return time.Now().Add(buttonFeedbackDuration), nil
}

func waitForButton(ctx context.Context, deadline time.Time) error {
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(remaining)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *reader) confirmButton(ctx context.Context, canvas *image.Gray) error {
	deadline, err := r.showButtonPress(ctx, canvas)
	if err != nil {
		return err
	}
	return waitForButton(ctx, deadline)
}

func (r *reader) openFromHome(ctx context.Context) error {
	if err := r.confirmButton(ctx, r.homeCanvas(homeOpening)); err != nil {
		return err
	}
	return r.activate(ctx, false)
}

func (r *reader) touch(ctx context.Context, point image.Point) (exit bool, err error) {
	switch {
	case r.settings != settingsClosed:
		return false, r.touchSettings(ctx, point)
	case r.reading && point.In(footerArea):
		return false, r.home(ctx)
	case !r.reading && !r.automatic && point.In(footerArea):
		if r.shelf != nil {
			return true, r.confirmButton(ctx, r.shelfCanvas(shelfExit))
		}
		return true, r.confirmButton(ctx, r.homeCanvas(homeExiting))
	case !r.reading && r.shelf != nil:
		return false, r.touchShelf(ctx, point)
	case !r.reading && point.In(resumeArea):
		return false, r.openFromHome(ctx)
	}
	return false, nil
}

func (r *reader) simulate(ctx context.Context) error {
	if err := r.show(ctx, true); err != nil {
		return err
	}
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var err error
		switch scanner.Text() {
		case "open":
			if r.shelf != nil && !r.reading {
				err = r.openShelfBook(ctx, r.shelf.selected)
			} else if !r.reading {
				err = r.openFromHome(ctx)
			} else {
				err = r.activate(ctx, true)
			}
		case "next":
			err = r.turn(ctx, 1)
		case "previous":
			err = r.turn(ctx, -1)
		case "home":
			err = r.home(ctx)
		case "sleep":
			err = r.panel.show(ctx, r.sleepCanvas(), true)
		case "exit":
			return nil
		default:
			return fmt.Errorf("comando inválido: %q", scanner.Text())
		}
		if err != nil {
			return err
		}
	}
	return scanner.Err()
}
