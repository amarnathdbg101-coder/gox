package docx_test

import (
	"bytes"
	"image/color"
	"testing"
	"time"

	"github.com/amarnathdbg101-coder/gox/docx"
)

func TestPDFGenerationAdvanced(t *testing.T) {
	pdf := docx.NewPDF()
	pdf.SetFont(docx.FontHelveticaBold)
	pdf.SetFontSize(18)
	pdf.SetTextColor(37, 99, 235) // Blue text
	pdf.DrawText(50, 50, "Sales & Operations Report")

	pdf.SetFont(docx.FontHelvetica)
	pdf.SetFontSize(10)
	pdf.SetTextColor(0, 0, 0)
	pdf.DrawLine(50, 65, 550, 65)

	headers := []string{"Product", "Units Sold", "Revenue"}
	rows := [][]string{
		{"Go Production Toolkit", "1,250", "$12,500"},
		{"Cloud Infrastructure", "850", "$8,500"},
		{"Security Audits", "300", "$15,000"},
	}
	pdf.DrawTable(50, 80, headers, rows, []float64{200, 100, 150})

	pdf.AddPage()
	pdf.DrawText(50, 50, "Page 2 Appendices")
	pdf.DrawPageNumbers()

	pdfBytes := pdf.Bytes()
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-1.7")) {
		t.Fatalf("expected PDF header PDF-1.7")
	}
	if pdf.PageCount() != 2 {
		t.Fatalf("expected 2 pages, got %d", pdf.PageCount())
	}
}

func TestThermalReceiptPDF(t *testing.T) {
	receipt := docx.NewReceiptPDF()
	receipt.DrawText(20, 20, "STUDYSILO RETAIL STORE")
	receipt.DrawLine(20, 30, 200, 30)
	receipt.DrawText(20, 45, "Item: Go Handbook x1")
	receipt.DrawText(20, 60, "Total: $29.99")

	b := receipt.Bytes()
	if !bytes.HasPrefix(b, []byte("%PDF-1.7")) {
		t.Fatalf("receipt PDF failed")
	}
}

func TestCSVAndTSVGeneration(t *testing.T) {
	csvGen := docx.NewCSV(true)
	_ = csvGen.WriteHeader("ID", "Name", "Email")
	_ = csvGen.WriteRow("1", "Amarnath", "amarnath@gmail.com")

	csvBytes := csvGen.Bytes()
	if len(csvBytes) == 0 {
		t.Fatalf("expected non-empty CSV bytes")
	}

	tsvGen := docx.NewTSV()
	_ = tsvGen.WriteHeader("ID", "Name")
	_ = tsvGen.WriteRow("1", "Amarnath")
	tsvBytes := tsvGen.Bytes()
	if len(tsvBytes) == 0 {
		t.Fatalf("expected non-empty TSV bytes")
	}
}

func TestExcelXMLGeneration(t *testing.T) {
	excel := docx.NewExcel()
	excel.AddSheet("Orders", [][]string{
		{"Order ID", "Amount"},
		{"ORD-101", "$150.00"},
	})

	excelBytes := excel.Bytes()
	if !bytes.HasPrefix(excelBytes, []byte("<?xml")) {
		t.Fatalf("expected XML header")
	}
}

func TestImageCanvasChart(t *testing.T) {
	canvas := docx.NewCanvas(400, 300)
	canvas.DrawBarChart("Sales", []float64{10, 50, 80, 40}, []color.Color{
		color.RGBA{R: 255, G: 0, B: 0, A: 255},
	})

	pngBytes, err := canvas.PNGBytes()
	if err != nil || len(pngBytes) == 0 {
		t.Fatalf("failed PNG generation: %v", err)
	}
}

func TestInvoiceBuilder(t *testing.T) {
	inv := docx.InvoiceData{
		CompanyName:    "StudySilo Tech Inc.",
		CompanyAddress: "123 Tech Park, Bangalore",
		CustomerName:   "Rahul Kumar",
		InvoiceNumber:  "INV-2026-001",
		Date:           time.Now(),
		TaxPercent:     18.0,
		Currency:       "₹",
		Items: []docx.InvoiceItem{
			{Description: "Go Architecture Consulting", Quantity: 10, UnitPrice: 1500},
			{Description: "API Integration", Quantity: 1, UnitPrice: 5000},
		},
	}

	pdfBytes := docx.GenerateInvoicePDF(inv)
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-1.7")) {
		t.Fatalf("invoice PDF failed")
	}

	csvBytes := docx.GenerateInvoiceCSV(inv)
	if len(csvBytes) == 0 {
		t.Fatalf("invoice CSV failed")
	}
}
