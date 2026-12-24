package billing

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"gobackend/models"
	"gobackend/services/pdfassets"

	"github.com/go-pdf/fpdf"
)

const (
	pageW      = 595.28
	pageH      = 841.89
	marginX    = 48.0
	contentW   = pageW - 2*marginX
	rightEdge  = pageW - marginX
	colDescW   = 300.0
	colQtyEnd  = 430.0
	colUnitEnd = 492.0
	colAmtEnd  = rightEdge
)

type rgb struct{ r, g, b int }

var (
	ink      = rgb{17, 24, 39}
	muted    = rgb{107, 114, 128}
	subtle   = rgb{156, 163, 175}
	hairline = rgb{229, 231, 235}
)

func newDoc(title, subject string) *fpdf.Fpdf {
	pdf := fpdf.New("P", "pt", "A4", "")
	pdf.SetMargins(marginX, marginX, marginX)
	pdf.SetAutoPageBreak(true, 70)
	pdf.SetTitle(title, true)
	pdf.SetAuthor("TRU", true)
	pdf.SetCreator("TRU Billing", true)
	pdf.SetSubject(subject, true)
	pdf.AddUTF8FontFromBytes("DejaVu", "", pdfassets.Regular)
	pdf.AddUTF8FontFromBytes("DejaVu", "B", pdfassets.Bold)
	pdf.SetFont("DejaVu", "", 10)
	pdf.AliasNbPages("{nb}")
	// Create the first page explicitly. When fpdf creates it implicitly from the
	// first cell, the page stream is flushed before the %PDF header and the
	// output is not a valid PDF.
	pdf.AddPage()
	return pdf
}

func setText(pdf *fpdf.Fpdf, c rgb) { pdf.SetTextColor(c.r, c.g, c.b) }

func setDraw(pdf *fpdf.Fpdf, c rgb) { pdf.SetDrawColor(c.r, c.g, c.b) }

func setFill(pdf *fpdf.Fpdf, c rgb) { pdf.SetFillColor(c.r, c.g, c.b) }

// text draws a single left-aligned line at (x,y).
func text(pdf *fpdf.Fpdf, x, y float64, size float64, bold bool, c rgb, s string) {
	style := ""
	if bold {
		style = "B"
	}
	pdf.SetFont("DejaVu", style, size)
	setText(pdf, c)
	pdf.SetXY(x, y)
	pdf.CellFormat(0, size*1.25, s, "", 0, "L", false, 0, "")
}

// textRight draws a right-aligned line ending at xEnd.
func textRight(pdf *fpdf.Fpdf, xEnd, y, size float64, bold bool, c rgb, s string) {
	style := ""
	if bold {
		style = "B"
	}
	pdf.SetFont("DejaVu", style, size)
	setText(pdf, c)
	w := pdf.GetStringWidth(s) + 2
	pdf.SetXY(xEnd-w, y)
	pdf.CellFormat(w, size*1.25, s, "", 0, "R", false, 0, "")
}

func rule(pdf *fpdf.Fpdf, x1, y, x2 float64, c rgb) {
	setDraw(pdf, c)
	pdf.SetLineWidth(0.6)
	pdf.Line(x1, y, x2, y)
}

func truncate(pdf *fpdf.Fpdf, s string, maxW float64) string {
	if pdf.GetStringWidth(s) <= maxW {
		return s
	}
	r := []rune(s)
	for len(r) > 1 {
		r = r[:len(r)-1]
		if pdf.GetStringWidth(string(r)+"…") <= maxW {
			break
		}
	}
	return string(r) + "…"
}

func currencySymbol(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "INR", "RS", "₹":
		return "₹"
	case "USD":
		return "$"
	case "EUR":
		return "€"
	case "GBP":
		return "£"
	case "AED":
		return "AED "
	case "SGD":
		return "S$"
	default:
		if code == "" {
			return "₹"
		}
		return strings.ToUpper(code) + " "
	}
}

