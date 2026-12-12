package httpapi

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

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

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.AddPage()

	pdf.SetFont("Helvetica", "B", 20)
	pdf.CellFormat(0, 12, "PaySplit", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 12)
	pdf.CellFormat(0, 8, "Payment receipt", "", 1, "L", false, 0, "")
	pdf.Ln(4)

	line := func(label, value string) {
		pdf.SetFont("Helvetica", "B", 11)
		pdf.CellFormat(55, 8, label, "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 11)
		pdf.CellFormat(0, 8, value, "", 1, "L", false, 0, "")
	}

	line("Receipt number", txn.ID)
	line("Customer", user.FullName)
	line("Email", user.Email)
	line("Type", txn.Type)
	line("Status", txn.Status)
	line("Amount", formatNaira(txn.AmountKobo))
	line("Reference", txn.Reference)
	if txn.Memo != "" {
		line("Description", txn.Memo)
	}
	line("Date", txn.CreatedAt.UTC().Format("2006-01-02 15:04 MST"))

	pdf.Ln(6)
	pdf.SetFont("Helvetica", "I", 9)
	pdf.MultiCell(0, 6, "This receipt is generated from PaySplit ledger entries. Keep it for your records.", "", "L", false)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		a.fail(w, "render receipt", err)
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="receipt-%s.pdf"`, txn.ID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func writeStatementPDF(w http.ResponseWriter, from, to time.Time, rows []store.StatementRow) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(12, 12, 12)
	pdf.AddPage()

	pdf.SetFont("Helvetica", "B", 18)
	pdf.CellFormat(0, 10, "PaySplit statement", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	pdf.CellFormat(0, 6, fmt.Sprintf("%s to %s", from.Format("2006-01-02"), to.Format("2006-01-02")), "", 1, "L", false, 0, "")
	pdf.Ln(3)

	headers := []string{"Date", "Account", "Memo", "Amount (NGN)"}
	widths := []float64{32, 45, 80, 25}
	pdf.SetFont("Helvetica", "B", 9)
	pdf.SetFillColor(235, 238, 245)
	for i, h := range headers {
		pdf.CellFormat(widths[i], 8, h, "1", 0, "L", true, 0, "")
	}
	pdf.Ln(-1)

	var total int64
	pdf.SetFont("Helvetica", "", 8)
	for _, row := range rows {
		total += row.AmountKobo
		values := []string{
			row.CreatedAt.UTC().Format("2006-01-02"),
			shortAccount(row.Account),
			truncate(row.Memo, 52),
			formatNaira(row.AmountKobo),
		}
		for i, v := range values {
			pdf.CellFormat(widths[i], 7, v, "1", 0, "L", false, 0, "")
		}
		pdf.Ln(-1)
	}

	pdf.Ln(4)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(0, 8, "Net movement: "+formatNaira(total), "", 1, "L", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", "Could not render the statement.")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="statement-%s.pdf"`, to.Format("2006-01-02")))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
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
