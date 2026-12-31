package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"strings"
	"unicode"
)

const maxBookTextBytes = 50 << 20

var errBookTextTooLarge = errors.New("o texto acumulado do EPUB excede 50 MiB")

var errEmptyChapter = errors.New("capítulo sem texto legível")

// legacyBookKey calcula a chave parcial usada nos registros do plugin.
func legacyBookKey(file io.ReaderAt, size int64) (string, error) {
	offsets := [...]int64{0, 1 << 10, 1 << 12, 1 << 14, 1 << 16, 1 << 18, 1 << 20, 1 << 22, 1 << 24, 1 << 26, 1 << 28, 1 << 30}
	var sample [1024]byte
	digest := md5.New()
	for _, offset := range offsets {
		if offset >= size {
			break
		}
		length := min(int64(len(sample)), size-offset)
		if _, err := file.ReadAt(sample[:length], offset); err != nil {
			return "", err
		}
		digest.Write(sample[:length])
	}
	return "md5p:" + hex.EncodeToString(digest.Sum(nil)), nil
}

type book struct {
	title, author, isbn, key, coverPath string
	partialKey                          string
	language                            string
	chapters                            []chapter
	length                              int
	source                              fs.FileInfo
}

type chapter struct {
	href, title string
	language    string
	paragraphs  []string
	layout      map[int]paragraphBreaks
	emphasis    map[int][]emphasisSpan
	offset      int
}

type paragraphBreaks struct {
	forced, nonbreaking []int
}

// Keep the normalized text used by saved positions and record the publisher's
// whitespace separately. Both sets of offsets refer to that normalized text.
func (c *chapter) appendParagraph(raw string, explicit []int, rawStyles []emphasisSpan) {
	var breaks paragraphBreaks
	var styles []emphasisSpan
	var text strings.Builder
	var space, forced, nonbreaking bool
	for offset, character := range raw {
		if unicode.IsSpace(character) {
			space = text.Len() > 0
			if len(explicit) > 0 && offset == explicit[0] {
				forced = true
				explicit = explicit[1:]
			}
			nonbreaking = nonbreaking || character == '\u00a0' || character == '\u202f'
			continue
		}
		if space {
			if forced {
				breaks.forced = append(breaks.forced, text.Len())
			} else if nonbreaking {
				breaks.nonbreaking = append(breaks.nonbreaking, text.Len())
			}
			text.WriteByte(' ')
		}
		style, rest := emphasisAt(rawStyles, offset)
		rawStyles = rest
		start := text.Len()
		text.WriteRune(character)
		styles = addEmphasis(styles, start, text.Len(), style)
		space, forced, nonbreaking = false, false, false
	}
	if text.Len() == 0 {
		return
	}
	if len(breaks.forced)+len(breaks.nonbreaking) != 0 {
		if c.layout == nil {
			c.layout = make(map[int]paragraphBreaks)
		}
		c.layout[len(c.paragraphs)] = breaks
	}
	if len(styles) > 0 {
		if c.emphasis == nil {
			c.emphasis = make(map[int][]emphasisSpan)
		}
		c.emphasis[len(c.paragraphs)] = styles
	}
	c.paragraphs = append(c.paragraphs, text.String())
}

