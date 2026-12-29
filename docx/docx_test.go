package docx_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/amarnathdbg101-coder/gox/docx"
)

// verifyPDFXRef validates that every object offset in the XRef table points to the exact "N 0 obj" header.
func verifyPDFXRef(t *testing.T, data []byte) {
	t.Helper()
	if !bytes.HasPrefix(data, []byte("%PDF-1.7")) {
		t.Fatalf("missing %%PDF-1.7 header")
	}
	s := string(data)
	idx := strings.LastIndex(s, "startxref\n")
	if idx < 0 {
		t.Fatalf("missing startxref")
	}
	rest := s[idx+len("startxref\n"):]
	nl := strings.IndexByte(rest, '\n')
	if nl < 0 {
		t.Fatalf("invalid startxref line")
	}
	xrefOff, err := strconv.Atoi(strings.TrimSpace(rest[:nl]))
	if err != nil {
		t.Fatalf("invalid xref offset: %v", err)
	}
	xrefPart := s[xrefOff:]
	if !strings.HasPrefix(xrefPart, "xref\n") {
		t.Fatalf("expected xref at offset %d, got %q", xrefOff, xrefPart[:min(16, len(xrefPart))])
	}
	lines := strings.Split(xrefPart, "\n")
	header := strings.Fields(lines[1])
	count, err := strconv.Atoi(header[1])
	if err != nil {
		t.Fatalf("invalid xref count: %v", err)
	}
	for objID := 1; objID < count; objID++ {
		entry := lines[2+objID]
		offStr := strings.TrimSpace(entry[:10])
		off, err := strconv.Atoi(offStr)
		if err != nil {
			t.Fatalf("invalid xref entry %d: %q", objID, entry)
		}
		want := fmt.Sprintf("%d 0 obj\n", objID)
		if !strings.HasPrefix(s[off:], want) {
			t.Fatalf("xref mismatch for obj %d at offset %d: want %q, got %q", objID, off, want, s[off:min(len(s), off+20)])
		}
	}
}

func TestPDFGenerationAdvanced(t *testing.T) {
	pdf := docx.NewPDFWithOptions(docx.PDFOptions{
		PageSize: docx.PageSizeA4,
		Margin:   40,
		Compress: true,
		Metadata: docx.PDFMetadata{
			Title:  "Sales Report",
			Author: "Amarnath",
		},
	})
	pdf.SetFont(docx.FontHelveticaBold)
	pdf.SetFontSize(18)
	pdf.SetTextColor(37, 99, 235)
	pdf.DrawText(50, 50, "Sales & Operations Report")
	pdf.DrawBadge(470, 35, "VERIFIED", [3]int{220, 252, 231}, [3]int{22, 101, 52})

	pdf.SetFont(docx.FontHelvetica)
	pdf.SetFontSize(10)
	pdf.SetTextColor(0, 0, 0)
	pdf.DrawLine(50, 65, 550, 65)
	pdf.DrawRoundedRect(50, 72, 200, 30, 5, false)
	pdf.DrawCircle(540, 87, 10, true)

	headers := []string{"Product", "Units Sold", "Revenue"}
	rows := [][]string{
		{"Go Production Toolkit", "1,250", "$12,500"},
		{"Cloud Infrastructure", "850", "$8,500"},
		{"Security Audits", "300", "$15,000"},
	}
	pdf.DrawTable(50, 115, headers, rows, []float64{200, 100, 150})

	// Embed a pure-Go bar chart right into the PDF!
	chart := docx.NewCanvas(360, 180)
	chart.DrawBarChartLabeled("QUARTERLY", []string{"Q1", "Q2", "Q3", "Q4"}, []float64{12, 28, 45, 38}, nil)
	if err := pdf.DrawCanvas(chart, 50, 220, 360, 180); err != nil {
		t.Fatalf("DrawCanvas failed: %v", err)
	}

	pdf.AddPage()
	pdf.DrawTextWrapped(50, 50, 300, 14, "Page 2 Appendices with long wrapped text that cleanly wraps across multiple lines inside the PDF document.")
	pdf.DrawPageNumbers()

	pdfBytes := pdf.Bytes()
	verifyPDFXRef(t, pdfBytes)

	if pdf.PageCount() != 2 {
		t.Fatalf("expected 2 pages, got %d", pdf.PageCount())
	}
}

func TestPDFAutoPaginationTable(t *testing.T) {
	pdf := docx.NewPDF()
	headers := []string{"ID", "Description", "Amount"}
	rows := make([][]string, 60)
	for i := range rows {
		rows[i] = []string{
			fmt.Sprintf("ITEM-%03d", i+1),
			"Enterprise cloud subscription and support package",
			fmt.Sprintf("$%.2f", float64(i+1)*99.5),
		}
	}
	pdf.DrawTable(40, 60, headers, rows, []float64{80, 320, 100})
	if pdf.PageCount() < 2 {
		t.Fatalf("expected table to auto-paginate across >=2 pages, got %d", pdf.PageCount())
	}
	verifyPDFXRef(t, pdf.Bytes())
}

