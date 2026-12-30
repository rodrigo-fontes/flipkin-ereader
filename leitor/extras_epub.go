package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"io"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"

	resize "golang.org/x/image/draw"
)

type epubExtra struct {
	file, fragment, label string
}

type epubExtras struct {
	items                    []epubExtra
	page, selected, notePage int
	lines                    []line
	picture                  image.Image
	zoom, loading, failed    bool
}

var epubExtraZoom = image.Rect(540, footerActionY, 708, footerActionY+actionHeight)

func epubArchiveReference(base, target string) (string, string, bool) {
	ref, err := url.Parse(strings.TrimSpace(target))
	if err != nil || ref.Scheme != "" || ref.Host != "" || ref.User != nil ||
		ref.RawQuery != "" || path.IsAbs(ref.Path) || strings.ContainsAny(ref.Path, "\\\x00") {
		return "", "", false
	}
	key := base
	if ref.Path != "" {
		key = path.Join(path.Dir(base), ref.Path)
	}
	return key, ref.Fragment, key != ".." && !strings.HasPrefix(key, "../")
}

func epubAttribute(el xml.StartElement, key string) string {
	for _, attr := range el.Attr {
		if attr.Name.Local == key {
			return attr.Value
		}
	}
	return ""
}

func epubExtraItems(data []byte, base string) ([]epubExtra, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Entity = xml.HTMLEntity
	var items []epubExtra
	for len(items) < 100 {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		el, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		var file, fragment, label string
		switch el.Name.Local {
		case "img", "image":
			target := epubAttribute(el, "src")
			if el.Name.Local == "image" {
				target = epubAttribute(el, "href")
			}
			file, fragment, ok = epubArchiveReference(base, target)
			ok = ok && target != "" && file != base && fragment == ""
			label = strings.Join(strings.Fields(epubAttribute(el, "alt")), " ")
		case "a":
			file, fragment, ok = epubArchiveReference(base, epubAttribute(el, "href"))
			role := epubAttribute(el, "role")
			kind := strings.Fields(epubAttribute(el, "type"))
			id := strings.ToLower(fragment)
			ok = ok && fragment != "" && (role == "doc-noteref" || slices.Contains(kind, "noteref") ||
				strings.HasPrefix(id, "footnote") || strings.HasPrefix(id, "endnote") ||
				strings.HasPrefix(id, "fn-") || strings.HasPrefix(id, "note-"))
		default:
			continue
		}
		if ok && !slices.ContainsFunc(items, func(item epubExtra) bool { return item.file == file && item.fragment == fragment }) {
			items = append(items, epubExtra{file, fragment, label})
		}
	}
	return items, nil
}

