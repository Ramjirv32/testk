package certificate

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"gobackend/models"
	"gobackend/services/pdfassets"
	"gobackend/utils"

	"github.com/go-pdf/fpdf"
)

const (
	pageW   = 841.89
	pageH   = 595.28
	marginX = 46.0

	// The on-screen certificate is framed by a heavy navy border with a thin
	// magenta inset rule and magenta corner flourishes. These values are the
	// A4-landscape equivalents of that component's pixel geometry.
	frameThick = 15.5
	insetRule  = 16.5
	cornerOff  = 58.0
	cornerLen  = 103.0
	cornerW    = 3.2
)

type rgb struct{ r, g, b int }

var (
	ink     = rgb{7, 6, 66}      // #070642
	magenta = rgb{154, 49, 151}  // #9a3197
	muted   = rgb{107, 114, 128} // #6b7280
	line    = rgb{226, 232, 240} // #e2e8f0
)

func newCertDoc(title string) *fpdf.Fpdf {
	pdf := fpdf.New("L", "pt", "A4", "")
	pdf.SetMargins(marginX, marginX, marginX)
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetTitle(title, true)
	pdf.SetAuthor("TRU", true)
	pdf.SetCreator("TRU Certificates", true)
	// Georgia mirrors the serif typography of the certificate shown in-app;
	// DejaVu stays available for names outside Georgia's Latin coverage.
	pdf.AddUTF8FontFromBytes("Georgia", "", pdfassets.Georgia)
	pdf.AddUTF8FontFromBytes("Georgia", "B", pdfassets.GeorgiaBold)
	pdf.AddUTF8FontFromBytes("DejaVu", "", pdfassets.Regular)
	pdf.AddUTF8FontFromBytes("DejaVu", "B", pdfassets.Bold)
	pdf.SetFont("Georgia", "", 11)
	pdf.AddPage()
	return pdf
}

func color(pdf *fpdf.Fpdf, c rgb) { pdf.SetTextColor(c.r, c.g, c.b) }
func draw(pdf *fpdf.Fpdf, c rgb)  { pdf.SetDrawColor(c.r, c.g, c.b) }
func fill(pdf *fpdf.Fpdf, c rgb)  { pdf.SetFillColor(c.r, c.g, c.b) }

// fontFor keeps non-Latin names readable: Georgia is a Latin-only face, while
// DejaVu covers the wider Unicode range used by student names and the rupee.
func fontFor(s string) string {
	for _, r := range s {
		if r > 0x024F {
			return "DejaVu"
		}
	}
	return "Georgia"
}

func setFont(pdf *fpdf.Fpdf, size float64, bold bool, s string) {
	style := ""
	if bold {
		style = "B"
	}
	pdf.SetFont(fontFor(s), style, size)
}

