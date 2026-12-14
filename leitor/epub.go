package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"
)

var errEmptyChapter = errors.New("capítulo sem texto legível")

type book struct {
	title, key string
	chapters   []chapter
	length     int
}

type chapter struct {
	href, title string
	paragraphs  []string
	offset      int
}

type packageXML struct {
	Title    string   `xml:"metadata>title"`
	Creators []string `xml:"metadata>creator"`
	Metadata []struct {
		Name    string `xml:"name,attr"`
		Content string `xml:"content,attr"`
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

	files, packagePath, opf, err := epubPackage(&archive.Reader)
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

	result := &book{title: title}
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