// Id em elemento de linha (o link de retorno da nota) sobe para o bloco que o
// contém; o rótulo do próprio link não entra no texto.
func epubNoteBlockElement(name string) bool {
	switch name {
	case "p", "li", "aside", "div", "section", "blockquote", "td", "th", "dd", "dt", "caption", "figcaption", "pre",
		"h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}
	return false
}

func epubNote(data []byte, id string) (string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Entity = xml.HTMLEntity
	var note, before strings.Builder
	depth, capture, hidden, skip, blockDepth := 0, 0, 0, 0, 0
	for note.Len() < 12000 {
		token, err := decoder.Token()
		if err != nil {
			return "", err
		}
		switch el := token.(type) {
		case xml.StartElement:
			depth++
			if capture == 0 && epubAttribute(el, "id") == id {
				if epubNoteBlockElement(el.Name.Local) || blockDepth == 0 {
					capture = depth
				} else {
					capture = blockDepth
					note.WriteString(before.String())
					skip = depth
				}
			}
			if capture > 0 && hidden == 0 {
				role := epubAttribute(el, "role")
				kind := strings.Fields(epubAttribute(el, "type"))
				if el.Name.Local == "script" || el.Name.Local == "style" || role == "doc-backlink" || slices.Contains(kind, "backlink") {
					hidden = depth
				}
			}
			if epubNoteBlockElement(el.Name.Local) {
				if capture == 0 {
					before.Reset()
				}
				blockDepth = depth
			}
		case xml.CharData:
			if hidden != 0 || (skip != 0 && depth >= skip) {
				continue
			}
			if capture != 0 {
				note.Write(el[:min(len(el), 12000-note.Len())])
			} else if blockDepth != 0 {
				before.Write(el)
			}
		case xml.EndElement:
			if depth == capture {
				return strings.Join(strings.Fields(note.String()), " "), nil
			}
			if hidden == depth {
				hidden = 0
			}
			if skip == depth {
				skip = 0
			}
			if blockDepth == depth {
				blockDepth = 0
			}
			// A quebra de linha antes da âncora também separa as palavras.
			if capture == 0 && el.Name.Local == "br" {
				before.WriteByte(' ')
			}
			if capture > 0 && hidden == 0 {
				switch el.Name.Local {
				case "p", "li", "br", "div":
					note.WriteByte(' ')
				}
			}
			depth--
		}
	}
	return strings.ToValidUTF8(strings.Join(strings.Fields(note.String()), " "), ""), nil
}

func (r *reader) readEPUBExtraFile(name string) ([]byte, error) {
	file, err := os.Open(r.bookPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if r.book.source != nil && !sameEPUBFile(r.book.source, info) {
		return nil, errors.New("arquivo EPUB alterado")
	}
	archive, err := zip.NewReader(file, info.Size())
	if err != nil {
		return nil, err
	}
	for _, entry := range archive.File {
		if entry.Name == name {
			return readEntry(entry)
		}
	}
	return nil, os.ErrNotExist
}

func (r *reader) epubExtrasLabel() string {
	return r.pairingText("Notas de rodapé e imagens", "Footnotes and images", "Notas al pie e imágenes")
}

func (r *reader) openEPUBExtras(ctx context.Context) error {
	if r.current < 0 || r.current >= len(r.pages) {
		return nil
	}
	r.settings = settingsEPUBExtras
	r.epubExtras = epubExtras{selected: -1, loading: true}
	if err := r.show(ctx, false); err != nil {
		return err
	}
	chapter := r.book.chapters[r.pages[r.current].chapter].href
	data, err := r.readEPUBExtraFile(chapter)
	if err == nil {
		r.epubExtras.items, err = epubExtraItems(data, chapter)
	}
	r.epubExtras.loading, r.epubExtras.failed = false, err != nil
	return r.show(ctx, false)
}

func (r *reader) openEPUBExtra(ctx context.Context, index int) error {
	state := &r.epubExtras
	state.selected, state.notePage, state.zoom = index, 0, false
	state.lines, state.picture = nil, nil
	state.loading, state.failed = true, false
	if err := r.show(ctx, false); err != nil {
		return err
	}
	item := state.items[index]
	data, err := r.readEPUBExtraFile(item.file)
	if err == nil && item.fragment != "" {
		var note string
		note, err = epubNote(data, item.fragment)
		state.lines = wrap(r.listTypography().detail, note, epubNoteCard.Dx()-76)
		state.failed = note == ""
	} else if err == nil {
		state.picture, err = decodeEPUBPicture(data)
	}
	state.loading, state.failed = false, state.failed || err != nil
	return r.show(ctx, false)
}

func decodeEPUBPicture(data []byte) (image.Image, error) {
	const maxPixels = 6_000_000
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxPixels/config.Height {
		return nil, errors.New("imagem EPUB grande demais")
	}
	picture, _, err := image.Decode(bytes.NewReader(data))
	return picture, err
}

const epubNoteRows = 12

var epubNoteCard = image.Rect(margin, 500, right, 1480)

func (r *reader) epubNoteCanvas(state epubExtras) *image.Gray {
	canvas, style := r.readingCanvas(false), r.listTypography()
	petRestPanel(canvas, epubNoteCard)
	x := epubNoteCard.Min.X + 38
	item := state.items[state.selected]
	title := r.epubExtraTitle(item, state.selected)
	write(canvas, style.action, x, 586, title, ink)
	rect(canvas, image.Rect(x, 616, epubNoteCard.Max.X-38, 619), rule)
	switch {
	case state.loading:
		write(canvas, style.detail, x, 687, r.pairingText("Abrindo…", "Opening…", "Abriendo…"), ink)
	case state.failed:
		write(canvas, style.detail, x, 687, r.pairingText("Não foi possível abrir esta nota.", "Couldn't open this footnote.", "No se pudo abrir esta nota."), ink)
	default:
		first := state.notePage * epubNoteRows
		for i, row := range state.lines[first:min(first+epubNoteRows, len(state.lines))] {
			write(canvas, style.detail, x, 671+i*59, row.text, ink)
		}
	}
	rect(canvas, image.Rect(0, footerActionY, width, height), white)
	footer(canvas, style, r.pairingText("Voltar à lista", "Back to list", "Volver a la lista"), false)
	if state.notePage > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, false)
	}
	if (state.notePage+1)*epubNoteRows < len(state.lines) {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, false)
	}
	return canvas
}

