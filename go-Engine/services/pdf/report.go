// Package pdf builds small, dependency-free PDF reports.
//
// The Laravel app rendered career-survey results through dompdf. The Go engine
// has no PDF library in its module graph, so this writes a minimal PDF 1.4
// document directly: A4 pages, Helvetica text, automatic pagination.
package pdf

import (
	"bytes"
	"fmt"
	"strings"
)

const (
	pageWidth    = 595
	pageHeight   = 842
	margin       = 50
	lineHeight   = 16
	linesPerPage = (pageHeight - 2*margin) / lineHeight
)

// Section is a heading followed by body lines.
type Section struct {
	Heading string
	Lines   []string
}

// BuildReport renders a title plus sections into a PDF byte slice.
func BuildReport(title string, sections []Section) []byte {
	lines := wrapAll(title, 70)
	pages := make([][]string, 0, 1)
	current := make([]string, 0, linesPerPage)

	flush := func() {
		pages = append(pages, current)
		current = make([]string, 0, linesPerPage)
	}

	for _, l := range lines {
		current = append(current, "B"+l) // prefix marks bold
	}
	current = append(current, "")
	for _, s := range sections {
		for _, l := range wrapAll(s.Heading, 74) {
			if len(current) >= linesPerPage {
				flush()
			}
			current = append(current, "B"+l)
		}
		if len(s.Lines) == 0 {
			if len(current) >= linesPerPage {
				flush()
			}
			current = append(current, "  (no data)")
		}
		for _, l := range s.Lines {
			for _, w := range wrapAll(l, 88) {
				if len(current) >= linesPerPage {
					flush()
				}
				current = append(current, w)
			}
		}
		current = append(current, "")
	}
	if len(current) > 0 {
		flush()
	}
	if len(pages) == 0 {
		pages = append(pages, []string{"(empty)"})
	}

	// Object ids: 1 catalog, 2 pages, 3 Helvetica, 4 Helvetica-Bold,
	// then two objects per page (page + contents).
	pageObj := func(i int) int { return 5 + i*2 }
	contentObj := func(i int) int { return 6 + i*2 }

	var objects []string
	objects = append(objects, "") // index 0 unused

	objects = append(objects, "<< /Type /Catalog /Pages 2 0 R >>")
	kids := make([]string, 0, len(pages))
	for i := range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", pageObj(i)))
	}
	objects = append(objects, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>",
		strings.Join(kids, " "), len(pages)))
	objects = append(objects, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	objects = append(objects, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")

	for i, page := range pages {
		objects = append(objects, fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>",
			pageWidth, pageHeight, contentObj(i)))

		var stream bytes.Buffer
		stream.WriteString("BT\n")
		y := pageHeight - margin
		for _, line := range page {
			bold := strings.HasPrefix(line, "B")
			text := strings.TrimPrefix(line, "B")
			font := "/F1"
			if bold {
				font = "/F2"
			}
			stream.WriteString(fmt.Sprintf("%s 11 Tf\n1 0 0 1 %d %d Tm\n(%s) Tj\n",
				font, margin, y, escape(text)))
			y -= lineHeight
		}
		stream.WriteString("ET\n")
		content := stream.String()
		objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
	}

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")

	offsets := make([]int, len(objects))
	for i := 1; i < len(objects); i++ {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i, objects[i])
	}

	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(objects))
	out.WriteString("0000000000 65535 f \n")
	for i := 1; i < len(objects); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects), xref)

	return out.Bytes()
}

// escape protects the characters that terminate a PDF literal string.
func escape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "(", `\(`)
	s = strings.ReplaceAll(s, ")", `\)`)
	// Keep output within WinAnsi: replace common typographic characters.
	s = strings.ReplaceAll(s, "\u2019", "'")
	s = strings.ReplaceAll(s, "\u2018", "'")
	s = strings.ReplaceAll(s, "\u201c", `"`)
	s = strings.ReplaceAll(s, "\u201d", `"`)
	s = strings.ReplaceAll(s, "\u2013", "-")
	s = strings.ReplaceAll(s, "\u2014", "-")
	return toLatin1(s)
}

// toLatin1 drops runes that WinAnsi cannot represent so the text stream stays
// valid UTF-8-free byte content.
func toLatin1(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteRune(' ')
		case r >= 32 && r <= 255:
			b.WriteRune(r)
		case r == '\u20b9':
			b.WriteString("Rs.")
		default:
			b.WriteRune('?')
		}
	}
	return b.String()
}

// wrapAll breaks a string into lines of at most width characters.
func wrapAll(s string, width int) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	words := strings.Fields(s)
	lines := make([]string, 0, 2)
	var line string
	for _, w := range words {
		if line == "" {
			line = w
			continue
		}
		if len(line)+1+len(w) <= width {
			line += " " + w
			continue
		}
		lines = append(lines, line)
		line = w
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
