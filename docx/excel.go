package docx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type excelSheet struct {
	name string
	rows [][]string
}

// Excel generates multi-worksheet XML Spreadsheet 2003 (.xml / .xls) files compatible with
// Microsoft Excel and LibreOffice, preserving sheet insertion order and auto-typing numbers.
type Excel struct {
	sheets []excelSheet
	index  map[string]int
}

// NewExcel creates a new XML Spreadsheet builder.
func NewExcel() *Excel {
	return &Excel{
		index: make(map[string]int),
	}
}

// AddSheet adds or replaces a worksheet with the given rows while preserving insertion order.
func (e *Excel) AddSheet(name string, rows [][]string) {
	safeName := sanitizeSheetName(name)
	if idx, exists := e.index[safeName]; exists {
		e.sheets[idx].rows = rows
		return
	}
	e.index[safeName] = len(e.sheets)
	e.sheets = append(e.sheets, excelSheet{name: safeName, rows: rows})
}

// SheetCount returns the number of worksheets in the workbook.
func (e *Excel) SheetCount() int {
	return len(e.sheets)
}

// Bytes compiles and returns XML Spreadsheet 2003 bytes (.xls / .xml).
func (e *Excel) Bytes() []byte {
	var buf bytes.Buffer
	_, _ = e.WriteTo(&buf)
	return buf.Bytes()
}

// WriteTo streams the compiled XML Spreadsheet directly to w. Implements io.WriterTo.
func (e *Excel) WriteTo(w io.Writer) (int64, error) {
	var buf bytes.Buffer
	buf.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	buf.WriteString("<?mso-application progid=\"Excel.Sheet\"?>\n")
	buf.WriteString("<Workbook xmlns=\"urn:schemas-microsoft-com:office:spreadsheet\"\n")
	buf.WriteString(" xmlns:o=\"urn:schemas-microsoft-com:office:office\"\n")
	buf.WriteString(" xmlns:x=\"urn:schemas-microsoft-com:office:excel\"\n")
	buf.WriteString(" xmlns:ss=\"urn:schemas-microsoft-com:office:spreadsheet\">\n")

	// Built-in styles: Default, Header, Zebra, Number
	buf.WriteString(" <Styles>\n")
	buf.WriteString("  <Style ss:ID=\"Default\" ss:Name=\"Normal\">\n")
	buf.WriteString("   <Font ss:FontName=\"Calibri\" ss:Size=\"11\" ss:Color=\"#0F172A\"/>\n")
	buf.WriteString("  </Style>\n")
	buf.WriteString("  <Style ss:ID=\"Header\">\n")
	buf.WriteString("   <Font ss:FontName=\"Calibri\" ss:Size=\"11\" ss:Bold=\"1\" ss:Color=\"#FFFFFF\"/>\n")
	buf.WriteString("   <Interior ss:Color=\"#2563EB\" ss:Pattern=\"Solid\"/>\n")
	buf.WriteString("  </Style>\n")
	buf.WriteString("  <Style ss:ID=\"Zebra\">\n")
	buf.WriteString("   <Font ss:FontName=\"Calibri\" ss:Size=\"11\" ss:Color=\"#0F172A\"/>\n")
	buf.WriteString("   <Interior ss:Color=\"#F1F5F9\" ss:Pattern=\"Solid\"/>\n")
	buf.WriteString("  </Style>\n")
	buf.WriteString(" </Styles>\n")

	for _, sheet := range e.sheets {
		fmt.Fprintf(&buf, " <Worksheet ss:Name=\"%s\">\n", xmlEscape(sheet.name))
		buf.WriteString("  <Table>\n")
		for rowIndex, row := range sheet.rows {
			buf.WriteString("   <Row>\n")
			isHeader := rowIndex == 0
			isZebra := !isHeader && rowIndex%2 == 0
			for _, cell := range row {
				styleAttr := ""
				if isHeader {
					styleAttr = " ss:StyleID=\"Header\""
				} else if isZebra {
					styleAttr = " ss:StyleID=\"Zebra\""
				}

				cellType := "String"
				if !isHeader && isPlainNumber(cell) {
					cellType = "Number"
				}
				fmt.Fprintf(&buf, "    <Cell%s><Data ss:Type=\"%s\">%s</Data></Cell>\n",
					styleAttr, cellType, xmlEscape(cell))
			}
			buf.WriteString("   </Row>\n")
		}
		buf.WriteString("  </Table>\n")
		buf.WriteString(" </Worksheet>\n")
	}

	buf.WriteString("</Workbook>\n")
	n, err := w.Write(buf.Bytes())
	return int64(n), err
}

// SaveToFile writes the compiled XML Spreadsheet directly to disk.
func (e *Excel) SaveToFile(path string) error {
	return os.WriteFile(path, e.Bytes(), 0o644)
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

// sanitizeSheetName enforces Excel worksheet naming rules (max 31 chars, no forbidden chars).
func sanitizeSheetName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Sheet1"
	}
	replacer := strings.NewReplacer(
		"\\", "_", "/", "_", "?", "_", "*", "_", "[", "_", "]", "_", ":", "_",
	)
	name = replacer.Replace(name)
	runes := []rune(name)
	if len(runes) > 31 {
		name = string(runes[:31])
	}
	return name
}

// isPlainNumber checks whether s can be safely typed as a numeric Excel cell.
func isPlainNumber(s string) bool {
	if s == "" || strings.HasPrefix(s, "0") && len(s) > 1 && s[1] != '.' {
		return false // preserve leading-zero IDs like "00123"
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}