// groupNumber formats an integer with Indian digit grouping (1,00,000) for INR
// and standard 3-digit grouping for everything else.
func groupNumber(n int64, indian bool) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	if !indian {
		var parts []string
		for len(s) > 3 {
			parts = append([]string{s[len(s)-3:]}, parts...)
			s = s[:len(s)-3]
		}
		return s + "," + strings.Join(parts, ",")
	}
	head := s[:len(s)-3]
	tail := s[len(s)-3:]
	var groups []string
	for len(head) > 2 {
		groups = append([]string{head[len(head)-2:]}, groups...)
		head = head[:len(head)-2]
	}
	if head != "" {
		groups = append([]string{head}, groups...)
	}
	return strings.Join(groups, ",") + "," + tail
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// Money renders an amount with its currency symbol, e.g. "₹1,799.10".
func Money(currency string, amount float64) string {
	neg := amount < 0
	if neg {
		amount = -amount
	}
	amount = round2(amount)
	whole := int64(amount)
	cents := int64(math.Round((amount - float64(whole)) * 100))
	if cents == 100 {
		whole++
		cents = 0
	}
	indian := currencySymbol(currency) == "₹"
	out := currencySymbol(currency) + groupNumber(whole, indian) + "." + fmt.Sprintf("%02d", cents)
	if neg {
		return "-" + out
	}
	return out
}

var onesWords = []string{"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine",
	"Ten", "Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen", "Seventeen", "Eighteen", "Nineteen"}
