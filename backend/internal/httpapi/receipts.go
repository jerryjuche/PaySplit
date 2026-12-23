package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

var (
	pdfNavy  = [3]int{13, 23, 38}
	pdfBlue  = [3]int{34, 166, 242}
	pdfInk   = [3]int{16, 24, 40}
	pdfMuted = [3]int{102, 112, 133}
	pdfLine  = [3]int{226, 232, 240}
	pdfSoft  = [3]int{244, 248, 252}
	pdfTint  = [3]int{240, 248, 255}
	pdfGreen = [3]int{28, 140, 90}
	pdfRed   = [3]int{192, 57, 43}
)

func setFill(pdf *fpdf.Fpdf, c [3]int) { pdf.SetFillColor(c[0], c[1], c[2]) }
func setText(pdf *fpdf.Fpdf, c [3]int) { pdf.SetTextColor(c[0], c[1], c[2]) }
func setDraw(pdf *fpdf.Fpdf, c [3]int) { pdf.SetDrawColor(c[0], c[1], c[2]) }

// pdfNaira formats kobo as a signed naira amount with thousands separators.
func pdfNaira(kobo int64) string {
	sign := ""
	if kobo < 0 {
		sign = "-"
		kobo = -kobo
	}
	return fmt.Sprintf("%sNGN %s.%02d", sign, commaInt(kobo/100), kobo%100)
}

func commaInt(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
	}
	for i := lead; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// pdfFit shortens text with an ellipsis so it fits the given width.
func pdfFit(pdf *fpdf.Fpdf, text string, maxWidth float64) string {
	if pdf.GetStringWidth(text) <= maxWidth {
		return text
	}
	r := []rune(text)
	for len(r) > 0 && pdf.GetStringWidth(strings.TrimRight(string(r), " ")+"...") > maxWidth {
		r = r[:len(r)-1]
	}
	return strings.TrimRight(string(r), " ") + "..."
}

func memoOrDash(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "-"
	}
	return value
}

