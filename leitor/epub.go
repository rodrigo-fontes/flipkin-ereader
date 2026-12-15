package main

import (
	"archive/zip"
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"
	"unicode"
)

var errEmptyChapter = errors.New("capítulo sem texto legível")

// partialFingerprint calcula a impressão parcial do KOReader: MD5 de até
// 1 KiB lidos em offsets fixos, em hexadecimal minúsculo, sem prefixo.
func partialFingerprint(file io.ReaderAt, size int64) (string, error) {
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
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// bookKey calcula a chave_livro do contrato (api_aparelho.md 1.1): "k1:" e os
// 32 primeiros dígitos hexadecimais do HMAC-SHA256 da impressão parcial (texto
// hexadecimal), com o segredo_chave da conta (64 dígitos hexadecimais).
func bookKey(fingerprint, secretHex string) (string, error) {
	secret, err := hex.DecodeString(secretHex)
	if err != nil || len(secret) != 32 {
		return "", errors.New("o segredo_chave deve ter 64 dígitos hexadecimais")
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(fingerprint))
	return "k1:" + hex.EncodeToString(mac.Sum(nil))[:32], nil
}

type book struct {
	title, author, isbn, key string
	chapters                 []chapter
	length                   int
}

type chapter struct {
	href, title string
	paragraphs  []string
	offset      int
}

type packageXML struct {
	UniqueIdentifier string   `xml:"unique-identifier,attr"`
	Title            string   `xml:"metadata>title"`
	Creators         []string `xml:"metadata>creator"`
	Identifiers      []struct {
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
	Spine []struct {
		ID     string `xml:"idref,attr"`
		Linear string `xml:"linear,attr"`
	} `xml:"spine>itemref"`
}

func openBook(filename string) (*book, error) {
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return nil, err
	}
	defer archive.Close()

	return readBook(&archive.Reader)
}

func readBook(archive *zip.Reader) (*book, error) {
	files, packagePath, opf, err := epubPackage(archive)
	if err != nil {
		return nil, err
	}
	title := epubTitle(opf)
	if title == "" {
		return nil, fmt.Errorf("EPUB sem título")
	}

	manifest := make(map[string]string)
	for _, ref := range opf.Manifest {
		if ref.Type == "application/xhtml+xml" {
			manifest[ref.ID] = ref.Href
		}
	}

	result := &book{title: title, author: epubAuthor(opf), isbn: epubISBN(opf)}
	digest := sha256.New()
	fmt.Fprintf(digest, "%q\n", result.title)
	for _, entry := range opf.Spine {
		if entry.Linear == "no" {
			continue
		}
		ref, err := url.Parse(manifest[entry.ID])
		if err != nil || ref.Path == "" || ref.Host != "" || ref.Scheme != "" || path.IsAbs(ref.Path) {
			return nil, fmt.Errorf("entrada XHTML inválida: %s", entry.ID)
		}
		href := path.Join(path.Dir(packagePath), ref.Path)
		if href == ".." || strings.HasPrefix(href, "../") {
			return nil, fmt.Errorf("caminho EPUB inválido: %s", href)
		}
		data, err := readEntry(files[href])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", href, err)
		}
		section, err := readChapter(href, data)
		if errors.Is(err, errEmptyChapter) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", href, err)
		}
		section.offset = result.length
		for _, paragraph := range section.paragraphs {
			result.length += len(paragraph) + 1
		}
		fmt.Fprintf(digest, "%q\n%x\n", href, sha256.Sum256(data))
		result.chapters = append(result.chapters, section)
	}
	if len(result.chapters) == 0 {
		return nil, fmt.Errorf("EPUB sem capítulos legíveis")
	}
	result.key = hex.EncodeToString(digest.Sum(nil))
	return result, nil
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

func readChapter(href string, data []byte) (chapter, error) {
	result := chapter{href: href}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	depth, body, block := 0, 0, 0
	var heading bool
	var text strings.Builder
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
			switch {
			case token.Name.Local == "body":
				body = depth
			case body > 0 && block == 0:
				switch token.Name.Local {
				case "h1", "h2", "h3", "p", "li", "blockquote":
					block = depth
					heading = strings.HasPrefix(token.Name.Local, "h")
				}
			case block > 0 && token.Name.Local == "br":
				text.WriteByte(' ')
			case block > 0 && token.Name.Local == "p":
				text.WriteByte(' ')
			}
		case xml.CharData:
			if block > 0 {
				text.Write(token)
			}
		case xml.EndElement:
			if depth == block {
				line := strings.Join(strings.Fields(text.String()), " ")
				if line != "" {
					if heading && result.title == "" && len(result.paragraphs) == 0 {
						result.title = line
					} else {
						result.paragraphs = append(result.paragraphs, line)
					}
				}
				block = 0
				text.Reset()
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
