# `docx` — Universal Document, Bill, PDF, CSV & Chart Generator

A zero-dependency universal document generation engine for Go featuring **native vector PDF 1.7 rendering**, **Excel-compatible XML spreadsheets**, **UTF-8 BOM CSV/TSVs**, **pure-Go PNG bar chart rendering**, and **high-level Bill/Invoice builders** (`github.com/amarnathdbg101-coder/gox/docx`).

---

## 🚀 Complete Feature & Method Reference

### 1. High-Level Bill / Invoice Generator (`GenerateInvoicePDF`, `GenerateInvoiceCSV`)
```go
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

// Generate Invoice as vector PDF file bytes
pdfBytes := docx.GenerateInvoicePDF(inv)

// Export Invoice line items as Excel-ready CSV file bytes
csvBytes := docx.GenerateInvoiceCSV(inv)
```

### 2. Native Vector PDF 1.7 Engine (`NewPDF`, `DrawText`, `DrawTable`)
```go
// Pure Go vector PDF engine (0 Chromium / 0 Cgo bindings)
pdf := docx.NewPDF()
pdf.SetFontSize(16)
pdf.DrawText(50, 50, "Sales & Operations Report")

pdf.SetFontSize(10)
pdf.DrawLine(50, 65, 550, 65)

// Draw vector tables
headers := []string{"Product", "Units Sold", "Revenue"}
rows := [][]string{
	{"Go Toolkit", "1,250", "$12,500"},
	{"Cloud Sub", "850", "$8,500"},
}
pdf.DrawTable(50, 80, headers, rows, []float64{200, 100, 150})

pdfBytes := pdf.Bytes()
```

### 3. Native CSV & Excel XML Spreadsheet Generator (`NewCSV`, `NewExcel`)
```go
// 1. CSV Generator with UTF-8 BOM for Microsoft Excel compatibility
csvGen := docx.NewCSV(true)
_ = csvGen.WriteHeader("ID", "Name", "Email")
_ = csvGen.WriteRow("1", "Amarnath", "amarnath@gmail.com")
csvBytes := csvGen.Bytes()

// 2. Multi-Worksheet XML Spreadsheet (.xml / .xls) for Excel & LibreOffice
excel := docx.NewExcel()
excel.AddSheet("Q1 Sales", [][]string{
	{"Quarter", "Revenue"},
	{"Q1 2026", "$45,000"},
})
excelBytes := excel.Bytes()
```

### 4. Pure-Go PNG Bar Chart & Image Canvas (`NewCanvas`, `DrawBarChart`)
```go
// Pure Go image canvas & PNG bar chart generator (0 Cgo dependencies)
canvas := docx.NewCanvas(500, 300)
canvas.DrawBarChart("Monthly Revenue", []float64{12000, 25000, 48000, 32000}, nil)

pngBytes, err := canvas.PNGBytes()
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `docx.GenerateInvoicePDF(data)` | High-level invoice / bill vector PDF file generator |
| `docx.GenerateInvoiceCSV(data)` | High-level invoice / bill CSV file generator |
| `docx.NewPDF()` | Constructs a new native PDF 1.7 document builder |
| `PDF.DrawText(x, y, text)` | Renders text string at coordinate `(x, y)` |
| `PDF.DrawLine(x1, y1, x2, y2)` | Draws vector line from `(x1, y1)` to `(x2, y2)` |
| `PDF.DrawRect(x, y, w, h, fill)` | Draws rectangle with width `w` and height `h` |
| `PDF.DrawTable(x, y, headers, rows, widths)` | Renders formatted vector data table |
| `PDF.Bytes()` | Compiles and returns PDF 1.7 binary bytes |
| `docx.NewCSV(enableBOM...)` | Constructs a CSV builder with optional UTF-8 BOM header |
| `docx.NewTSV()` | Constructs a Tab-Separated Values (TSV) builder |
| `CSV.WriteRow(values...)` | Appends a row of values to the CSV |
| `CSV.StreamTo(w, headers, rows)` | Streams CSV records directly to an `io.Writer` (e.g. `http.ResponseWriter`) |
| `docx.NewExcel()` | Constructs a multi-worksheet XML Spreadsheet (.xls/.xml) builder |
| `Excel.AddSheet(name, rows)` | Adds a styled worksheet with header formatting |
| `docx.NewCanvas(w, h)` | Constructs a pure Go image canvas |
| `Canvas.DrawBarChart(title, values, colors)` | Renders a vector bar chart onto the canvas |
| `Canvas.PNGBytes()` | Encodes image canvas into PNG format bytes |
