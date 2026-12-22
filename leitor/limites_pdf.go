package main

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strconv"
)

const maxPDFScanPixels = 12_000_000

var (
	errPDFTooLarge = errors.New("PDF acima do limite local")
	pdfImageType   = regexp.MustCompile(`/Subtype\s*/Image\b`)
	pdfWidth       = regexp.MustCompile(`/Width\s+([0-9]+)\b`)
	pdfHeight      = regexp.MustCompile(`/Height\s+([0-9]+)\b`)
)

// The renderer decodes source images at their original resolution, even when
// the final frame is small. Catch common scans with direct image dictionaries
// before decoding. This is not a memory bound for arbitrary PDF streams.
func checkPDFImages(ctx context.Context, data []byte) error {
	const window = 4096
	for len(data) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		at := bytes.Index(data, []byte("/Subtype"))
		if at < 0 {
			return nil
		}
		if pdfImageType.Match(data[at:min(len(data), at+32)]) {
			left := data[max(0, at-window):at]
			right := data[at:min(len(data), at+window)]
			start, end := bytes.LastIndex(left, []byte("<<")), bytes.Index(right, []byte(">>"))
			if start >= 0 && end >= 0 {
				dict := data[at-len(left)+start : at+end]
				if !bytes.Contains(dict, []byte(">>")) && !bytes.Contains(dict, []byte("stream")) {
					width, height := pdfImageDimension(pdfWidth, dict), pdfImageDimension(pdfHeight, dict)
					if width > 0 && height > maxPDFScanPixels/width {
						return errPDFTooLarge
					}
				}
			}
		}
		data = data[at+len("/Subtype"):]
	}
	return ctx.Err()
}

func pdfImageDimension(field *regexp.Regexp, dict []byte) int {
	match := field.FindSubmatchIndex(dict)
	if match == nil {
		return 0
	}
	// An indirect reference (e.g. /Width 14 0 R) is not a pixel count.
	rest := bytes.TrimSpace(dict[match[3]:])
	if len(rest) > 0 && rest[0] >= '0' && rest[0] <= '9' {
		return 0
	}
	value, err := strconv.Atoi(string(dict[match[2]:match[3]]))
	if err != nil {
		return 0
	}
	return value
}
