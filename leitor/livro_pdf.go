package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	pdfviewer "github.com/tucats/pdf-viewer"
	resize "golang.org/x/image/draw"
)

const (
	maxPDFBytes   = 32 << 20
	pdfRasterSize = 2048
)

var (
	pdfBody = image.Rect(margin, 210, right, 1486)
	pdfZoom = image.Rect(488, footerActionY, 708, footerActionY+actionHeight)
)

type pdfReading struct {
	title                          string
	file                           []byte
	key                            string
	count, current, requested, pan int
	frame                          *image.Gray
	zoom, readFailed, saveFailed   bool
	work                           <-chan pdfPageResult
	cancel                         context.CancelFunc
}

type pdfPageResult struct {
	file        []byte
	key         string
	count, page int
	frame       *image.Gray
	err         error
}

func isPDFBook(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".pdf")
}

func readLocalPDF(ctx context.Context, name, dir string) pdfPageResult {
	file, err := os.Open(name)
	if err != nil {
		return pdfPageResult{err: err}
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxPDFBytes+1))
	if err != nil {
		return pdfPageResult{err: err}
	}
	if len(data) > maxPDFBytes {
		return pdfPageResult{err: errors.New("PDF acima do limite local")}
	}
	digest := sha256.Sum256(data)
	key := hex.EncodeToString(digest[:])
	position := loadPDFPosition(dir, key)
	return renderPDFPage(ctx, data, key, position, preparePDFFonts(dir))
}

func renderPDFPage(ctx context.Context, data []byte, key string, position int, fonts string) pdfPageResult {
	result := pdfPageResult{file: data, key: key}
	if err := ctx.Err(); err != nil {
		result.err = err
		return result
	}
	substitution := pdfviewer.FontSubstitution{}
	if fonts != "" {
		substitution.Directories = []string{fonts}
	}
	doc, err := pdfviewer.Open(bytes.NewReader(data), int64(len(data)), pdfviewer.WithFontSubstitution(substitution))
	if err != nil {
		result.err = err
		return result
	}
	defer doc.Close()
	result.count = doc.PageCount()
	if result.count <= 0 {
		result.err = errors.New("PDF sem páginas")
		return result
	}
	result.page = min(max(0, position), result.count-1)
	page, err := doc.Page(result.page)
	if err != nil {
		result.err = err
		return result
	}
	bounds := page.Bounds()
	side := max(bounds.Width(), bounds.Height())
	if side <= 0 || math.IsNaN(side) || math.IsInf(side, 0) {
		result.err = errors.New("página PDF sem dimensões válidas")
		return result
	}
	img, err := page.Render(ctx, pdfviewer.RenderOptions{Scale: pdfRasterSize / side})
	if err != nil {
		result.err = err
		return result
	}
	result.frame = image.NewGray(img.Bounds())
	draw.Draw(result.frame, result.frame.Bounds(), img, img.Bounds().Min, draw.Src)
	return result
}

func pdfPositionPath(dir, key string) string {
	return filepath.Join(dir, key+".pdf-posicao.json")
}

func loadPDFPosition(dir, key string) int {
	file, err := os.Open(pdfPositionPath(dir, key))
	if err != nil {
		return 0
	}
	defer file.Close()

	var position int
	if json.NewDecoder(io.LimitReader(file, 64)).Decode(&position) != nil {
		return 0
	}
	return position
}

func (r *reader) openPDF(ctx context.Context, item shelfBook) error {
	r.cancelPDF()
	r.settings = settingsPDF
	r.quickHandleUntil = time.Time{}
	r.pdf = pdfReading{title: item.title}
	dir := r.data
	return r.startPDFWork(ctx, func(ctx context.Context) pdfPageResult {
		return readLocalPDF(ctx, item.path, dir)
	})
}

func (r *reader) cancelPDF() {
	if r.pdf.cancel != nil {
		r.pdf.cancel()
	}
	r.pdf.work, r.pdf.cancel = nil, nil
}

func (r *reader) startPDFWork(ctx context.Context, render func(context.Context) pdfPageResult) error {
	background, cancel := context.WithCancel(ctx)
	results := make(chan pdfPageResult, 1)
	r.pdf.work, r.pdf.cancel = results, cancel
	if err := r.show(ctx, false); err != nil {
		r.cancelPDF()
		return err
	}
	if _, native := r.panel.(regionDisplay); !native {
		return r.finishPDF(ctx, render(background), true)
	}
	go func() { results <- render(background) }()
	return nil
}

func (r *reader) finishPDF(ctx context.Context, result pdfPageResult, redraw bool) error {
	r.cancelPDF()
	if r.settings != settingsPDF {
		return nil
	}
	state := &r.pdf
	state.readFailed = result.err != nil
	if result.err == nil {
		state.file, state.key, state.count = result.file, result.key, result.count
		state.current, state.frame, state.pan = result.page, result.frame, 0
	}
	if redraw {
		if err := r.show(ctx, false); err != nil {
			return err
		}
	}
	if result.err == nil && r.data != "" {
		err := writeAtomic(r.data, pdfPositionPath(r.data, state.key), func(file *os.File) error {
			return json.NewEncoder(file).Encode(state.current)
		})
		changed := state.saveFailed != (err != nil)
		state.saveFailed = err != nil
		if changed && redraw {
			return r.redrawArea(ctx, image.Rect(margin, 145, right, 208))
		}
	}
	return nil
}