var tensWords = []string{"", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety"}

func twoWord(n int64) string {
	if n < 20 {
		return onesWords[n]
	}
	if n%10 == 0 {
		return tensWords[n/10]
	}
	return tensWords[n/10] + "-" + onesWords[n%10]
}

func threeWord(n int64) string {
	var parts []string
	if n >= 100 {
		parts = append(parts, onesWords[n/100], "Hundred")
		n %= 100
	}
	if n > 0 {
		parts = append(parts, twoWord(n))
	}
	return strings.Join(parts, " ")
}

func indianWords(n int64) string {
	if n == 0 {
		return "Zero"
	}
	var parts []string
	cr := n / 10000000
	n %= 10000000
	lakh := n / 100000
	n %= 100000
	thousand := n / 1000
	n %= 1000
	if cr > 0 {
		parts = append(parts, indianWords(cr), "Crore")
	}
	if lakh > 0 {
		parts = append(parts, twoWord(lakh), "Lakh")
	}
	if thousand > 0 {
		parts = append(parts, twoWord(thousand), "Thousand")
	}
	if n > 0 {
		parts = append(parts, threeWord(n))
	}
	return strings.Join(parts, " ")
}

// AmountInWords returns the conventional billing phrase, e.g.
// "Rupees One Thousand Seven Hundred Ninety-Nine and Paise Ten Only".
func AmountInWords(currency string, amount float64) string {
	unit := "Rupees"
	switch strings.ToUpper(currency) {
	case "USD":
		unit = "Dollars"
	case "EUR":
		unit = "Euros"
	case "GBP":
		unit = "Pounds"
	}
	amount = round2(math.Abs(amount))
	whole := int64(amount)
	cents := int64(math.Round((amount - float64(whole)) * 100))
	if cents == 100 {
		whole++
		cents = 0
	}
	out := unit + " " + indianWords(whole)
	if cents > 0 {
		subunit := "Paise"
		switch strings.ToUpper(currency) {
		case "USD", "EUR":
			subunit = "Cents"
		case "GBP":
			subunit = "Pence"
		}
		out += " and " + subunit + " " + twoWord(cents)
	}
	return out + " Only"
}

func dateLong(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Format("January 2, 2006")
}

func sellerLines(s models.SellerInfo) []string {
	var out []string
	if s.AddressLine1 != "" {
		out = append(out, s.AddressLine1)
	}
	if s.AddressLine2 != "" {
		out = append(out, s.AddressLine2)
	}
	cityLine := strings.TrimSpace(strings.Join(nonEmpty([]string{s.City, s.State, s.Pincode}), ", "))
	if cityLine != "" {
		out = append(out, cityLine)
	}
	if s.Country != "" {
		out = append(out, s.Country)
	}
	if s.Phone != "" {
		out = append(out, s.Phone)
	}
	if s.Email != "" {
		out = append(out, s.Email)
	}
	if s.GSTIN != "" {
		out = append(out, "GSTIN: "+s.GSTIN)
	}
	if s.PAN != "" {
		out = append(out, "PAN: "+s.PAN)
	}
	if s.CIN != "" {
		out = append(out, "CIN: "+s.CIN)
	}
	if s.Website != "" {
		out = append(out, s.Website)
	}
	return out
}

func nonEmpty(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

// drawLogo places the transparent TRU wordmark with its bottom-left corner at
// (x, y). Returns false when the embedded image cannot be registered so the
// caller can fall back to the old text tile.
func drawLogo(pdf *fpdf.Fpdf, x, y, height float64) bool {
	info := pdf.RegisterImageOptionsReader("tru-logo",
		fpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}, bytes.NewReader(pdfassets.Logo))
	if info == nil || info.Height() == 0 {
		return false
	}
	width := height * info.Width() / info.Height()
	pdf.ImageOptions("tru-logo", x, y, width, height, false,
		fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
	return true
}

func drawHeader(pdf *fpdf.Fpdf, title string) {
	text(pdf, marginX, 52, 30, true, ink, title)
	if drawLogo(pdf, rightEdge-126, 44, 46) {
		return
	}
	// Fallback monogram if the embedded logo is unavailable.
	setFill(pdf, ink)
	pdf.RoundedRect(rightEdge-46, 46, 46, 46, 6, "1234", "F")
	text(pdf, rightEdge-46, 62, 13, true, rgb{255, 255, 255}, "TRU")
}

func drawMeta(pdf *fpdf.Fpdf, rows [][2]string) {
	y := 112.0
	for _, row := range rows {
		text(pdf, marginX, y, 10, true, ink, row[0])
		text(pdf, marginX+118, y, 10, false, ink, row[1])
		y += 18
	}
}

func drawParties(pdf *fpdf.Fpdf, seller models.SellerInfo, buyerTitle string, buyerLines []string) float64 {
	y := 196.0
	text(pdf, marginX, y, 10, true, ink, seller.CompanyName)
	text(pdf, 330, y, 10, true, ink, buyerTitle)

	sellerY := y + 18
	for _, line := range sellerLines(seller) {
		text(pdf, marginX, sellerY, 9.5, false, muted, line)
		sellerY += 15
	}
	buyerY := y + 18
	for _, line := range buyerLines {
		text(pdf, 330, buyerY, 9.5, false, muted, line)
		buyerY += 15
	}
	if sellerY > buyerY {
		return sellerY
	}
	return buyerY
}

func drawBigAmount(pdf *fpdf.Fpdf, y float64, currency string, amount float64, paidAt time.Time, verb string) {
	text(pdf, marginX, y, 17, true, ink,
		fmt.Sprintf("%s %s on %s", Money(currency, amount), verb, dateLong(paidAt)))
}

func drawItemTable(pdf *fpdf.Fpdf, y float64, inv *models.Invoice) float64 {
	text(pdf, marginX, y, 9, false, muted, "Description")
	textRight(pdf, colQtyEnd, y, 9, false, muted, "Qty")
	textRight(pdf, colUnitEnd, y, 9, false, muted, "Unit price")
	textRight(pdf, colAmtEnd, y, 9, false, muted, "Amount")
	y += 12
	rule(pdf, marginX, y, rightEdge, ink)
	y += 12

	for _, line := range inv.Lines {
		desc := truncate(pdf, line.Description, colDescW)
		text(pdf, marginX, y, 10, false, ink, desc)
		textRight(pdf, colQtyEnd, y, 10, false, ink, strconv.Itoa(line.Qty))
		textRight(pdf, colUnitEnd, y, 10, false, ink, Money(inv.Currency, line.UnitPrice))
		textRight(pdf, colAmtEnd, y, 10, false, ink, Money(inv.Currency, line.Amount))
		y += 20
	}
	return y
}

func drawSummary(pdf *fpdf.Fpdf, y float64, inv *models.Invoice) float64 {
	labelX := 300.0
	row := func(label, value string, bold bool, c rgb) {
		text(pdf, labelX, y, 10, bold, c, label)
		textRight(pdf, colAmtEnd, y, 10, bold, c, value)
		y += 18
	}

	rule(pdf, labelX, y-4, rightEdge, hairline)
	subtotalLabel := "Subtotal"
	if inv.GSTPercent > 0 && round2(inv.Subtotal) == round2(inv.Total) {
		// Prices are GST-inclusive: the first line is the gross amount, not a
		// pre-tax subtotal. Label it honestly to avoid a confusing double total.
		subtotalLabel = "Amount (incl. GST)"
	}
	row(subtotalLabel, Money(inv.Currency, inv.Subtotal), false, ink)
	if inv.Discount > 0 {
		row("Discount", "−"+Money(inv.Currency, inv.Discount), false, ink)
	}
	if inv.GSTPercent > 0 {
		row("Taxable amount", Money(inv.Currency, inv.Taxable), false, ink)
		if inv.IGST > 0 {
			row(fmt.Sprintf("IGST (%.2g%%)", inv.GSTPercent), Money(inv.Currency, inv.IGST), false, ink)
		} else {
			half := inv.GSTPercent / 2
			row(fmt.Sprintf("CGST (%.2g%%)", half), Money(inv.Currency, inv.CGST), false, ink)
			row(fmt.Sprintf("SGST (%.2g%%)", half), Money(inv.Currency, inv.SGST), false, ink)
		}
	}
	rule(pdf, labelX, y-4, rightEdge, hairline)
	row("Total", Money(inv.Currency, inv.Total), true, ink)
	row("Amount paid", Money(inv.Currency, inv.AmountPaid), true, ink)

	text(pdf, marginX, y+4, 9, false, muted, "Amount in words: "+AmountInWords(inv.Currency, inv.Total))
	if strings.TrimSpace(inv.TaxNote) != "" {
		text(pdf, marginX, y+18, 8.5, false, muted, inv.TaxNote)
		return y + 40
	}
	return y + 26
}

func drawPaymentHistory(pdf *fpdf.Fpdf, y float64, inv *models.Invoice) {
	text(pdf, marginX, y, 15, true, ink, "Payment history")
	y += 26
	// Column edges are explicit: the receipt number is long, so it gets its
	// own right-aligned column and the amount stops well before it. Drawing
	// the amount at the receipt column's left edge made the two overlap.
	amountRight := 372.0
	text(pdf, marginX, y, 9, false, muted, "Payment method")
	text(pdf, 196, y, 9, false, muted, "Date")
	textRight(pdf, amountRight, y, 9, false, muted, "Amount paid")
	textRight(pdf, rightEdge, y, 9, false, muted, "Receipt number")
	y += 12
	rule(pdf, marginX, y, rightEdge, ink)
	y += 12
	method := inv.PaymentMethod
	if method == "" {
		method = "—"
	}
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "mock", "manual", "offline":
		method = "Manual / Offline"
	}
	text(pdf, marginX, y, 10, false, ink, truncate(pdf, method, 150))
	text(pdf, 196, y, 10, false, ink, dateLong(inv.PaidAt))
	textRight(pdf, amountRight, y, 10, false, ink, Money(inv.Currency, inv.AmountPaid))
	textRight(pdf, rightEdge, y, 8.5, false, ink, inv.ReceiptNo)
}

func drawFooter(pdf *fpdf.Fpdf, left, note string) {
	// The footer sits below the auto page-break trigger; disable breaking so it
	// cannot spawn a blank extra page.
	pdf.SetAutoPageBreak(false, 0)
	rule(pdf, marginX, 790, rightEdge, hairline)
	text(pdf, marginX, 800, 9, false, muted, left)
	textRight(pdf, rightEdge, 800, 9, false, muted, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()))
	if strings.TrimSpace(note) != "" {
		text(pdf, marginX, 814, 8, false, subtle, truncate(pdf, note, contentW))
	}
}