func TestPDFCompressionSmaller(t *testing.T) {
	build := func(compress bool) []byte {
		p := docx.NewPDFWithOptions(docx.PDFOptions{Compress: compress})
		for i := 0; i < 40; i++ {
			p.DrawText(40, float64(40+i*15), "Repeated line for compression benchmark testing in native PDF 1.7 engine.")
		}
		return p.Bytes()
	}
	raw := build(false)
	comp := build(true)
	if len(comp) >= len(raw) {
		t.Fatalf("expected compressed PDF (%d) to be smaller than raw (%d)", len(comp), len(raw))
	}
	verifyPDFXRef(t, comp)
}

func TestThermalReceiptPDF(t *testing.T) {
	receipt := docx.NewReceiptPDF()
	receipt.DrawText(20, 20, "STUDYSILO RETAIL STORE")
	receipt.DrawLine(20, 30, 200, 30)
	receipt.DrawText(20, 45, "Item: Go Handbook x1")
	receipt.DrawText(20, 60, "Total: $29.99")

	b := receipt.Bytes()
	verifyPDFXRef(t, b)
}

func TestCSVAndTSVGeneration(t *testing.T) {
	csvGen := docx.NewCSV(true).SetFormulaProtection(true)
	_ = csvGen.WriteHeader("ID", "Name", "Formula", "Balance")
	_ = csvGen.WriteRow(1, "Amarnath", "=SUM(A1:A5)", -42.5)

	csvBytes := csvGen.Bytes()
	s := string(csvBytes)
	if !strings.Contains(s, "'=SUM(A1:A5)") {
		t.Fatalf("expected formula neutralization, got %q", s)
	}
	if !strings.Contains(s, "-42.5") || strings.Contains(s, "'-42.5") {
		t.Fatalf("expected plain negative number to remain unquoted, got %q", s)
	}

	// Lazy O(1) streaming test
	var streamBuf bytes.Buffer
	count := 0
	err := docx.NewCSV(false).StreamFunc(&streamBuf, []string{"N"}, func() ([]any, bool) {
		if count >= 5 {
			return nil, false
		}
		count++
		return []any{count}, true
	})
	if err != nil {
		t.Fatalf("StreamFunc failed: %v", err)
	}
	if !strings.Contains(streamBuf.String(), "5") {
		t.Fatalf("unexpected stream output: %q", streamBuf.String())
	}

	tsvGen := docx.NewTSV()
	_ = tsvGen.WriteHeader("ID", "Name")
	_ = tsvGen.WriteRow("1", "Amarnath")
	if !strings.Contains(string(tsvGen.Bytes()), "ID\tName") {
		t.Fatalf("expected tab delimiter in TSV")
	}
}

func TestExcelXMLGeneration(t *testing.T) {
	excel := docx.NewExcel()
	excel.AddSheet("First:Sheet/Name", [][]string{
		{"Order ID", "Amount"},
		{"ORD-101", "150.50"},
	})
	excel.AddSheet("Second", [][]string{
		{"Code"},
		{"00123"},
	})

	excelBytes := excel.Bytes()
	s := string(excelBytes)
	if !bytes.HasPrefix(excelBytes, []byte("<?xml")) {
		t.Fatalf("expected XML header")
	}
	if strings.Index(s, "First_Sheet_Name") > strings.Index(s, "Second") {
		t.Fatalf("expected sheet insertion order to be preserved")
	}
	if !strings.Contains(s, `ss:Type="Number">150.50`) {
		t.Fatalf("expected numeric auto-typing for 150.50")
	}
	if !strings.Contains(s, `ss:Type="String">00123`) {
		t.Fatalf("expected leading-zero string preservation for 00123")
	}
}

func TestNativeXLSXGeneration(t *testing.T) {
	wb := docx.NewXLSX()
	wb.AddTypedSheet("Sales", [][]any{
		{"Product", "Qty", "Price", "Total"},
		{"Go Toolkit", 10, 49.99, "=B2*C2"},
		{"Cloud Pro", 5, 99.00, "=B3*C3"},
	})
	wb.SetColumnWidths("Sales", []float64{25, 10, 14, 14})

	data, err := wb.Bytes()
	if err != nil {
		t.Fatalf("XLSX Bytes failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("XLSX is not a valid ZIP archive: %v", err)
	}
	seen := map[string]bool{}
	for _, f := range zr.File {
		seen[f.Name] = true
	}
	for _, required := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/styles.xml", "xl/worksheets/sheet1.xml"} {
		if !seen[required] {
			t.Fatalf("missing required XLSX entry %q", required)
		}
	}
}

