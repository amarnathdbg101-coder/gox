package docx

import (
	"fmt"
	"strings"
	"time"
)

// InvoiceItem represents a line item in an invoice or bill.
type InvoiceItem struct {
	Description string
	Quantity    int
	UnitPrice   float64
}

// InvoiceData holds complete invoice/bill details.
// Extra fields (GSTIN, Status, Discount, Shipping, Notes, CGST/SGST/IGST) are optional
// and default gracefully when omitted.
type InvoiceData struct {
	CompanyName     string
	CompanyAddress  string
	CompanyGSTIN    string
	CustomerName    string
	CustomerAddress string
	CustomerGSTIN   string
	InvoiceNumber   string
	Date            time.Time
	DueDate         time.Time
	Status          string // e.g. "PAID", "UNPAID", "OVERDUE"
	Items           []InvoiceItem
	DiscountAmount  float64
	DiscountPercent float64
	TaxPercent      float64
	CGSTPercent     float64
	SGSTPercent     float64
	IGSTPercent     float64
	ShippingFee     float64
	Currency        string
	Notes           string
	PaymentTerms    string
}

// GenerateInvoicePDF builds a polished, multi-page-capable PDF bill/invoice document.
func GenerateInvoicePDF(data InvoiceData) []byte {
	pdf := NewPDFWithOptions(PDFOptions{
		PageSize: PageSizeA4,
		Margin:   40,
		Compress: true,
		Metadata: PDFMetadata{
			Title:   "Invoice " + data.InvoiceNumber,
			Author:  data.CompanyName,
			Subject: "Invoice for " + data.CustomerName,
		},
	})

	// Top Accent Bar
	pdf.SetFillColor(37, 99, 235)
	pdf.DrawRect(0, 0, 595.28, 8, true)

	// Company Header
	pdf.SetFont(FontHelveticaBold)
	pdf.SetFontSize(20)
	pdf.SetTextColor(15, 23, 42)
	pdf.DrawText(40, 48, data.CompanyName)

	pdf.SetFont(FontHelvetica)
	pdf.SetFontSize(9.5)
	pdf.SetTextColor(71, 85, 105)
	nextLeftY := pdf.DrawTextWrapped(40, 66, 280, 13, data.CompanyAddress)
	if data.CompanyGSTIN != "" {
		pdf.DrawText(40, nextLeftY, "GSTIN: "+data.CompanyGSTIN)
		nextLeftY += 13
	}

	// Invoice Meta (Right Column)
	pdf.SetFont(FontHelveticaBold)
	pdf.SetFontSize(18)
	pdf.SetTextColor(37, 99, 235)
	pdf.DrawTextAligned(350, 48, 205, "INVOICE", AlignRight)

	pdf.SetFont(FontHelvetica)
	pdf.SetFontSize(9.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.DrawTextAligned(350, 66, 205, "Invoice #: "+data.InvoiceNumber, AlignRight)

	invDate := data.Date
	if invDate.IsZero() {
		invDate = time.Now()
	}
	pdf.DrawTextAligned(350, 80, 205, "Date: "+invDate.Format("2006-01-02"), AlignRight)
	if !data.DueDate.IsZero() {
		pdf.DrawTextAligned(350, 94, 205, "Due: "+data.DueDate.Format("2006-01-02"), AlignRight)
	}

	if data.Status != "" {
		bg := [3]int{226, 232, 240}
		fg := [3]int{51, 65, 85}
		switch strings.ToUpper(data.Status) {
		case "PAID":
			bg, fg = [3]int{220, 252, 231}, [3]int{22, 101, 52}
		case "OVERDUE":
			bg, fg = [3]int{254, 226, 226}, [3]int{153, 27, 27}
		case "UNPAID", "PENDING":
			bg, fg = [3]int{254, 249, 195}, [3]int{133, 77, 14}
		}
		pdf.DrawBadge(475, 104, strings.ToUpper(data.Status), bg, fg)
	}

	// Divider
	dividerY := 130.0
	if nextLeftY+10 > dividerY {
		dividerY = nextLeftY + 10
	}
	pdf.SetStrokeColor(226, 232, 240)
	pdf.SetLineWidth(1)
	pdf.DrawLine(40, dividerY, 555, dividerY)

	// Customer Info
	custY := dividerY + 18
	pdf.SetFont(FontHelveticaBold)
	pdf.SetFontSize(9)
	pdf.SetTextColor(100, 116, 139)
	pdf.DrawText(40, custY, "BILLED TO")

	pdf.SetFont(FontHelveticaBold)
	pdf.SetFontSize(11)
	pdf.SetTextColor(15, 23, 42)
	pdf.DrawText(40, custY+15, data.CustomerName)

	pdf.SetFont(FontHelvetica)
	pdf.SetFontSize(9.5)
	pdf.SetTextColor(71, 85, 105)
	tableY := custY + 30
	if data.CustomerAddress != "" {
		tableY = pdf.DrawTextWrapped(40, tableY, 280, 13, data.CustomerAddress)
	}
	if data.CustomerGSTIN != "" {
		pdf.DrawText(40, tableY, "GSTIN: "+data.CustomerGSTIN)
		tableY += 13
	}

	curr := data.Currency
	if curr == "" {
		curr = "$"
	}

	// Items Table
	headers := []string{"Description", "Qty", "Unit Price", "Total"}
	widths := []float64{255, 55, 100, 105}
	aligns := []Align{AlignLeft, AlignRight, AlignRight, AlignRight}

	rows := make([][]string, len(data.Items))
	var subtotal float64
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

	endY := pdf.DrawTableStyled(TableOptions{
		X:             40,
		Y:             tableY + 10,
		Headers:       headers,
		Rows:          rows,
		ColWidths:     widths,
		ColAligns:     aligns,
		HeaderFillRGB: [3]int{37, 99, 235},
		HeaderTextRGB: [3]int{255, 255, 255},
		ZebraFillRGB:  [3]int{248, 250, 252},
		BorderRGB:     [3]int{226, 232, 240},
		TextRGB:       [3]int{15, 23, 42},
		FontSize:      9.5,
		CellPadding:   6,
		BottomMargin:  60,
		RepeatHeader:  true,
		WrapText:      true,
	})

	// Ensure summary fits on page
	if endY+120 > 800 {
		pdf.AddPage()
		endY = 48
	}

	discount := data.DiscountAmount
	if data.DiscountPercent > 0 {
		discount += subtotal * (data.DiscountPercent / 100.0)
	}
	taxable := subtotal - discount
	if taxable < 0 {
		taxable = 0
	}

	summaryY := endY + 18
	pdf.SetFont(FontHelvetica)
	pdf.SetFontSize(9.5)
	pdf.SetTextColor(71, 85, 105)

	drawSummaryRow := func(label, val string) {
		pdf.DrawText(355, summaryY, label)
		pdf.DrawTextAligned(445, summaryY, 110, val, AlignRight)
		summaryY += 15
	}

	drawSummaryRow("Subtotal:", fmt.Sprintf("%s%.2f", curr, subtotal))
	if discount > 0 {
		drawSummaryRow("Discount:", fmt.Sprintf("-%s%.2f", curr, discount))
	}

	var totalTax float64
	if data.CGSTPercent > 0 || data.SGSTPercent > 0 || data.IGSTPercent > 0 {
		if data.CGSTPercent > 0 {
			cgst := taxable * (data.CGSTPercent / 100.0)
			totalTax += cgst
			drawSummaryRow(fmt.Sprintf("CGST (%.1f%%):", data.CGSTPercent), fmt.Sprintf("%s%.2f", curr, cgst))
		}
		if data.SGSTPercent > 0 {
			sgst := taxable * (data.SGSTPercent / 100.0)
			totalTax += sgst
			drawSummaryRow(fmt.Sprintf("SGST (%.1f%%):", data.SGSTPercent), fmt.Sprintf("%s%.2f", curr, sgst))
		}
		if data.IGSTPercent > 0 {
			igst := taxable * (data.IGSTPercent / 100.0)
			totalTax += igst
			drawSummaryRow(fmt.Sprintf("IGST (%.1f%%):", data.IGSTPercent), fmt.Sprintf("%s%.2f", curr, igst))
		}
	} else {
		totalTax = taxable * (data.TaxPercent / 100.0)
		drawSummaryRow(fmt.Sprintf("Tax (%.1f%%):", data.TaxPercent), fmt.Sprintf("%s%.2f", curr, totalTax))
	}

	if data.ShippingFee > 0 {
		drawSummaryRow("Shipping:", fmt.Sprintf("%s%.2f", curr, data.ShippingFee))
	}

	grandTotal := taxable + totalTax + data.ShippingFee

	// Grand Total highlight box
	pdf.SetFillColor(239, 246, 255)
	pdf.DrawRoundedRect(345, summaryY+2, 210, 26, 4, true)
	pdf.SetFont(FontHelveticaBold)
	pdf.SetFontSize(11.5)
	pdf.SetTextColor(30, 58, 138)
	pdf.DrawText(355, summaryY+19, "Grand Total")
	pdf.DrawTextAligned(445, summaryY+19, 100, fmt.Sprintf("%s%.2f", curr, grandTotal), AlignRight)

	// Notes & Payment Terms
	noteY := summaryY + 46
	if data.PaymentTerms != "" {
		pdf.SetFont(FontHelveticaBold)
		pdf.SetFontSize(9)
		pdf.SetTextColor(71, 85, 105)
		pdf.DrawText(40, noteY, "Payment Terms:")
		pdf.SetFont(FontHelvetica)
		noteY = pdf.DrawTextWrapped(40, noteY+13, 300, 12, data.PaymentTerms) + 6
	}
	if data.Notes != "" {
		pdf.SetFont(FontHelveticaBold)
		pdf.SetFontSize(9)
		pdf.SetTextColor(71, 85, 105)
		pdf.DrawText(40, noteY, "Notes:")
		pdf.SetFont(FontHelvetica)
		pdf.DrawTextWrapped(40, noteY+13, 500, 12, data.Notes)
	}

	pdf.DrawPageNumbers()
	return pdf.Bytes()
}

// GenerateInvoiceCSV exports invoice line items into a UTF-8 BOM CSV spreadsheet.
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

// GenerateInvoiceXLSX exports an invoice into a genuine native Excel .xlsx workbook
// containing typed numbers and live SUM formulas.
func GenerateInvoiceXLSX(data InvoiceData) ([]byte, error) {
	wb := NewXLSX()
	rows := make([][]any, 0, len(data.Items)+4)
	rows = append(rows, []any{"Description", "Quantity", "Unit Price", "Total"})

	for i, item := range data.Items {
		excelRow := i + 2
		rows = append(rows, []any{
			item.Description,
			item.Quantity,
			round2(item.UnitPrice),
			fmt.Sprintf("=B%d*C%d", excelRow, excelRow),
		})
	}
	lastItemRow := len(data.Items) + 1
	rows = append(rows, []any{"", "", "Subtotal", fmt.Sprintf("=SUM(D2:D%d)", lastItemRow)})
	if data.TaxPercent > 0 {
		subRow := lastItemRow + 1
		rows = append(rows, []any{"", "", fmt.Sprintf("Tax (%.1f%%)", data.TaxPercent), fmt.Sprintf("=D%d*%.4f", subRow, data.TaxPercent/100.0)})
		rows = append(rows, []any{"", "", "Grand Total", fmt.Sprintf("=D%d+D%d", subRow, subRow+1)})
	}

	sheetName := "Invoice"
	if data.InvoiceNumber != "" {
		sheetName = data.InvoiceNumber
	}
	wb.AddTypedSheet(sheetName, rows)
	wb.SetColumnWidths(sheetName, []float64{38, 12, 16, 16})
	return wb.Bytes()
}
