package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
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
	pdfHeader = image.Rect(margin+449+24, 40, right, deviceHeaderRuleY)
	pdfBody   = image.Rect(margin, 210, right, 1486)
	pdfZoom   = image.Rect(488, footerActionY, 708, footerActionY+actionHeight)
)

type pdfReading struct {
	title                          string
	file                           []byte
	key                            string
	count, current, requested, pan int
	frame                          *image.Gray
	zoom, readFailed, saveFailed   bool
	tooLarge                       bool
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

func readPDFBytes(ctx context.Context, name string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxPDFBytes {
		return nil, errPDFTooLarge
	}
	data := make([]byte, info.Size())
	const chunk = 128 << 10
	for off := 0; off < len(data); off += chunk {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(file, data[off:min(off+chunk, len(data))]); err != nil {
			return nil, err
		}
	}
	return data, nil
}

func readLocalPDF(ctx context.Context, name, dir string) (result pdfPageResult) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = pdfPageResult{err: fmt.Errorf("erro interno ao abrir PDF: %v", recovered)}
		}
	}()
	data, err := readPDFBytes(ctx, name)
	if err != nil {
		return pdfPageResult{err: err}
	}
	if err := checkPDFImages(ctx, data); err != nil {
		return pdfPageResult{err: err}
	}
	digest := sha256.Sum256(data)
	key := hex.EncodeToString(digest[:])
	if err := ctx.Err(); err != nil {
		return pdfPageResult{err: err}
	}
	position := loadPDFPosition(dir, key)
	// Embedded fonts still work if the local cache is read-only.
	if err := preparePDFFonts(ctx, dir); err != nil && ctx.Err() != nil {
		return pdfPageResult{err: ctx.Err()}
	}
	return renderPDFPage(ctx, data, key, position, pdfFontsPath(dir))
}

func renderPDFPage(ctx context.Context, data []byte, key string, position int, fonts string) (result pdfPageResult) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = pdfPageResult{file: data, key: key, err: fmt.Errorf("erro interno ao renderizar PDF: %v", recovered)}
		}
	}()
	result = pdfPageResult{file: data, key: key}
	if err := ctx.Err(); err != nil {
		result.err = err
		return result
	}
	substitution := pdfviewer.FontSubstitution{DisableSystemDefaults: true}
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
	if err := ctx.Err(); err != nil {
		return pdfPageResult{err: err}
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
	go func() {
		var result pdfPageResult
		defer func() {
			if recovered := recover(); recovered != nil {
				result = pdfPageResult{err: fmt.Errorf("erro interno ao processar PDF: %v", recovered)}
			}
			results <- result
		}()
		result = render(background)
	}()
	return nil
}

func (r *reader) finishPDF(ctx context.Context, result pdfPageResult, redraw bool) error {
	r.cancelPDF()
	if r.settings != settingsPDF {
		return nil
	}
	state := &r.pdf
	state.readFailed = result.err != nil
	state.tooLarge = errors.Is(result.err, errPDFTooLarge)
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
			return r.redrawArea(ctx, pdfHeader)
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
		return renderPDFPage(ctx, data, key, next, pdfFontsPath(dir))
	})
}