// RenderInvoice renders the "invoice" or "receipt" document for a paid order.
func RenderInvoice(inv *models.Invoice, kind string) ([]byte, error) {
	isReceipt := kind == "receipt"
	title := "Invoice"
	if isReceipt {
		title = "Payment Receipt"
	} else if inv.Seller.GSTIN != "" {
		title = "Tax Invoice"
	}

	pdf := newDoc(title+" "+inv.InvoiceNo, "Payment document for order "+inv.OrderID)
	drawHeader(pdf, title)

	if isReceipt {
		drawMeta(pdf, [][2]string{
			{"Invoice number", inv.InvoiceNo},
			{"Receipt number", inv.ReceiptNo},
			{"Date paid", dateLong(inv.PaidAt)},
		})
	} else {
		drawMeta(pdf, [][2]string{
			{"Invoice number", inv.InvoiceNo},
			{"Date of issue", dateLong(inv.IssuedAt)},
			{"Date paid", dateLong(inv.PaidAt)},
			{"Order reference", firstNonEmpty(inv.OrderNo, inv.OrderID)},
		})
	}

	buyerTitle := "Bill to"
	if inv.CompanyName != "" {
		buyerTitle = "Bill to"
	}
	buyer := append([]string{}, inv.BillToLines...)
	partiesBottom := drawParties(pdf, inv.Seller, buyerTitle, buyer)

	// GST classification must be visible on the document itself, not only in
	// the database. Place of supply and reverse-charge status sit directly
	// below the parties block.
	taxY := partiesBottom + 8
	if !isReceipt {
		place := strings.TrimSpace(inv.PlaceOfSupply)
		if place == "" {
			place = "—"
		}
		text(pdf, marginX, taxY, 8.5, false, muted, "Place of supply: "+place)
		text(pdf, 330, taxY, 8.5, false, muted, "Reverse charge: No")
		taxY += 14
	}
	if strings.TrimSpace(inv.BuyerGSTIN) != "" {
		text(pdf, 330, taxY, 8.5, false, muted, "Buyer GSTIN: "+inv.BuyerGSTIN)
		taxY += 14
	}

	// The seller block can be tall once GSTIN/PAN/CIN are configured; push the
	// amount and the item table down instead of letting them overlap.
	amountY := math.Max(320, taxY+22)
	drawBigAmount(pdf, amountY, inv.Currency, inv.AmountPaid, inv.PaidAt, "paid")

	y := drawItemTable(pdf, amountY+48, inv)
	y += 8
	// Keep the summary block on one page; a long item table should start it on
	// a fresh page rather than letting fpdf break in the middle of the totals.
	if y > 600 {
		pdf.AddPage()
		y = 60
	}
	y = drawSummary(pdf, y, inv)

	contentEnd := y
	if isReceipt {
		historyY := y + 18
		if historyY > 700 {
			pdf.AddPage()
			historyY = 60
		}
		drawPaymentHistory(pdf, historyY, inv)
		contentEnd = historyY + 52
	} else {
		if strings.TrimSpace(inv.Seller.SAC) != "" {
			text(pdf, marginX, y+8, 8.5, false, muted, "SAC: "+inv.Seller.SAC)
		}
		declY := y + 26
		if declY > 690 {
			pdf.AddPage()
			declY = 64
		}
		drawInvoiceDeclaration(pdf, declY, inv)
		contentEnd = declY + 56
	}

	if strings.TrimSpace(inv.Notes) != "" {
		// Keep the short terms line at the bottom of a one-page document, but
		// never paint it over the declaration/footer on a multi-page one.
		noteY := contentEnd + 16
		if noteY < 742 {
			noteY = 742
		}
		if noteY > 764 {
			pdf.AddPage()
			noteY = 70
		}
		text(pdf, marginX, noteY, 8.5, false, muted, truncate(pdf, inv.Notes, contentW))
	}
	note := strings.TrimSpace(inv.Seller.LegalName)
	drawFooter(pdf, fmt.Sprintf("%s · %s paid on %s", inv.InvoiceNo, Money(inv.Currency, inv.AmountPaid), dateLong(inv.PaidAt)), note)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RenderCreditNote renders the refund document for a credit note.
func RenderCreditNote(cn *models.CreditNote) ([]byte, error) {
	pdf := newDoc("Credit note "+cn.CreditNo, "Refund document for invoice "+cn.InvoiceNo)
	drawHeader(pdf, "Credit Note")
	drawMeta(pdf, [][2]string{
		{"Credit note", cn.CreditNo},
		{"Date of issue", dateLong(cn.IssuedAt)},
		{"Original invoice", cn.InvoiceNo},
	})
	partiesBottom := drawParties(pdf, cn.Seller, "Bill to", cn.BillToLines)
	// The seller block grows with GSTIN/PAN/CIN/website. Anchor the amount
	// below the taller of the parties columns instead of a fixed y=300 that
	// overlaps those lines once the full seller profile is configured.
	amountY := math.Max(320, partiesBottom+26)
	drawBigAmount(pdf, amountY, cn.Currency, -cn.Amount, cn.IssuedAt, "credited")
	reason := cn.Reason
	if strings.TrimSpace(reason) == "" {
		reason = "Refund of subscription payment"
	}
	y := amountY + 48
	text(pdf, marginX, y, 9, false, muted, "Description")
	textRight(pdf, colAmtEnd, y, 9, false, muted, "Amount")
	y += 12
	rule(pdf, marginX, y, rightEdge, ink)
	y += 12
	text(pdf, marginX, y, 10, false, ink, truncate(pdf, "Refund — "+reason, colDescW))
	textRight(pdf, colAmtEnd, y, 10, false, ink, Money(cn.Currency, cn.Amount))
	y += 30
	text(pdf, 300, y, 10, true, ink, "Amount credited")
	textRight(pdf, colAmtEnd, y, 10, true, ink, Money(cn.Currency, cn.Amount))
	text(pdf, marginX, y+28, 9, false, muted, "Amount in words: "+AmountInWords(cn.Currency, cn.Amount))
	drawFooter(pdf, fmt.Sprintf("%s · %s credited on %s", cn.CreditNo, Money(cn.Currency, cn.Amount), dateLong(cn.IssuedAt)), cn.Seller.LegalName)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// drawInvoiceDeclaration prints the statutory declaration and signature block
// required on a GST tax invoice.
func drawInvoiceDeclaration(pdf *fpdf.Fpdf, y float64, inv *models.Invoice) {
	text(pdf, marginX, y, 8, false, subtle,
		"Declaration: We declare that this invoice shows the actual price of the services described and that all particulars are true and correct.")
	forCompany := strings.TrimSpace(inv.Seller.LegalName)
	if forCompany == "" {
		forCompany = strings.TrimSpace(inv.Seller.CompanyName)
	}
	text(pdf, rightEdge-190, y+18, 8.5, true, ink, "For "+forCompany)
	pdf.SetDrawColor(subtle.r, subtle.g, subtle.b)
	pdf.SetLineWidth(0.6)
	pdf.Line(rightEdge-190, y+44, rightEdge, y+44)
	textRight(pdf, rightEdge, y+48, 8, false, muted, "Authorised Signatory")
}
