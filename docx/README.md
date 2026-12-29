# `docx` — High-Performance Zero-Dependency Document Engine

A fast, zero-dependency Go document generation library using only the **Go standard library** (`archive/zip`, `compress/zlib`, `encoding/csv`, `encoding/xml`, `image/*`).

Supports:
- **Valid Native PDF 1.7** (fixed deterministic XRef table, `FlateDecode` compression, `sync.Pool` reuse, auto-paginating tables, word wrapping, badges, rounded rects, circles, embedded PNG/JPEG/Canvas charts, metadata)
- **Native Microsoft Word (`.docx`)** (headings, styled paragraphs, bullets, dividers, tables, page breaks)
- **Native Microsoft Excel (`.xlsx`)** (ordered multi-sheet workbooks, typed numbers/booleans, live Excel formulas, frozen header row, column widths, zebra styling)
- **Excel XML 2003 (`.xls`/`.xml`)** (ordered sheets, sanitized names, auto-typed numbers)
- **High-Throughput CSV / TSV** (fast zero-reflection type switch, UTF-8 BOM, OWASP CWE-1236 formula-injection protection, O(1) lazy `StreamFunc`)
- **Pure-Go Image Canvas & Charts** (bar chart with title/axes/labels, line chart, progress bar, Bresenham lines, circles, 3x5 bitmap font, PNG & JPEG export)
- **GST-Ready Invoice Builder** (PDF, CSV, and live-formula `.xlsx`)

---

## Quick Start Examples

### 1. Native PDF 1.7 (Compressed, Valid XRef, Auto-Paginating Table)
```go
pdf := docx.NewPDFWithOptions(docx.PDFOptions{
	PageSize: docx.PageSizeA4,
	Margin:   40,
	Compress: true,
	Metadata: docx.PDFMetadata{Title: "Monthly Report", Author: "Amarnath"},
})
pdf.SetFont(docx.FontHelveticaBold)
pdf.SetFontSize(18)
pdf.DrawText(40, 50, "Sales & Operations Report")
pdf.DrawBadge(470, 34, "VERIFIED", [3]int{220, 252, 231}, [3]int{22, 101, 52})

pdf.DrawTable(40, 80, []string{"Product", "Qty", "Revenue"}, [][]string{
	{"Go Toolkit", "1,250", "$12,500"},
	{"Cloud Sub", "850", "$8,500"},
}, []float64{250, 80, 150})

// Embed a pure-Go bar chart right into the PDF
chart := docx.NewCanvas(360, 180)
chart.DrawBarChartLabeled("QUARTERLY", []string{"Q1", "Q2", "Q3", "Q4"}, []float64{12, 28, 45, 38}, nil)
_ = pdf.DrawCanvas(chart, 40, 180, 360, 180)

pdf.DrawPageNumbers()
_ = pdf.SaveToFile("report.pdf")
```

### 2. Native Excel `.xlsx` (Real OOXML + Formulas)
```go
wb := docx.NewXLSX()
wb.AddTypedSheet("Sales", [][]any{
	{"Product", "Qty", "Unit Price", "Total"},
	{"Go Toolkit", 10, 49.99, "=B2*C2"},
	{"Cloud Pro", 5, 99.00, "=B3*C3"},
})
wb.SetColumnWidths("Sales", []float64{28, 10, 14, 14})
_ = wb.SaveToFile("sales.xlsx")
```

### 3. Native Word `.docx`
```go
doc := docx.NewDocument().
	SetMetadata("Project Spec", "Amarnath").
	AddHeading(1, "Go Architecture Guide").
	AddParagraph("Zero-dependency native Word document generation.").
	AddBullet("Fast pure-Go rendering").
	AddBullet("No Chromium or Cgo required").
	AddDivider().
	AddTable([]string{"Module", "Status"}, [][]string{
		{"PDF 1.7", "Production Ready"},
		{"XLSX", "Production Ready"},
		{"DOCX", "Production Ready"},
	})
_ = doc.SaveToFile("spec.docx")
```

### 4. High-Speed Safe CSV Streaming (OWASP CWE-1236)
```go
csvGen := docx.NewCSV(true).SetFormulaProtection(true)
_ = csvGen.StreamFunc(w, []string{"ID", "Name", "Amount"}, func() ([]any, bool) {
	// Fetch next row lazily from DB cursor — O(1) memory!
	return nextRow, hasMore
})
```

### 5. GST-Ready Invoice (PDF + CSV + Live-Formula XLSX)
```go
inv := docx.InvoiceData{
	CompanyName:    "StudySilo Tech Inc.",
	CompanyAddress: "123 Tech Park, Bangalore",
	CompanyGSTIN:   "29ABCDE1234F1Z5",
	CustomerName:   "Rahul Kumar",
	InvoiceNumber:  "INV-2026-001",
	Status:         "PAID",
	CGSTPercent:    9.0,
	SGSTPercent:    9.0,
	Currency:       "₹",
	Items: []docx.InvoiceItem{
		{Description: "Go Architecture Consulting", Quantity: 10, UnitPrice: 1500},
	},
}
pdfBytes := docx.GenerateInvoicePDF(inv)
csvBytes := docx.GenerateInvoiceCSV(inv)
xlsxBytes, _ := docx.GenerateInvoiceXLSX(inv)
```

---

## API Cheat Sheet

| Builder | Key Methods |
| :--- | :--- |
| `docx.NewPDF()` / `NewPDFWithOptions()` / `NewReceiptPDF()` | `AddPage`, `SetFont`, `SetFontSize`, `SetTextColor`, `SetFillColor`, `SetStrokeColor`, `SetLineWidth`, `SetLineDash`, `SetCompression`, `SetMetadata`, `DrawText`, `DrawTextAligned`, `DrawTextWrapped`, `DrawLine`, `DrawRect`, `DrawRoundedRect`, `DrawCircle`, `DrawBadge`, `DrawImageJPEG`, `DrawImagePNG`, `DrawImage`, `DrawCanvas`, `DrawTable`, `DrawTableStyled`, `DrawPageNumbers`, `WriteTo`, `Bytes`, `SaveToFile` |
| `docx.NewXLSX()` | `AddSheet`, `AddTypedSheet`, `SetColumnWidths`, `SetFreezeHeader`, `WriteTo`, `Bytes`, `SaveToFile` |
| `docx.NewDocument()` | `SetMetadata`, `AddHeading`, `AddParagraph`, `AddStyledParagraph`, `AddBullet`, `AddDivider`, `AddPageBreak`, `AddTable`, `WriteTo`, `Bytes`, `SaveToFile` |
| `docx.NewExcel()` | `AddSheet`, `SheetCount`, `WriteTo`, `Bytes`, `SaveToFile` |
| `docx.NewCSV(bom...)` / `NewTSV()` | `SetDelimiter`, `SetFormulaProtection`, `WriteHeader`, `WriteRow`, `WriteStringRow`, `WriteRows`, `StreamTo`, `StreamFunc`, `WriteTo`, `Bytes`, `SaveToFile` |
| `docx.NewCanvas(w, h, bg...)` | `DrawRect`, `DrawLine`, `DrawCircle`, `DrawProgressBar`, `DrawText`, `DrawBarChart`, `DrawBarChartLabeled`, `DrawLineChart`, `PNGBytes`, `JPEGBytes`, `SavePNG`, `Image` |
| Invoice Helpers | `GenerateInvoicePDF`, `GenerateInvoiceCSV`, `GenerateInvoiceXLSX` |