func (r *reader) epubExtrasCanvas(pressed image.Rectangle) *image.Gray {
	state := r.epubExtras
	if state.selected >= 0 && state.items[state.selected].fragment != "" {
		return r.epubNoteCanvas(state)
	}
	canvas, style := blank(), r.listTypography()
	text := r.pairingText
	title, back := r.epubExtrasLabel(), r.labels.cancel
	index, pages := state.page, max(1, (len(state.items)+r.chaptersPerPage()-1)/r.chaptersPerPage())
	if state.selected >= 0 {
		title, back = r.epubExtraTitle(state.items[state.selected], state.selected), text("Voltar à lista", "Back to list", "Volver a la lista")
	}
	paintSettingsHeader(canvas, style, title)
	switch {
	case state.loading:
		write(canvas, style.detail, margin, 286, text("Abrindo…", "Opening…", "Abriendo…"), ink)
	case state.failed:
		write(canvas, style.detail, margin, 286, text("Não foi possível abrir este conteúdo.", "Couldn't open this content.", "No se pudo abrir este contenido."), ink)
	case state.picture != nil:
		area := image.Rect(margin, 235, right, 1475)
		source := state.picture.Bounds()
		if state.zoom {
			source = source.Inset(min(source.Dx(), source.Dy()) / 5)
		}
		target := fitEPUBPicture(source.Size(), area)
		resize.BiLinear.Scale(canvas, target, state.picture, source, draw.Over, nil)
		label := text("Ampliar", "Zoom", "Ampliar")
		if state.zoom {
			label = text("Ajustar", "Fit", "Ajustar")
		}
		centeredButton(canvas, style.ui, epubExtraZoom, label, pressed == epubExtraZoom)
	case len(state.items) == 0:
		write(canvas, style.detail, margin, 286, text("Sem notas ou imagens neste capítulo.", "No footnotes or images in this chapter.", "No hay notas ni imágenes en este capítulo."), ink)
	default:
		first := state.page * r.chaptersPerPage()
		for i, item := range state.items[first:min(first+r.chaptersPerPage(), len(state.items))] {
			paintSettingsEntry(canvas, style, r.chapterListRow(i), r.epubExtraTitle(item, first+i), item.label, iconReading, pressed)
		}
	}
	footer(canvas, style, back, pressed == footerArea)
	if index > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, pressed == chaptersPrevious)
	}
	if index+1 < pages {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, pressed == chaptersNext)
	}
	return canvas
}

func fitEPUBPicture(size image.Point, area image.Rectangle) image.Rectangle {
	w, h := area.Dx(), area.Dy()
	if int64(size.X)*int64(h) > int64(size.Y)*int64(w) {
		h = max(1, int(int64(size.Y)*int64(w)/int64(size.X)))
	} else {
		w = max(1, int(int64(size.X)*int64(h)/int64(size.Y)))
	}
	x, y := area.Min.X+(area.Dx()-w)/2, area.Min.Y+(area.Dy()-h)/2
	return image.Rect(x, y, x+w, y+h)
}

func (r *reader) epubExtraTitle(item epubExtra, index int) string {
	if item.fragment != "" {
		return fmt.Sprintf(r.pairingText("Nota de rodapé %d", "Footnote %d", "Nota al pie %d"), index+1)
	}
	return fmt.Sprintf(r.pairingText("Imagem %d", "Image %d", "Imagen %d"), index+1)
}

func (r *reader) touchEPUBExtras(ctx context.Context, point image.Point) error {
	state := &r.epubExtras
	if point.In(footerArea) {
		if state.selected < 0 {
			r.settings = settingsClosed
			r.epubExtras = epubExtras{}
		} else {
			state.selected, state.failed = -1, false
			state.lines, state.picture = nil, nil
		}
		return r.show(ctx, false)
	}
	if state.picture != nil && point.In(epubExtraZoom) {
		state.zoom = !state.zoom
		return r.show(ctx, false)
	}
	first, size, total := state.page, r.chaptersPerPage(), len(state.items)
	index := &state.page
	if state.selected >= 0 {
		first, size, total = state.notePage, epubNoteRows, len(state.lines)
		index = &state.notePage
	}
	switch {
	case point.In(chaptersPrevious) && first > 0:
		*index--
	case point.In(chaptersNext) && (first+1)*size < total:
		*index++
	default:
		if state.selected >= 0 {
			return nil
		}
		for i := first * size; i < min((first+1)*size, total); i++ {
			if point.In(r.chapterListRow(i - first*size)) {
				return r.openEPUBExtra(ctx, i)
			}
		}
		return nil
	}
	return r.show(ctx, false)
}
