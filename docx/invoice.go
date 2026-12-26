package docx

import (
	"fmt"
	"time"
)

// InvoiceItem represents a line item in an invoice or bill.
type InvoiceItem struct {
	Description string
	Quantity    int
	UnitPrice   float64
}

// InvoiceData holds complete invoice/bill details.
type InvoiceData struct {
	CompanyName    string
	CompanyAddress string
	CustomerName   string
	InvoiceNumber  string
	Date           time.Time
	Items          []InvoiceItem
	TaxPercent     float64
	Currency       string
}

// GenerateInvoicePDF builds a professional PDF bill/invoice document.
func GenerateInvoicePDF(data InvoiceData) []byte {
	pdf := NewPDF()

	// Header
	pdf.SetFontSize(20)
	pdf.DrawText(40, 40, data.CompanyName)

	pdf.SetFontSize(10)
	pdf.DrawText(40, 60, data.CompanyAddress)

	pdf.SetFontSize(16)
	pdf.DrawText(400, 40, "INVOICE / BILL")

	pdf.SetFontSize(10)
	pdf.DrawText(400, 60, "Invoice #: "+data.InvoiceNumber)
	dateStr := data.Date.Format("2006-01-02")
	if data.Date.IsZero() {
		dateStr = time.Now().Format("2006-01-02")
	}
	pdf.DrawText(400, 75, "Date: "+dateStr)

	// Divider line
	pdf.DrawLine(40, 95, 550, 95)

	// Customer Info
	pdf.DrawText(40, 115, "Billed To: "+data.CustomerName)

	// Items Table
	headers := []string{"Description", "Qty", "Unit Price", "Total"}
	widths := []float64{250, 60, 100, 100}

	rows := make([][]string, len(data.Items))
	var subtotal float64

	curr := data.Currency
	if curr == "" {
		curr = "$"
	}

	for i, item := range data.Items {
		tot := float64(item.Quantity) * item.UnitPrice
		subtotal += tot
		rows[i] = []string{
			item.Description,
			fmt.Sprintf("%d", item.Quantity),
			fmt.Sprintf("%s%.2f", curr, item.UnitPrice),
			fmt.Sprintf("%s%.2f", curr, tot),
		}
	}

	pdf.DrawTable(40, 135, headers, rows, widths)

	// Summary Footer
	taxAmount := subtotal * (data.TaxPercent / 100.0)
	grandTotal := subtotal + taxAmount

	summaryY := 135.0 + float64(len(rows)+2)*20.0 + 10.0
	pdf.DrawText(350, summaryY, fmt.Sprintf("Subtotal: %s%.2f", curr, subtotal))
	pdf.DrawText(350, summaryY+15, fmt.Sprintf("Tax (%.1f%%): %s%.2f", data.TaxPercent, curr, taxAmount))

	pdf.SetFontSize(12)
	pdf.DrawText(350, summaryY+35, fmt.Sprintf("Grand Total: %s%.2f", curr, grandTotal))

	return pdf.Bytes()
}

// GenerateInvoiceCSV exports invoice line items into a CSV spreadsheet.
func GenerateInvoiceCSV(data InvoiceData) []byte {
	c := NewCSV(true) // Enable UTF-8 BOM for Excel
	_ = c.WriteHeader("Description", "Quantity", "Unit Price", "Total")

	curr := data.Currency
	if curr == "" {
		curr = "$"
	}

	for _, item := range data.Items {
		tot := float64(item.Quantity) * item.UnitPrice
		_ = c.WriteRow(item.Description, item.Quantity, fmt.Sprintf("%s%.2f", curr, item.UnitPrice), fmt.Sprintf("%s%.2f", curr, tot))
	}
	return c.Bytes()
}