func TestNativeWordDocxGeneration(t *testing.T) {
	doc := docx.NewDocument().
		SetMetadata("Architecture Spec", "Amarnath").
		AddHeading(1, "Go Production Toolkit").
		AddParagraph("Zero-dependency native Word document generation.").
		AddBullet("Fast pure-Go rendering").
		AddBullet("No Chromium or Cgo required").
		AddDivider().
		AddTable([]string{"Feature", "Status"}, [][]string{
			{"PDF 1.7", "Ready"},
			{"XLSX", "Ready"},
			{"DOCX", "Ready"},
		}).
		AddPageBreak().
		AddStyledParagraph("Page 2 Footer Note", docx.ParagraphStyle{Italic: true, ColorHex: "64748B", Align: docx.AlignCenter})

	data, err := doc.Bytes()
	if err != nil {
		t.Fatalf("DOCX Bytes failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("DOCX is not a valid ZIP archive: %v", err)
	}
	seen := map[string]bool{}
	for _, f := range zr.File {
		seen[f.Name] = true
	}
	for _, required := range []string{"[Content_Types].xml", "_rels/.rels", "docProps/core.xml", "word/document.xml"} {
		if !seen[required] {
			t.Fatalf("missing required DOCX entry %q", required)
		}
	}
}

func TestImageCanvasCharts(t *testing.T) {
	canvas := docx.NewCanvas(400, 300)
	canvas.DrawBarChartLabeled("SALES", []string{"Q1", "Q2", "Q3", "Q4"}, []float64{10, 50, 80, 40}, []color.Color{
		color.RGBA{R: 255, G: 0, B: 0, A: 255},
	})
	canvas.DrawProgressBar(24, 280, 200, 10, 72.5, color.RGBA{R: 226, G: 232, B: 240, A: 255}, color.RGBA{R: 16, G: 185, B: 129, A: 255})

	if pngBytes, err := canvas.PNGBytes(); err != nil || len(pngBytes) == 0 {
		t.Fatalf("failed PNG generation: %v", err)
	}
	if jpgBytes, err := canvas.JPEGBytes(85); err != nil || len(jpgBytes) == 0 {
		t.Fatalf("failed JPEG generation: %v", err)
	}

	lineCanvas := docx.NewCanvas(400, 250)
	lineCanvas.DrawLineChart("GROWTH", []float64{5, 18, 12, 34, 52, 68}, color.RGBA{R: 37, G: 99, B: 235, A: 255})
	if pngBytes, err := lineCanvas.PNGBytes(); err != nil || len(pngBytes) == 0 {
		t.Fatalf("failed line chart PNG generation: %v", err)
	}
}

func TestInvoiceBuilder(t *testing.T) {
	inv := docx.InvoiceData{
		CompanyName:     "StudySilo Tech Inc.",
		CompanyAddress:  "123 Tech Park, Bangalore",
		CompanyGSTIN:    "29ABCDE1234F1Z5",
		CustomerName:    "Rahul Kumar",
		CustomerAddress: "45 MG Road, Pune",
		InvoiceNumber:   "INV-2026-001",
		Date:            time.Now(),
		DueDate:         time.Now().AddDate(0, 0, 15),
		Status:          "PAID",
		DiscountPercent: 5.0,
		CGSTPercent:     9.0,
		SGSTPercent:     9.0,
		ShippingFee:     250,
		Currency:        "₹",
		PaymentTerms:    "Net 15 Days via UPI / Bank Transfer",
		Notes:           "Thank you for your business!",
		Items: []docx.InvoiceItem{
			{Description: "Go Architecture Consulting", Quantity: 10, UnitPrice: 1500},
			{Description: "API Integration", Quantity: 1, UnitPrice: 5000},
		},
	}

	pdfBytes := docx.GenerateInvoicePDF(inv)
	verifyPDFXRef(t, pdfBytes)

	csvBytes := docx.GenerateInvoiceCSV(inv)
	if len(csvBytes) == 0 {
		t.Fatalf("invoice CSV failed")
	}

	xlsxBytes, err := docx.GenerateInvoiceXLSX(inv)
	if err != nil || len(xlsxBytes) == 0 {
		t.Fatalf("invoice XLSX failed: %v", err)
	}
}

func BenchmarkInvoicePDF(b *testing.B) {
	inv := docx.InvoiceData{
		CompanyName:    "StudySilo Tech Inc.",
		CompanyAddress: "123 Tech Park, Bangalore",
		CustomerName:   "Rahul Kumar",
		InvoiceNumber:  "INV-2026-BENCH",
		Status:         "PAID",
		TaxPercent:     18.0,
		Currency:       "₹",
		Items: []docx.InvoiceItem{
			{Description: "Consulting", Quantity: 10, UnitPrice: 1500},
			{Description: "Support", Quantity: 1, UnitPrice: 5000},
		},
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = docx.GenerateInvoicePDF(inv)
	}
}

func BenchmarkCSVWriteRows(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := docx.NewCSV(true)
		_ = c.WriteHeader("ID", "Name", "Score", "Active")
		for r := 0; r < 200; r++ {
			_ = c.WriteRow(r, "Amarnath", 98.5, true)
		}
		_ = c.Bytes()
	}
}

func BenchmarkXLSXGeneration(b *testing.B) {
	rows := make([][]any, 101)
	rows[0] = []any{"ID", "Name", "Amount", "Tax"}
	for i := 1; i <= 100; i++ {
		rows[i] = []any{i, "Item", 199.99, fmt.Sprintf("=C%d*0.18", i+1)}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		wb := docx.NewXLSX()
		wb.AddTypedSheet("Report", rows)
		_, _ = wb.Bytes()
	}
}
