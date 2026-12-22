package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"net/url"
	"path"
	"slices"
	"strings"
)

type epubPaginationEvidence struct {
	Publisher       string `json:"editora,omitempty"`
	PublicationDate string `json:"data_publicacao,omitempty"`
	SourceISBN      string `json:"isbn_fonte_paginacao,omitempty"`
	PageMarkers     int    `json:"marcacoes_editoriais,omitempty"`
	Estimate        int    `json:"total_paginas_estimado"`
}

// Page markers and package metadata are evidence supplied by the EPUB itself.
// They never certify an edition or its official page count.
func readEPUBPaginationEvidence(archive *zip.Reader, volume *book) (epubPaginationEvidence, error) {
	files, packagePath, opf, err := epubPackage(archive)
	if err != nil {
		return epubPaginationEvidence{}, err
	}
	evidence := epubPaginationEvidence{
		Publisher:       strings.Join(strings.Fields(opf.Publisher), " "),
		PublicationDate: strings.TrimSpace(opf.PublicationDate),
		SourceISBN:      paginationSourceISBN(opf),
		Estimate:        estimatedEPUBPages(volume),
	}
	var nav, ncx string
	for _, item := range opf.Manifest {
		if item.Type == "application/xhtml+xml" && slices.Contains(strings.Fields(item.Properties), "nav") {
			nav, _ = epubNavigationTarget(packagePath, item.Href)
		}
		if item.Type == "application/x-dtbncx+xml" && item.ID != "" && item.ID == opf.Spine.TOC {
			ncx, _ = epubNavigationTarget(packagePath, item.Href)
		}
	}
	evidence.PageMarkers = countEPUBPageMarkers(files, nav, false)
	if evidence.PageMarkers == 0 {
		evidence.PageMarkers = countEPUBPageMarkers(files, ncx, true)
	}
	return evidence, nil
}

func paginationSourceISBN(opf packageXML) string {
	var candidate string
	modern := false
	for _, meta := range opf.Metadata {
		switch {
		case meta.Property == "pageBreakSource":
			candidate, modern = strings.TrimSpace(meta.Value), true
		case meta.Name == "pageBreakSource":
			candidate, modern = strings.TrimSpace(meta.Content), true
		default:
			continue
		}
		break
	}
	if !modern {
		for _, meta := range opf.Metadata {
			if meta.Property != "source-of" || strings.TrimSpace(meta.Value) != "pagination" {
				continue
			}
			id, ok := strings.CutPrefix(meta.Refines, "#")
			if !ok || id == "" {
				continue
			}
			for _, source := range opf.Sources {
				if source.ID == id {
					candidate = strings.TrimSpace(source.Value)
					break
				}
			}
			if candidate != "" {
				break
			}
		}
	}
	const prefix = "urn:isbn:"
	if strings.HasPrefix(strings.ToLower(candidate), prefix) {
		candidate = candidate[len(prefix):]
	}
	return normalizeISBN(candidate)
}

func epubNavigationTarget(base, link string) (filename, fragment string) {
	uri, err := url.Parse(strings.TrimSpace(link))
	if err != nil || uri.IsAbs() || uri.Host != "" || uri.RawQuery != "" || path.IsAbs(uri.Path) {
		return "", ""
	}
	if uri.Path == "" {
		return base, uri.Fragment
	}
	filename = path.Join(path.Dir(base), uri.Path)
	if filename == ".." || strings.HasPrefix(filename, "../") {
		return "", ""
	}
	return filename, uri.Fragment
}

func countEPUBPageMarkers(files map[string]*zip.File, navigation string, ncx bool) int {
	data, err := readEntry(files[navigation])
	if err != nil {
		return 0
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Entity = xml.HTMLEntity
	type marker struct{ file, fragment string }
	markers := make(map[marker]struct{})
	depth, listDepth, targetDepth := 0, 0, 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return len(markers)
		}
		if err != nil {
			return 0
		}
		switch token := token.(type) {
		case xml.StartElement:
			depth++
			if listDepth == 0 {
				if ncx && token.Name.Local == "pageList" {
					listDepth = depth
				} else if !ncx && token.Name.Local == "nav" {
					for _, attr := range token.Attr {
						if attr.Name.Local == "type" && attr.Name.Space == "http://www.idpf.org/2007/ops" &&
							slices.Contains(strings.Fields(attr.Value), "page-list") {
							listDepth = depth
						}
					}
				}
				continue
			}
			if ncx && token.Name.Local == "pageTarget" {
				targetDepth = depth
			}
			for _, attr := range token.Attr {
				if attr.Name.Space != "" || !(ncx && targetDepth != 0 && token.Name.Local == "content" && attr.Name.Local == "src" ||
					!ncx && token.Name.Local == "a" && attr.Name.Local == "href") {
					continue
				}
				file, fragment := epubNavigationTarget(navigation, attr.Value)
				if strings.TrimSpace(attr.Value) != "" && files[file] != nil {
					markers[marker{file, fragment}] = struct{}{}
				}
			}
		case xml.EndElement:
			if depth == listDepth {
				listDepth = 0
			}
			if depth == targetDepth {
				targetDepth = 0
			}
			depth--
		}
	}
}