func (a *API) transactionReceipt(w http.ResponseWriter, r *http.Request) {
	txn, err := a.db.GetTransaction(r.Context(), userIDFrom(r), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Transaction not found.")
		return
	}
	if err != nil {
		a.fail(w, "get transaction", err)
		return
	}
	if txn.Status != "success" {
		writeError(w, http.StatusUnprocessableEntity, "receipt_unavailable",
			"Only successful transactions have a receipt.")
		return
	}

	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load user", err)
		return
	}

	var buf bytes.Buffer
	if err := buildReceiptPDF(&buf, user, txn); err != nil {
		a.fail(w, "render receipt", err)
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="receipt-%s.pdf"`, txn.ID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func buildReceiptPDF(out io.Writer, user store.User, txn store.Transaction) error {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(18, 20, 18)
	pdf.SetAutoPageBreak(true, 24)
	pdf.AliasNbPages("{nb}")
	pdf.SetFooterFunc(func() {
		pdf.SetFont("Helvetica", "", 8)
		setText(pdf, pdfMuted)
		pdf.SetY(-16)
		pdf.CellFormat(0, 5, fmt.Sprintf("PaySplit  |  Receipt %s  |  Page %d of {nb}", txn.ID, pdf.PageNo()), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()

	// Brand band.
	setFill(pdf, pdfNavy)
	pdf.Rect(0, 0, 210, 34, "F")
	setFill(pdf, pdfBlue)
	pdf.Rect(0, 34, 210, 2, "F")
	setText(pdf, [3]int{255, 255, 255})
	pdf.SetFont("Helvetica", "B", 22)
	pdf.SetXY(18, 10)
	pdf.CellFormat(90, 10, "PaySplit", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 9)
	pdf.SetXY(100, 13)
	pdf.CellFormat(92, 6, "PAYMENT RECEIPT", "", 0, "R", false, 0, "")

	// Title.
	setText(pdf, pdfInk)
	pdf.SetFont("Helvetica", "B", 16)
	pdf.SetXY(18, 46)
	pdf.CellFormat(0, 9, "Payment receipt", "", 1, "L", false, 0, "")
	pdf.SetX(18)
	pdf.SetFont("Helvetica", "", 8.5)
	setText(pdf, pdfMuted)
	pdf.CellFormat(0, 5, "Receipt number  "+txn.ID, "", 1, "L", false, 0, "")

	// Amount card.
	y := pdf.GetY() + 6
	setFill(pdf, pdfTint)
	pdf.Rect(18, y, 174, 36, "F")
	setFill(pdf, pdfBlue)
	pdf.Rect(18, y, 3, 36, "F")
	pdf.SetXY(28, y+5)
	pdf.SetFont("Helvetica", "B", 8.5)
	setText(pdf, pdfMuted)
	pdf.CellFormat(80, 5, "AMOUNT PAID", "", 2, "L", false, 0, "")
	pdf.SetX(28)
	pdf.SetFont("Helvetica", "B", 25)
	setText(pdf, pdfInk)
	pdf.CellFormat(112, 14, pdfFit(pdf, pdfNaira(txn.AmountKobo), 108), "", 0, "L", false, 0, "")
	setFill(pdf, pdfGreen)
	pdf.Rect(154, y+13, 30, 9, "F")
	setText(pdf, [3]int{255, 255, 255})
	pdf.SetFont("Helvetica", "B", 8.5)
	pdf.SetXY(154, y+13)
	pdf.CellFormat(30, 9, "PAID", "", 0, "C", false, 0, "")

	// Detail rows.
	pdf.SetY(y + 46)
	detail := func(label, value string) {
		setDraw(pdf, pdfLine)
		pdf.SetLineWidth(0.2)
		pdf.Line(18, pdf.GetY(), 192, pdf.GetY())
		top := pdf.GetY() + 3
		pdf.SetXY(18, top)
		pdf.SetFont("Helvetica", "", 9.5)
		setText(pdf, pdfMuted)
		pdf.CellFormat(60, 7, label, "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "B", 10)
		setText(pdf, pdfInk)
		pdf.CellFormat(114, 7, pdfFit(pdf, value, 112), "", 0, "R", false, 0, "")
		pdf.SetY(top + 8)
	}
	detail("Customer", memoOrDash(user.FullName))
	detail("Email", memoOrDash(user.Email))
	detail("Description", memoOrDash(txn.Memo))
	detail("Type", titleCaseLabel(txn.Type))
	detail("Date", txn.CreatedAt.UTC().Format("02 Jan 2006, 15:04 MST"))
	detail("Settlement reference", memoOrDash(txn.Reference))
	if strings.TrimSpace(txn.ProviderRef) != "" {
		detail("Provider reference", txn.ProviderRef)
	}
	detail("Fee", pdfNaira(txn.FeeKobo))

	// Footnote.
	pdf.SetY(pdf.GetY() + 10)
	pdf.SetFont("Helvetica", "I", 8.5)
	setText(pdf, pdfMuted)
	pdf.MultiCell(0, 5, "This receipt is generated from PaySplit ledger entries. Keep it for your records.", "", "L", false)

	return pdf.Output(out)
}

func titleCaseLabel(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "-"
	}
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
	for i, p := range parts {
		if len(p) == 0 {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
	}
	return strings.Join(parts, " ")
}

func writeStatementPDF(w http.ResponseWriter, from, to time.Time, rows []store.StatementRow, user store.User) {
	var buf bytes.Buffer
	if err := buildStatementPDF(&buf, from, to, rows, user); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "Could not render the statement.")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="statement-%s.pdf"`, to.Format("2006-01-02")))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func buildStatementPDF(out io.Writer, from, to time.Time, rows []store.StatementRow, user store.User) error {
	const (
		left   = 12.0
		right  = 198.0
		width  = 186.0
		dateW  = 26.0
		accW   = 46.0
		descW  = 76.0
		amtW   = 38.0
		rowH   = 8.0
		rowEnd = 262.0
	)

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(left, 16, 12)
	pdf.SetAutoPageBreak(true, 20)
	pdf.AliasNbPages("{nb}")
	pdf.SetFooterFunc(func() {
		pdf.SetFont("Helvetica", "", 8)
		setText(pdf, pdfMuted)
		pdf.SetY(-14)
		pdf.SetX(left)
		pdf.CellFormat(120, 5, "PaySplit  |  Account statement  |  "+from.Format("02 Jan 2006")+" to "+to.Format("02 Jan 2006"), "", 0, "L", false, 0, "")
		pdf.SetX(150)
		pdf.CellFormat(48, 5, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	})

	drawBand := func() {
		setFill(pdf, pdfNavy)
		pdf.Rect(0, 0, 210, 28, "F")
		setFill(pdf, pdfBlue)
		pdf.Rect(0, 28, 210, 2, "F")
		setText(pdf, [3]int{255, 255, 255})
		pdf.SetFont("Helvetica", "B", 20)
		pdf.SetXY(left, 8)
		pdf.CellFormat(90, 10, "PaySplit", "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "B", 9)
		pdf.SetXY(100, 10)
		pdf.CellFormat(98, 6, "ACCOUNT STATEMENT", "", 0, "R", false, 0, "")
	}

	tableHead := func(y float64) float64 {
		setFill(pdf, pdfSoft)
		pdf.Rect(left, y, width, 9, "F")
		pdf.SetFont("Helvetica", "B", 8.5)
		setText(pdf, pdfMuted)
		pdf.SetXY(left+3, y)
		pdf.CellFormat(dateW-3, 9, "DATE", "", 0, "L", false, 0, "")
		pdf.CellFormat(accW, 9, "ACCOUNT", "", 0, "L", false, 0, "")
		pdf.CellFormat(descW, 9, "DESCRIPTION", "", 0, "L", false, 0, "")
		pdf.CellFormat(amtW-3, 9, "AMOUNT", "", 0, "R", false, 0, "")
		return y + 9
	}

	var credits, debits int64
	for _, r := range rows {
		if r.AmountKobo >= 0 {
			credits += r.AmountKobo
		} else {
			debits += -r.AmountKobo
		}
	}
	net := credits - debits

	pdf.AddPage()
	drawBand()

	// Period and customer.
	pdf.SetXY(left, 36)
	pdf.SetFont("Helvetica", "B", 12)
	setText(pdf, pdfInk)
	pdf.CellFormat(0, 6, from.Format("02 Jan 2006")+"  to  "+to.Format("02 Jan 2006"), "", 1, "L", false, 0, "")
	pdf.SetX(left)
	pdf.SetFont("Helvetica", "", 9)
	setText(pdf, pdfMuted)
	pdf.CellFormat(0, 5, "Prepared for "+memoOrDash(user.FullName)+"  ("+memoOrDash(user.Email)+")", "", 1, "L", false, 0, "")
	pdf.SetX(left)
	pdf.CellFormat(0, 5, "Generated "+time.Now().UTC().Format("02 Jan 2006, 15:04 MST"), "", 1, "L", false, 0, "")

	// Summary boxes.
	boxes := []struct {
		label string
		value string
		tone  [3]int
	}{
		{"MONEY IN", pdfNaira(credits), pdfGreen},
		{"MONEY OUT", pdfNaira(debits), pdfRed},
		{"NET MOVEMENT", pdfNaira(net), pdfNavy},
	}
	boxY := 58.0
	for i, box := range boxes {
		bx := left + float64(i)*(60+3)
		setFill(pdf, pdfSoft)
		pdf.Rect(bx, boxY, 60, 24, "F")
		setText(pdf, pdfMuted)
		pdf.SetFont("Helvetica", "B", 7.5)
		pdf.SetXY(bx+5, boxY+4)
		pdf.CellFormat(50, 4, box.label, "", 0, "L", false, 0, "")
		setText(pdf, box.tone)
		pdf.SetFont("Helvetica", "B", 13)
		pdf.SetXY(bx+5, boxY+10)
		pdf.CellFormat(52, 9, pdfFit(pdf, box.value, 51), "", 0, "L", false, 0, "")
	}

	y := tableHead(92)

	if len(rows) == 0 {
		pdf.SetFont("Helvetica", "", 10)
		setText(pdf, pdfMuted)
		pdf.SetXY(left, y+10)
		pdf.CellFormat(width, 8, "No ledger entries in this period.", "", 0, "C", false, 0, "")
		return pdf.Output(out)
	}

	for i, r := range rows {
		if y+rowH > rowEnd {
			pdf.AddPage()
			drawBand()
			y = tableHead(38)
		}
		if i%2 == 1 {
			setFill(pdf, [3]int{249, 251, 253})
			pdf.Rect(left, y, width, rowH, "F")
		}
		pdf.SetXY(left+3, y)
		pdf.SetFont("Helvetica", "", 8.5)
		setText(pdf, pdfInk)
		pdf.CellFormat(dateW-3, rowH, r.CreatedAt.UTC().Format("02 Jan 06"), "", 0, "L", false, 0, "")
		pdf.CellFormat(accW, rowH, pdfFit(pdf, memoOrDash(r.Account), accW-3), "", 0, "L", false, 0, "")
		pdf.CellFormat(descW, rowH, pdfFit(pdf, memoOrDash(r.Memo), descW-3), "", 0, "L", false, 0, "")
		if r.AmountKobo >= 0 {
			setText(pdf, pdfGreen)
		} else {
			setText(pdf, pdfRed)
		}
		pdf.SetFont("Helvetica", "B", 8.5)
		pdf.CellFormat(amtW-3, rowH, pdfNaira(r.AmountKobo), "", 0, "R", false, 0, "")
		y += rowH
	}

	if y+20 > rowEnd {
		pdf.AddPage()
		drawBand()
		y = tableHead(38)
	}
	setDraw(pdf, pdfLine)
	pdf.SetLineWidth(0.3)
	pdf.Line(left, y+3, right, y+3)
	pdf.SetXY(left, y+5)
	pdf.SetFont("Helvetica", "B", 10)
	setText(pdf, pdfInk)
	pdf.CellFormat(148, 8, fmt.Sprintf("Net movement  (%d entries)", len(rows)), "", 0, "R", false, 0, "")
	pdf.CellFormat(38, 8, pdfNaira(net), "", 0, "R", false, 0, "")

	pdf.SetXY(left, y+17)
	pdf.SetFont("Helvetica", "I", 8)
	setText(pdf, pdfMuted)
	pdf.MultiCell(width, 5, "This statement is generated from PaySplit ledger entries for the selected period. Keep it for your records.", "", "L", false)

	return pdf.Output(out)
}

func shortAccount(code string) string {
	if len(code) <= 22 {
		return code
	}
	return code[:19] + "..."
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}
