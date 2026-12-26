package docx

import (
	"bytes"
	"encoding/xml"
	"fmt"
)

// Excel generates multi-worksheet XML spreadsheets (.xml / .xls) compatible with Microsoft Excel and LibreOffice.
type Excel struct {
	buf        bytes.Buffer
	worksheets map[string][][]string
}

// NewExcel creates a new XML Spreadsheet builder.
func NewExcel() *Excel {
	return &Excel{
		worksheets: make(map[string][][]string),
	}
}

// AddSheet adds or updates a worksheet with rows data.
func (e *Excel) AddSheet(name string, rows [][]string) {
	if name == "" {
		name = "Sheet1"
	}
	e.worksheets[name] = rows
}

// Bytes compiles and returns XML Spreadsheet 2003 bytes (.xls / .xml).
func (e *Excel) Bytes() []byte {
	var buf bytes.Buffer
	buf.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	buf.WriteString("<?mso-application progid=\"Excel.Sheet\"?>\n")
	buf.WriteString("<Workbook xmlns=\"urn:schemas-microsoft-com:office:spreadsheet\"\n")
	buf.WriteString(" xmlns:o=\"urn:schemas-microsoft-com:office:office\"\n")
	buf.WriteString(" xmlns:x=\"urn:schemas-microsoft-com:office:excel\"\n")
	buf.WriteString(" xmlns:ss=\"urn:schemas-microsoft-com:office:spreadsheet\">\n")

	// Default Styles
	buf.WriteString(" <Styles>\n")
	buf.WriteString("  <Style ss:ID=\"Default\" ss:Name=\"Normal\">\n")
	buf.WriteString("   <Font ss:FontName=\"Calibri\" ss:Size=\"11\" ss:Color=\"#000000\"/>\n")
	buf.WriteString("  </Style>\n")
	buf.WriteString("  <Style ss:ID=\"Header\">\n")
	buf.WriteString("   <Font ss:FontName=\"Calibri\" ss:Size=\"11\" ss:Bold=\"1\" ss:Color=\"#FFFFFF\"/>\n")
	buf.WriteString("   <Interior ss:Color=\"#2563EB\" ss:Pattern=\"Solid\"/>\n")
	buf.WriteString("  </Style>\n")
	buf.WriteString(" </Styles>\n")

	for sheetName, rows := range e.worksheets {
		fmt.Fprintf(&buf, " <Worksheet ss:Name=\"%s\">\n", xmlEscape(sheetName))
		buf.WriteString("  <Table>\n")
		for rowIndex, row := range rows {
			buf.WriteString("   <Row>\n")
			isHeader := rowIndex == 0
			for _, cell := range row {
				styleAttr := ""
				if isHeader {
					styleAttr = " ss:StyleID=\"Header\""
				}
				fmt.Fprintf(&buf, "    <Cell%s><Data ss:Type=\"String\">%s</Data></Cell>\n", styleAttr, xmlEscape(cell))
			}
			buf.WriteString("   </Row>\n")
		}
		buf.WriteString("  </Table>\n")
		buf.WriteString(" </Worksheet>\n")
	}

	buf.WriteString("</Workbook>\n")
	return buf.Bytes()
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}