func (r *reader) pdfCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style, state := blank(), r.listTypography(), r.pdf
	text := r.pairingText
	paintMark(canvas, style)
	title := ellipsis(style.ui, state.title, pdfHeader.Dx())
	write(canvas, style.ui, right-measure(style.ui, title), 94, title, ink)
	rect(canvas, image.Rect(margin, deviceHeaderRuleY, right, deviceHeaderRuleY+2), rule)
	if state.frame != nil {
		drawPDFPage(canvas, state.frame, state.zoom, state.pan)
	}
	var status string
	switch {
	case state.work != nil && state.frame == nil:
		status = text("Abrindo PDF…", "Opening PDF…", "Abriendo PDF…")
	case state.work != nil:
		status = fmt.Sprintf(text("Abrindo página %d…", "Opening page %d…", "Abriendo página %d…"), state.requested+1)
	case state.tooLarge:
		status = text("PDF ou imagem grande demais.", "PDF or image too large.", "PDF o imagen demasiado grande.")
	case state.readFailed:
		status = text("Erro ao abrir a página.", "Couldn’t open this page.", "Error al abrir la página.")
	case state.saveFailed:
		status = text("Página ainda não salva.", "Page still unsaved.", "Página aún sin guardar.")
	default:
		status = fmt.Sprintf(text("Página %d de %d", "Page %d of %d", "Página %d de %d"), state.current+1, state.count)
	}
	if state.zoom && state.work == nil && !state.readFailed && !state.saveFailed {
		_, steps, horizontal := pdfViewport(state.frame.Bounds(), state.pan)
		if steps > 1 {
			axis := "↑↓"
			if horizontal {
				axis = "←→"
			}
			status += fmt.Sprintf(" · %s %d/%d", axis, state.pan+1, steps)
		}
	}
	status = ellipsis(style.settingsDetail, status, pdfHeader.Dx())
	write(canvas, style.settingsDetail, right-measure(style.settingsDetail, status), 152, status, ink)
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

// Space the views evenly. Neighbouring crops overlap even on long strips.
func pdfViewport(source image.Rectangle, pan int) (image.Rectangle, int, bool) {
	horizontal := source.Dx()*pdfBody.Dy() >= source.Dy()*pdfBody.Dx()
	length, visible := source.Dy(), source.Dx()*pdfBody.Dy()/pdfBody.Dx()
	if horizontal {
		length, visible = source.Dx(), source.Dy()*pdfBody.Dx()/pdfBody.Dy()
	}
	visible = max(1, visible)
	step := max(1, visible*9/10)
	distance := length - visible
	last := (distance + step - 1) / step
	offset := distance * min(max(0, pan), last) / max(1, last)
	if horizontal {
		source.Min.X += offset
		source.Max.X = source.Min.X + visible
	} else {
		source.Min.Y += offset
		source.Max.Y = source.Min.Y + visible
	}
	return source, last + 1, horizontal
}

func drawPDFPage(canvas, frame *image.Gray, zoom bool, pan int) {
	source := frame.Bounds()
	target := fitEPUBPicture(source.Size(), pdfBody)
	if zoom {
		source, _, _ = pdfViewport(source, pan)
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
		_, steps, horizontal := pdfViewport(state.frame.Bounds(), state.pan)
		forward := point.Y >= pdfBody.Min.Y+pdfBody.Dy()/2
		if horizontal {
			forward = point.X >= pdfBody.Min.X+pdfBody.Dx()/2
		}
		next := state.pan - 1
		if forward {
			next = state.pan + 1
		}
		if next < 0 || next >= steps {
			return nil
		}
		state.pan = next
	default:
		return nil
	}
	return r.show(ctx, false)
}

//go:embed recursos/fontes/pdf/*.ttf
var pdfSubstitutes embed.FS

func pdfFontsPath(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "fontes-pdf-v2")
}

// Scan only the small set of licensed fonts prepared for this renderer.
func preparePDFFonts(ctx context.Context, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if dir == "" {
		return nil
	}
	folder := pdfFontsPath(dir)
	if err := os.MkdirAll(folder, 0700); err != nil {
		return err
	}
	install := func(source embed.FS, name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		filename := filepath.Join(folder, filepath.Base(name))
		if _, err := os.Stat(filename); err == nil {
			return nil
		}
		font, err := source.ReadFile(name)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return writeAtomic(folder, filename, func(file *os.File) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			_, err := file.Write(font)
			if err == nil {
				err = ctx.Err()
			}
			return err
		})
	}
	for _, name := range []string{"atkinsonhyperlegiblenext.ttf", "atkinsonhyperlegiblenext-bold.ttf"} {
		if err := install(readingFonts, "recursos/fontes/"+name); err != nil {
			return err
		}
	}
	entries, err := pdfSubstitutes.ReadDir("recursos/fontes/pdf")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := install(pdfSubstitutes, "recursos/fontes/pdf/"+entry.Name()); err != nil {
			return err
		}
	}
	return nil
}
