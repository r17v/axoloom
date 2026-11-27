package pdfextract

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

var (
	rePageObj   = regexp.MustCompile(`/Type\s*/Page\b`)
	rePagesObj  = regexp.MustCompile(`/Type\s*/Pages\b`)
	reTitleInfo = regexp.MustCompile(`/Title\s*\(([^)]{1,200})\)`)
	reBTET      = regexp.MustCompile(`(?s)\bBT\b(.*?)\bET\b`)
	reTjSingle  = regexp.MustCompile(`\((?:\\.|[^\\)])*\)\s*(?:Tj|'|")`)
	reTJArray   = regexp.MustCompile(`(?s)\[(.*?)\]\s*TJ`)
	reParenStr  = regexp.MustCompile(`\((?:\\.|[^\\)])*\)`)
	reHexStr    = regexp.MustCompile(`<([0-9A-Fa-f\s]{2,})>`)
	reLineMove  = regexp.MustCompile(`(?m)(?:T\*|\bTd\b|\bTD\b)`)
	reSpaces    = regexp.MustCompile(`[ \t]{2,}`)
)

// ExtractText extracts plain readable text, optional metadata title, and page count
// from a PDF document using 100% pure Go stdlib (bounded zlib decompression, zero CGo).
func ExtractText(raw []byte) (title string, pages int, text string, err error) {
	if len(raw) < 8 || !bytes.HasPrefix(raw, []byte("%PDF-")) {
		return "", 0, "", fmt.Errorf("not a valid PDF document")
	}

	allPages := len(rePageObj.FindAllIndex(raw, -1))
	pageTrees := len(rePagesObj.FindAllIndex(raw, -1))
	if allPages > pageTrees {
		pages = allPages - pageTrees
	}
	if pages <= 0 {
		pages = 1
	}

	if tm := reTitleInfo.FindSubmatch(raw); len(tm) > 1 {
		t := strings.TrimSpace(decodePDFString(tm[1]))
		if isReadableASCIIOrUTF8(t) {
			title = t
		}
	}

	var chunks []string
	searchIdx := 0
	maxStreams := 400
	streamCount := 0

	for streamCount < maxStreams {
		relPos := bytes.Index(raw[searchIdx:], []byte("stream"))
		if relPos < 0 {
			break
		}
		streamPos := searchIdx + relPos
		// Look back up to 320 bytes for stream dictionary
		dictStart := streamPos - 320
		if dictStart < 0 {
			dictStart = 0
		}
		dictBytes := raw[dictStart:streamPos]

		dataStart := streamPos + len("stream")
		if dataStart < len(raw) && raw[dataStart] == '\r' {
			dataStart++
		}
		if dataStart < len(raw) && raw[dataStart] == '\n' {
			dataStart++
		} else {
			// Not a real stream keyword boundary
			searchIdx = streamPos + 6
			continue
		}

		endRel := bytes.Index(raw[dataStart:], []byte("endstream"))
		if endRel < 0 {
			break
		}
		streamData := bytes.TrimRight(raw[dataStart:dataStart+endRel], "\r\n ")
		searchIdx = dataStart + endRel + len("endstream")
		streamCount++

		// Skip obvious binary image streams
		if bytes.Contains(dictBytes, []byte("/Subtype /Image")) || bytes.Contains(dictBytes, []byte("/Subtype/Image")) {
			continue
		}

		var content []byte
		if bytes.Contains(dictBytes, []byte("/FlateDecode")) {
			zr, zerr := zlib.NewReader(bytes.NewReader(streamData))
			if zerr == nil {
				content, _ = io.ReadAll(io.LimitReader(zr, 4*1024*1024))
				_ = zr.Close()
			}
		} else if bytes.Contains(streamData, []byte("BT")) {
			content = streamData
		}

		if len(content) == 0 || !bytes.Contains(content, []byte("BT")) {
			continue
		}

		if extracted := parseContentStreamText(content); extracted != "" {
			chunks = append(chunks, extracted)
		}
	}

	joined := strings.TrimSpace(strings.Join(chunks, "\n\n"))
	return title, pages, joined, nil
}