func (r *reader) turnPDF(ctx context.Context, delta int) error {
	state := &r.pdf
	if state.work != nil || state.frame == nil {
		return nil
	}
	next := state.current + delta
	if next < 0 || next >= state.count {
		return nil
	}
	data, key, dir := state.file, state.key, r.data
	state.requested = next
	state.readFailed = false
	return r.startPDFWork(ctx, func(ctx context.Context) pdfPageResult {
		return renderPDFPage(ctx, data, key, next, preparePDFFonts(dir))
	})
}

func (r *reader) pdfCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style, state := blank(), r.listTypography(), r.pdf
	text := r.pairingText
	paintSettingsHeader(canvas, style, ellipsis(style.shelfHeading, state.title, right-margin))
	if state.frame != nil {
		drawPDFPage(canvas, state.frame, state.zoom, state.pan)
	}
	var status string
	switch {
	case state.work != nil && state.frame == nil:
		status = text("Abrindo PDF…", "Opening PDF…", "Abriendo PDF…")
	case state.work != nil:
		status = fmt.Sprintf(text("Abrindo página %d…", "Opening page %d…", "Abriendo página %d…"), state.requested+1)
	case state.readFailed:
		status = text("O Reader não conseguiu exibir esta página.", "The Reader couldn't display this page.", "El Reader no pudo mostrar esta página.")
	case state.saveFailed:
		status = text("Página ainda não salva.", "Page still unsaved.", "Página aún sin guardar.")
	default:
		status = fmt.Sprintf(text("Página %d de %d", "Page %d of %d", "Página %d de %d"), state.current+1, state.count)
	}
	write(canvas, style.settingsDetail, margin, 207, status, ink)
	footer(canvas, style, r.labels.library, pressed == footerArea)
	if state.frame == nil {
		return canvas
	}
	label := text("Ampliar", "Zoom", "Ampliar")
	if state.zoom {
		label = text("Ajustar", "Fit", "Ajustar")
	}
	centeredButton(canvas, style.ui, pdfZoom, label, pressed == pdfZoom)
	if state.current > 0 && state.work == nil {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, pressed == chaptersPrevious)
	}
	if state.current+1 < state.count && state.work == nil {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, pressed == chaptersNext)
	}
	return canvas
}

func drawPDFPage(canvas, frame *image.Gray, zoom bool, pan int) {
	source := frame.Bounds()
	target := fitEPUBPicture(source.Size(), pdfBody)
	if zoom && source.Dx()*pdfBody.Dy() < source.Dy()*pdfBody.Dx() {
		visible := max(1, source.Dx()*pdfBody.Dy()/pdfBody.Dx())
		top := (source.Dy() - visible) * pan / 2
		source.Min.Y += top
		source.Max.Y = source.Min.Y + visible
		target = pdfBody
	} else if zoom {
		visible := max(1, source.Dy()*pdfBody.Dx()/pdfBody.Dy())
		left := (source.Dx() - visible) * pan / 2
		source.Min.X += left
		source.Max.X = source.Min.X + visible
		target = pdfBody
	}
	resize.BiLinear.Scale(canvas, target, frame, source, draw.Src, nil)
}

func (r *reader) touchPDF(ctx context.Context, point image.Point) error {
	state := &r.pdf
	switch {
	case point.In(footerArea):
		r.cancelPDF()
		r.pdf = pdfReading{}
		r.settings = settingsClosed
	case point.In(chaptersPrevious):
		return r.turnPDF(ctx, -1)
	case point.In(chaptersNext):
		return r.turnPDF(ctx, 1)
	case state.frame == nil || state.work != nil:
		return nil
	case point.In(pdfZoom):
		state.zoom = !state.zoom
		state.pan = 0
	case state.zoom && point.In(pdfBody):
		pos, extent := point.Y-pdfBody.Min.Y, pdfBody.Dy()
		if state.frame.Bounds().Dx()*pdfBody.Dy() >= state.frame.Bounds().Dy()*pdfBody.Dx() {
			pos, extent = point.X-pdfBody.Min.X, pdfBody.Dx()
		}
		state.pan = min(2, pos*3/extent)
	default:
		return nil
	}
	return r.show(ctx, false)
}

// PDF files may refer to fonts without embedding them. Use fonts that already
// ship under the Reader's font licenses when the operating system lacks them.
func preparePDFFonts(dir string) string {
	if dir == "" {
		return ""
	}
	folder := filepath.Join(dir, "fontes-pdf")
	if err := os.MkdirAll(folder, 0700); err != nil {
		return ""
	}
	for _, name := range []string{"charis-regular.ttf", "charis-bold.ttf", "charis-italic.ttf", "charis-bolditalic.ttf", "atkinsonhyperlegiblenext.ttf", "atkinsonhyperlegiblenext-bold.ttf"} {
		filename := filepath.Join(folder, name)
		if _, err := os.Stat(filename); err == nil {
			continue
		}
		font, err := readingFonts.ReadFile("recursos/fontes/" + name)
		if err != nil {
			continue
		}
		_ = writeAtomic(folder, filename, func(file *os.File) error {
			_, err := file.Write(font)
			return err
		})
	}
	return folder
}