type packageXML struct {
	UniqueIdentifier string   `xml:"unique-identifier,attr"`
	Title            string   `xml:"metadata>title"`
	Language         string   `xml:"metadata>language"`
	Publisher        string   `xml:"metadata>publisher"`
	PublicationDate  string   `xml:"metadata>date"`
	Creators         []string `xml:"metadata>creator"`
	Sources          []struct {
		ID    string `xml:"id,attr"`
		Value string `xml:",chardata"`
	} `xml:"metadata>source"`
	Identifiers []struct {
		ID     string `xml:"id,attr"`
		Scheme string `xml:"scheme,attr"`
		Value  string `xml:",chardata"`
	} `xml:"metadata>identifier"`
	Metadata []struct {
		Name     string `xml:"name,attr"`
		Content  string `xml:"content,attr"`
		Property string `xml:"property,attr"`
		Scheme   string `xml:"scheme,attr"`
		Refines  string `xml:"refines,attr"`
		Value    string `xml:",chardata"`
	} `xml:"metadata>meta"`
	Manifest []struct {
		ID         string `xml:"id,attr"`
		Href       string `xml:"href,attr"`
		Type       string `xml:"media-type,attr"`
		Properties string `xml:"properties,attr"`
	} `xml:"manifest>item"`
	Guide []struct {
		Type string `xml:"type,attr"`
		Href string `xml:"href,attr"`
	} `xml:"guide>reference"`
	Spine struct {
		TOC   string `xml:"toc,attr"`
		Items []struct {
			ID     string `xml:"idref,attr"`
			Linear string `xml:"linear,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

func openBook(filename string) (*book, error) {
	return openBookContext(context.Background(), filename)
}

func openBookContext(ctx context.Context, filename string) (*book, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil {
		return nil, err
	}
	archive, err := zip.NewReader(file, before.Size())
	if err != nil {
		return nil, err
	}
	volume, err := readBookContext(ctx, archive)
	if err != nil {
		return nil, err
	}
	// A identificação para o app é opcional e só é lida ao abrir o arquivo.
	volume.partialKey, _ = legacyBookKey(file, before.Size())
	actual, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !sameEPUBFile(before, actual) {
		return nil, fmt.Errorf("o EPUB mudou durante a abertura")
	}
	volume.source = before
	return volume, nil
}

func sameEPUBFile(before, actual fs.FileInfo) bool {
	return before != nil && actual != nil && os.SameFile(before, actual) && before.Size() == actual.Size() && before.ModTime().Equal(actual.ModTime())
}

func readBook(archive *zip.Reader) (*book, error) {
	return readBookContext(context.Background(), archive)
}

// mediaTypeBase remove o parâmetro de charset (e espaços) e normaliza caixa, para comparar o tipo do item do manifest.
func mediaTypeBase(mediaType string) string {
	if i := strings.Index(mediaType, ";"); i >= 0 {
		mediaType = mediaType[:i]
	}
	return strings.ToLower(strings.TrimSpace(mediaType))
}

// isSpineText diz se o item do manifest é texto legível pelo leitor. Itens de outro tipo no spine (capa SVG, imagem,
// fonte, CSS etc.) são pulados em vez de derrubar o livro inteiro.
func isSpineText(mediaType string) bool {
	switch mediaTypeBase(mediaType) {
	case "application/xhtml+xml", "text/html":
		return true
	}
	return false
}

type manifestItem struct {
	href string
	text bool
	html bool
}

func readBookContext(ctx context.Context, archive *zip.Reader) (*book, error) {
	files, packagePath, opf, err := epubPackage(archive)
	if err != nil {
		return nil, err
	}
	title := epubTitle(opf)
	if title == "" {
		return nil, fmt.Errorf("EPUB sem título")
	}

	manifest := make(map[string]manifestItem)
	for _, ref := range opf.Manifest {
		base := mediaTypeBase(ref.Type)
		manifest[ref.ID] = manifestItem{href: ref.Href, text: isSpineText(ref.Type), html: base == "text/html"}
	}

	result := &book{title: title, author: epubAuthor(opf), isbn: epubISBN(opf), coverPath: epubCoverPath(files, packagePath, opf), language: opf.Language}
	if err := readBookText(ctx, result, files, packagePath, opf, manifest, false); err != nil {
		return nil, err
	}
	// Só recorre a texto em divs se o livro inteiro não tiver parágrafos.
	// Assim, livros que já abriam mantêm seus capítulos e suas âncoras.
	if len(result.chapters) == 0 {
		if err := readBookText(ctx, result, files, packagePath, opf, manifest, true); err != nil {
			return nil, err
		}
	}
	if len(result.chapters) == 0 {
		return nil, fmt.Errorf("EPUB sem capítulos legíveis")
	}
	return result, nil
}

func readBookText(ctx context.Context, result *book, files map[string]*zip.File, packagePath string, opf packageXML, manifest map[string]manifestItem, divText bool) error {
	digest := sha256.New()
	fmt.Fprintf(digest, "%q\n", result.title)
	for _, entry := range opf.Spine.Items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Linear == "no" {
			continue
		}
		item, ok := manifest[entry.ID]
		if !ok {
			return fmt.Errorf("entrada XHTML inválida: %s", entry.ID)
		}
		if !item.text {
			continue // item de spine que não é texto (capa SVG, imagem etc.): pula sem derrubar o livro
		}
		ref, err := url.Parse(item.href)
		if err != nil || ref.Path == "" || ref.Host != "" || ref.Scheme != "" || path.IsAbs(ref.Path) {
			return fmt.Errorf("entrada XHTML inválida: %s", entry.ID)
		}
		href := path.Join(path.Dir(packagePath), ref.Path)
		if href == ".." || strings.HasPrefix(href, "../") {
			return fmt.Errorf("caminho EPUB inválido: %s", href)
		}
		data, err := readEntry(files[href])
		if err != nil {
			return fmt.Errorf("%s: %w", href, err)
		}
		section, err := readChapter(href, data, divText, item.html)
		if errors.Is(err, errEmptyChapter) {
			continue
		}
		if err != nil {
			if item.html {
				continue // HTML5 comum que o parser tolerante ainda não aceitar não derruba o livro inteiro
			}
			return fmt.Errorf("%s: %w", href, err)
		}
		section.offset = result.length
		for _, paragraph := range section.paragraphs {
			length := len(paragraph) + 1
			if length > maxBookTextBytes-result.length {
				return errBookTextTooLarge
			}
			result.length += length
		}
		fmt.Fprintf(digest, "%q\n%x\n", href, sha256.Sum256(data))
		result.chapters = append(result.chapters, section)
	}
	result.key = hex.EncodeToString(digest.Sum(nil))
	return nil
}

func epubTitle(opf packageXML) string {
	return strings.Join(strings.Fields(opf.Title), " ")
}

func epubAuthor(opf packageXML) string {
	var authors []string
	for _, creator := range opf.Creators {
		if author := strings.Join(strings.Fields(creator), " "); author != "" {
			authors = append(authors, author)
		}
	}
	return strings.Join(authors, ", ")
}

func epubISBN(opf packageXML) string {
	refined := make(map[string]bool)
	for _, meta := range opf.Metadata {
		if meta.Property != "identifier-type" || meta.Scheme != "onix:codelist5" {
			continue
		}
		if id, ok := strings.CutPrefix(meta.Refines, "#"); ok && id != "" {
			switch strings.TrimSpace(meta.Value) {
			case "02", "15": // ISBN-10 and ISBN-13 in ONIX list 5.
				refined[id] = true
			}
		}
	}
	var isbn string
	for _, id := range opf.Identifiers {
		value := strings.TrimSpace(id.Value)
		const prefix = "urn:isbn:"
		if strings.HasPrefix(strings.ToLower(value), prefix) {
			value = value[len(prefix):]
		} else if !refined[id.ID] && !strings.EqualFold(id.Scheme, "ISBN") {
			continue
		}
		number := normalizeISBN(value)
		if number == "" {
			continue
		}
		if id.ID != "" && id.ID == opf.UniqueIdentifier {
			return number
		}
		if isbn == "" {
			isbn = number
		}
	}
	return isbn
}

func normalizeISBN(value string) string {
	number := strings.Map(func(r rune) rune {
		if r == '-' || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToUpper(r)
	}, value)
	switch len(number) {
	case 10:
		sum := 0
		for i := range len(number) {
			digit := number[i] - '0'
			if i == 9 && number[i] == 'X' {
				digit = 10
			} else if digit > 9 {
				return ""
			}
			sum += (10 - i) * int(digit)
		}
		if sum%11 == 0 {
			body := "978" + number[:9]
			return body + string(isbn13CheckDigit(body))
		}
	case 13:
		if (strings.HasPrefix(number, "978") || strings.HasPrefix(number, "979") && number[3] != '0') &&
			strings.IndexFunc(number, func(r rune) bool { return r < '0' || r > '9' }) < 0 &&
			isbn13CheckDigit(number[:12]) == number[12] {
			return number
		}
	}
	return ""
}

func isbn13CheckDigit(body string) byte {
	sum := 0
	for i := range len(body) {
		sum += (1 + 2*(i%2)) * int(body[i]-'0')
	}
	return byte('0' + (10-sum%10)%10)
}

func epubPackage(archive *zip.Reader) (map[string]*zip.File, string, packageXML, error) {
	var opf packageXML
	files := make(map[string]*zip.File)
	for _, file := range archive.File {
		if _, exists := files[file.Name]; exists {
			return nil, "", opf, fmt.Errorf("entrada EPUB duplicada: %s", file.Name)
		}
		files[file.Name] = file
	}

	var container struct {
		Rootfiles []struct {
			FullPath string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := readXML(files["META-INF/container.xml"], &container); err != nil {
		return nil, "", opf, fmt.Errorf("contêiner EPUB: %w", err)
	}
	if len(container.Rootfiles) == 0 {
		return nil, "", opf, fmt.Errorf("EPUB sem pacote")
	}
	packagePath := container.Rootfiles[0].FullPath
	if err := readXML(files[packagePath], &opf); err != nil {
		return nil, "", opf, fmt.Errorf("pacote EPUB: %w", err)
	}

	return files, packagePath, opf, nil
}

func readEntry(file *zip.File) ([]byte, error) {
	const limit = 4 << 20
	if file == nil {
		return nil, fmt.Errorf("arquivo ausente")
	}
	if file.UncompressedSize64 > limit {
		return nil, fmt.Errorf("arquivo excede %d bytes", limit)
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if len(data) > limit {
		return nil, fmt.Errorf("arquivo excede %d bytes", limit)
	}
	return data, err
}

func readXML(file *zip.File, target any) error {
	data, err := readEntry(file)
	if err != nil {
		return err
	}
	return xml.Unmarshal(data, target)
}

func readChapter(href string, data []byte, divText, htmlTolerante bool) (chapter, error) {
	result := chapter{href: href}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Entity = xml.HTMLEntity
	if htmlTolerante {
		decoder.Strict = false
		decoder.AutoClose = xml.HTMLAutoClose
	}
	depth, body, block := 0, 0, 0
	var heading bool
	var text strings.Builder
	var explicit, looseExplicit []int
	var divs []int
	var loose strings.Builder
	var styles, looseStyles []emphasisSpan
	var currentStyle emphasis
	var active []struct {
		depth    int
		previous emphasis
	}
	flushLooseText := func() {
		result.appendParagraph(loose.String(), looseExplicit, looseStyles)
		looseStyles = looseStyles[:0]
		loose.Reset()
		looseExplicit = looseExplicit[:0]
	}
	ignored := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return result, err
		}
		switch token := token.(type) {
		case xml.StartElement:
			depth++
			if style := elementEmphasis(token); style != 0 && body > 0 && ignored == 0 {
				active = append(active, struct {
					depth    int
					previous emphasis
				}{depth, currentStyle})
				currentStyle |= style
			}
			if token.Name.Local == "html" || token.Name.Local == "body" {
				for _, attribute := range token.Attr {
					if attribute.Name.Local == "lang" && attribute.Value != "" {
						result.language = attribute.Value
					}
				}
			}
			switch {
			case ignored > 0:
			case divText && (token.Name.Local == "script" || token.Name.Local == "style"):
				ignored = depth
			case token.Name.Local == "body":
				body = depth
			case body > 0 && block == 0 && divText && token.Name.Local == "div":
				flushLooseText()
				divs = append(divs, depth)
			case body > 0 && block == 0:
				switch token.Name.Local {
				case "h1", "h2", "h3", "p", "li", "blockquote":
					flushLooseText()
					block = depth
					heading = strings.HasPrefix(token.Name.Local, "h")
				case "br":
					if len(divs) != 0 {
						looseExplicit = append(looseExplicit, loose.Len())
						loose.WriteByte(' ')
					}
				}
			case block > 0 && token.Name.Local == "br":
				explicit = append(explicit, text.Len())
				text.WriteByte(' ')
			case block > 0 && token.Name.Local == "p":
				text.WriteByte(' ')
			}
		case xml.CharData:
			if ignored > 0 {
				continue
			}
			if block > 0 {
				start := text.Len()
				text.Write(token)
				styles = addEmphasis(styles, start, text.Len(), currentStyle)
			} else if len(divs) != 0 {
				start := loose.Len()
				loose.Write(token)
				looseStyles = addEmphasis(looseStyles, start, loose.Len(), currentStyle)
			}
		case xml.EndElement:
			if i := len(active) - 1; i >= 0 && active[i].depth == depth {
				currentStyle = active[i].previous
				active = active[:i]
			}
			if depth == ignored {
				ignored = 0
			}
			if depth == block {
				if heading && result.title == "" && len(result.paragraphs) == 0 {
					result.title = strings.Join(strings.Fields(text.String()), " ")
				} else {
					result.appendParagraph(text.String(), explicit, styles)
				}
				block = 0
				text.Reset()
				explicit = explicit[:0]
				styles = styles[:0]
			}
			if n := len(divs); n != 0 && depth == divs[n-1] {
				flushLooseText()
				divs = divs[:n-1]
			}
			if depth == body {
				body = 0
			}
			depth--
		}
	}
	if len(result.paragraphs) == 0 {
		return result, errEmptyChapter
	}
	return result, nil
}