// ExtractMarkdown converts raw PDF bytes into clean structured Markdown for Reader & Clipper.
func ExtractMarkdown(raw []byte, fallbackTitle string) string {
	title, pages, text, err := ExtractText(raw)
	if title == "" {
		title = strings.TrimSuffix(fallbackTitle, ".pdf")
		title = strings.TrimSuffix(title, ".PDF")
	}
	if title == "" {
		title = "PDF Document"
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# %s\n\n", title))
	b.WriteString(fmt.Sprintf("Extracted locally via Axoloom Pure-Go PDF Engine (%d page(s), 0 API tokens).\n\n---\n\n", pages))
	if err != nil || strings.TrimSpace(text) == "" {
		b.WriteString("(No selectable text layer found in this PDF; file may contain scanned raster images only.)\n")
		return b.String()
	}
	b.WriteString(text)
	b.WriteString("\n")
	return b.String()
}

func parseContentStreamText(content []byte) string {
	blocks := reBTET.FindAllSubmatch(content, -1)
	if len(blocks) == 0 {
		return ""
	}
	var paraLines []string
	for _, blk := range blocks {
		body := blk[1]
		segments := reLineMove.Split(string(body), -1)
		for _, seg := range segments {
			var lineBuf strings.Builder

			for _, arrMatch := range reTJArray.FindAllStringSubmatch(seg, -1) {
				inner := arrMatch[1]
				for _, pm := range reParenStr.FindAllString(inner, -1) {
					if len(pm) >= 2 {
						lineBuf.WriteString(decodePDFString([]byte(pm[1 : len(pm)-1])))
					}
				}
				for _, hm := range reHexStr.FindAllStringSubmatch(inner, -1) {
					lineBuf.WriteString(decodePDFHexString(hm[1]))
				}
				lineBuf.WriteByte(' ')
			}

			stripped := reTJArray.ReplaceAllString(seg, " ")
			for _, sm := range reTjSingle.FindAllString(stripped, -1) {
				pStart := strings.IndexByte(sm, '(')
				pEnd := strings.LastIndexByte(sm, ')')
				if pStart >= 0 && pEnd > pStart {
					lineBuf.WriteString(decodePDFString([]byte(sm[pStart+1 : pEnd])))
					lineBuf.WriteByte(' ')
				}
			}

			cleaned := strings.TrimSpace(reSpaces.ReplaceAllString(lineBuf.String(), " "))
			if cleaned != "" && isReadableASCIIOrUTF8(cleaned) {
				paraLines = append(paraLines, cleaned)
			}
		}
	}
	return strings.Join(paraLines, "\n")
}

func decodePDFString(raw []byte) string {
	var out []byte
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '\\' {
			out = append(out, c)
			continue
		}
		if i+1 >= len(raw) {
			break
		}
		i++
		next := raw[i]
		switch next {
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'b', 'f':
		case '(', ')', '\\':
			out = append(out, next)
		case '\r':
			if i+1 < len(raw) && raw[i+1] == '\n' {
				i++
			}
		case '\n':
		default:
			if next >= '0' && next <= '7' {
				oct := string(next)
				for k := 0; k < 2 && i+1 < len(raw) && raw[i+1] >= '0' && raw[i+1] <= '7'; k++ {
					i++
					oct += string(raw[i])
				}
				if val, err := strconv.ParseUint(oct, 8, 8); err == nil {
					out = append(out, byte(val))
				}
			} else {
				out = append(out, next)
			}
		}
	}

	if len(out) >= 2 && out[0] == 0xFE && out[1] == 0xFF {
		var u16 []uint16
		for j := 2; j+1 < len(out); j += 2 {
			u16 = append(u16, uint16(out[j])<<8|uint16(out[j+1]))
		}
		return string(utf16.Decode(u16))
	}
	return string(out)
}

func decodePDFHexString(hexRaw string) string {
	clean := strings.Map(func(r rune) rune {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			return r
		}
		return -1
	}, hexRaw)
	if len(clean)%2 == 1 {
		clean += "0"
	}
	var out []byte
	for i := 0; i+1 < len(clean); i += 2 {
		if v, err := strconv.ParseUint(clean[i:i+2], 16, 8); err == nil && v >= 32 {
			out = append(out, byte(v))
		}
	}
	return string(out)
}

func isReadableASCIIOrUTF8(s string) bool {
	printable := 0
	total := 0
	for _, r := range s {
		total++
		if (r >= 32 && r <= 126) || r == '\n' || r == '\t' || (r >= 0xA0 && r <= 0xFFFD) {
			printable++
		}
	}
	return total > 0 && printable*10 >= total*7
}