// spaced mimics CSS letter-spacing (fpdf has no character-spacing setter).
func spaced(s string, spaces int) string {
	if spaces <= 0 {
		return s
	}
	pad := strings.Repeat(" ", spaces)
	var b strings.Builder
	for i, r := range s {
		if i > 0 {
			b.WriteString(pad)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func setXYCenter(pdf *fpdf.Fpdf, y, size float64, bold bool, c rgb, s string, letterSpacing int) float64 {
	text := spaced(s, letterSpacing)
	setFont(pdf, size, bold, text)
	color(pdf, c)
	w := pdf.GetStringWidth(text)
	pdf.SetXY((pageW-w)/2, y)
	pdf.CellFormat(w, size*1.3, text, "", 0, "C", false, 0, "")
	return w
}

func center(pdf *fpdf.Fpdf, y, size float64, bold bool, c rgb, s string) {
	setXYCenter(pdf, y, size, bold, c, s, 0)
}

func right(pdf *fpdf.Fpdf, xEnd, y, size float64, bold bool, c rgb, s string) {
	setFont(pdf, size, bold, s)
	color(pdf, c)
	w := pdf.GetStringWidth(s) + 2
	pdf.SetXY(xEnd-w, y)
	pdf.CellFormat(w, size*1.3, s, "", 0, "R", false, 0, "")
}

func fitCenter(pdf *fpdf.Fpdf, y, size float64, bold bool, c rgb, s string, maxW float64) float64 {
	for size > 8 {
		setFont(pdf, size, bold, s)
		if pdf.GetStringWidth(s) <= maxW {
			break
		}
		size--
	}
	return setXYCenter(pdf, y, size, bold, c, s, 0)
}

// drawCertLogo centres the embedded wordmark.
func drawCertLogo(pdf *fpdf.Fpdf, y, height float64) {
	info := pdf.RegisterImageOptionsReader("tru-logo",
		fpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}, bytes.NewReader(pdfassets.Logo))
	if info == nil || info.Height() == 0 {
		return
	}
	width := height * info.Width() / info.Height()
	pdf.ImageOptions("tru-logo", (pageW-width)/2, y, width, height, false,
		fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
}

// drawFrame reproduces the certificate's navy frame, magenta inset rule and
// the two magenta corner brackets at the top of the design.
func drawFrame(pdf *fpdf.Fpdf) {
	fill(pdf, ink)
	pdf.Rect(0, 0, pageW, frameThick, "F")
	pdf.Rect(0, pageH-frameThick, pageW, frameThick, "F")
	pdf.Rect(0, 0, frameThick, pageH, "F")
	pdf.Rect(pageW-frameThick, 0, frameThick, pageH, "F")

	draw(pdf, magenta)
	pdf.SetLineWidth(1.6)
	pdf.Rect(insetRule, insetRule, pageW-2*insetRule, pageH-2*insetRule, "D")

	pdf.SetLineWidth(cornerW)
	// top-left bracket
	pdf.Line(cornerOff, cornerOff, cornerOff+cornerLen, cornerOff)
	pdf.Line(cornerOff, cornerOff, cornerOff, cornerOff+cornerLen)
	// top-right bracket
	pdf.Line(pageW-cornerOff-cornerLen, cornerOff, pageW-cornerOff, cornerOff)
	pdf.Line(pageW-cornerOff, cornerOff, pageW-cornerOff, cornerOff+cornerLen)

	// bottom-left bracket (mirrors the top one)
	pdf.Line(cornerOff, pageH-cornerOff, cornerOff+cornerLen, pageH-cornerOff)
	pdf.Line(cornerOff, pageH-cornerOff, cornerOff, pageH-cornerOff-cornerLen)
	// bottom-right bracket
	pdf.Line(pageW-cornerOff-cornerLen, pageH-cornerOff, pageW-cornerOff, pageH-cornerOff)
	pdf.Line(pageW-cornerOff, pageH-cornerOff, pageW-cornerOff, pageH-cornerOff-cornerLen)
}

// drawDivider is the short gradient rule between the heading and the body.
func drawDivider(pdf *fpdf.Fpdf, y float64) {
	const w, h = 150.0, 2.5
	x := (pageW - w) / 2
	pdf.LinearGradient(x, y, w/2, h, 255, 255, 255, magenta.r, magenta.g, magenta.b, 0, 0, 1, 0)
	pdf.LinearGradient(x+w/2, y, w/2, h, magenta.r, magenta.g, magenta.b, 255, 255, 255, 0, 0, 1, 0)
}

// pill draws the outcome inside the soft lilac badge used by the in-app
// certificate for MBTI types and other headline results.
//
// baselineY is the text baseline, not the bounding box: the badge is computed
// from font metrics so it hugs the text symmetrically at every size.
func pill(pdf *fpdf.Fpdf, baselineY, size float64, c rgb, s string, maxW float64) {
	for size > 8 {
		setFont(pdf, size, true, s)
		if pdf.GetStringWidth(s) <= maxW {
			break
		}
		size--
	}
	w := pdf.GetStringWidth(s)

	const padX, padY = 20.0, 6.5
	ascent := size * 0.74
	descent := size * 0.24
	boxY := baselineY - ascent - padY
	boxH := ascent + descent + 2*padY

	fill(pdf, rgb{243, 232, 255})
	pdf.RoundedRect((pageW-w)/2-padX, boxY, w+2*padX, boxH, 5, "1234", "F")

	setFont(pdf, size, true, s)
	color(pdf, c)
	pdf.Text((pageW-w)/2, baselineY, s)
}

// Render draws the landscape certificate in the same visual style as the
// in-app certificate component. Every field comes from the stored certificate
// row, so a re-download always matches what was issued.
func Render(c *models.Certificate) ([]byte, error) {
	pdf := newCertDoc("Certificate " + c.CertNo)
	drawFrame(pdf)

	// Brand: keep your own wordmark and label, styled like the component header.
	drawCertLogo(pdf, 42, 30)
	setXYCenter(pdf, 78, 8.5, false, muted, "TRU ASSESSMENT & GUIDANCE", 1)

	fitCenter(pdf, 104, 26, true, ink, "Certificate of Completion", pageW-240)
	drawDivider(pdf, 142)

	center(pdf, 158, 9.5, false, muted, "This is to certify that")
	name := strings.TrimSpace(c.UserName)
	if name == "" {
		name = "Student"
	}
	nameW := fitCenter(pdf, 176, 28, true, ink, name, pageW-260)
	draw(pdf, magenta)
	pdf.SetLineWidth(1.5)
	pdf.Line((pageW-nameW)/2, 208, (pageW+nameW)/2, 208)

	center(pdf, 224, 9.5, false, muted, "has successfully completed the")
	testNameY := 242.0
	fitCenter(pdf, testNameY, 16, true, magenta, c.TestName, pageW-240)

	hasPill := strings.TrimSpace(c.Outcome) != ""
	if hasPill {
		pill(pdf, 284, 11.5, ink, c.Outcome, pageW-300)
	}

	// Detail strip: the per-test facts (sections, scores, duration). This is
	// what keeps the page from looking empty and makes the certificate useful
	// on its own — the same values the app shows on the result screen.
	// Tests without a headline result (psychometric, behavioral) get the strip
	// lifted so the page does not open with a hole where the badge would be.
	hairlineY := 302.0
	bandTop, bandBottom := 308.0, 422.0
	if !hasPill {
		hairlineY = 272
		bandTop, bandBottom = 278, 410
	}

	detailsBottom := bandTop
	if len(c.Details) > 0 {
		// A hairline above the strip separates it from the headline block.
		draw(pdf, line)
		pdf.SetLineWidth(0.6)
		pdf.Line((pageW-80)/2, hairlineY, (pageW+80)/2, hairlineY)
		const cellW = 158.0
		cols := 4
		if len(c.Details) < cols {
			cols = len(c.Details)
		}
		rows := (len(c.Details) + cols - 1) / cols
		// Centre the strip inside the band between the headline and the footer
		// so a short strip reads as balanced white space, not a hole.
		contentH := float64(rows) * 46
		y := bandTop + (bandBottom-bandTop-contentH)/2
		for r := 0; r < rows; r++ {
			start := r * cols
			end := start + cols
			if end > len(c.Details) {
				end = len(c.Details)
			}
			count := end - start
			x0 := (pageW - float64(count)*cellW) / 2
			for i := start; i < end; i++ {
				d := c.Details[i]
				cellX := x0 + float64(i-start)*cellW

				setFont(pdf, 7.5, false, d.Label)
				color(pdf, muted)
				lw := pdf.GetStringWidth(d.Label)
				pdf.SetXY(cellX+(cellW-lw)/2, y)
				pdf.CellFormat(lw, 10, d.Label, "", 0, "C", false, 0, "")

				setFont(pdf, 12, true, d.Value)
				color(pdf, ink)
				vw := pdf.GetStringWidth(d.Value)
				pdf.SetXY(cellX+(cellW-vw)/2, y+12)
				pdf.CellFormat(vw, 14, d.Value, "", 0, "C", false, 0, "")
			}
			y += 46
		}
		detailsBottom = y
	}

	// Issued date (left) and signature (right) share one baseline, which reads
	// as a document footer rather than two floating blocks.
	dateY := detailsBottom + 34
	if dateY < 392 {
		dateY = 392
	}
	if dateY > 452 {
		dateY = 452
	}

	const dateCX, sigX0, sigX1 = 250.0, 508.0, 742.0
	setFont(pdf, 7.5, false, "ISSUED ON")
	color(pdf, muted)
	labelW := pdf.GetStringWidth("ISSUED ON")
	pdf.SetXY(dateCX-labelW/2, dateY)
	pdf.CellFormat(labelW, 10, "ISSUED ON", "", 0, "C", false, 0, "")
	issued := c.IssuedAt.Format("2 January 2006")
	setFont(pdf, 11, true, issued)
	color(pdf, ink)
	iw := pdf.GetStringWidth(issued)
	pdf.SetXY(dateCX-iw/2, dateY+13)
	pdf.CellFormat(iw, 14, issued, "", 0, "C", false, 0, "")

	draw(pdf, ink)
	pdf.SetLineWidth(0.8)
	pdf.Line(sigX0, dateY+18, sigX1, dateY+18)
	setFont(pdf, 8.5, false, "Authorised Signatory · TRU")
	color(pdf, muted)
	sigLabel := "Authorised Signatory · TRU"
	sw := pdf.GetStringWidth(sigLabel)
	pdf.SetXY((sigX0+sigX1)/2-sw/2, dateY+24)
	pdf.CellFormat(sw, 12, sigLabel, "", 0, "C", false, 0, "")

	// Verification footer. The corner brackets now frame the bottom of the
	// page, so a full-width rule here would cut straight through them.
	fitCenter(pdf, 516, 8.5, false, muted,
		fmt.Sprintf("Certificate no. %s  ·  Verify at %s/verify-certificate?no=%s", c.CertNo, utils.PublicBaseURL(), c.CertNo),
		pageW-210)
	right(pdf, pageW-78, 516, 8.5, true, ink, "TRU")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// round1 keeps percentages presentable.
func round1(v float64) float64 { return math.Round(v*10) / 10 }
