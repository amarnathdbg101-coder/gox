package docx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type xlsxSheet struct {
	name        string
	rows        [][]any
	colWidths   []float64
	freezeFirst bool
}

// XLSX generates genuine Microsoft Excel Office Open XML (.xlsx) workbooks with zero external
// dependencies (pure Go stdlib archive/zip). Supports multiple ordered sheets, auto-typed numbers,
// booleans, formulas (prefix "="), bold styled headers, zebra striping, column widths, and frozen header row.
type XLSX struct {
	sheets []xlsxSheet
	index  map[string]int
}

// NewXLSX creates a new native .xlsx workbook builder.
func NewXLSX() *XLSX {
	return &XLSX{
		index: make(map[string]int),
	}
}

// AddSheet adds or replaces a worksheet using string rows.
func (x *XLSX) AddSheet(name string, rows [][]string) {
	anyRows := make([][]any, len(rows))
	for i, r := range rows {
		ar := make([]any, len(r))
		for j, v := range r {
			ar[j] = v
		}
		anyRows[i] = ar
	}
	x.AddTypedSheet(name, anyRows)
}

// AddTypedSheet adds or replaces a worksheet preserving Go types (int, float64, bool, string).
// Strings starting with "=" are written as native Excel formulas.
func (x *XLSX) AddTypedSheet(name string, rows [][]any) {
	safeName := sanitizeSheetName(name)
	if idx, exists := x.index[safeName]; exists {
		x.sheets[idx].rows = rows
		return
	}
	x.index[safeName] = len(x.sheets)
	x.sheets = append(x.sheets, xlsxSheet{
		name:        safeName,
		rows:        rows,
		freezeFirst: true,
	})
}

// SetColumnWidths sets explicit Excel column widths for the named sheet.
func (x *XLSX) SetColumnWidths(sheetName string, widths []float64) {
	safeName := sanitizeSheetName(sheetName)
	if idx, exists := x.index[safeName]; exists {
		x.sheets[idx].colWidths = widths
	}
}

// SetFreezeHeader enables or disables freezing row 1 for the named sheet.
func (x *XLSX) SetFreezeHeader(sheetName string, freeze bool) {
	safeName := sanitizeSheetName(sheetName)
	if idx, exists := x.index[safeName]; exists {
		x.sheets[idx].freezeFirst = freeze
	}
}

// SheetCount returns the total number of worksheets in the workbook.
func (x *XLSX) SheetCount() int {
	return len(x.sheets)
}

// Bytes compiles and returns genuine .xlsx ZIP archive bytes.
func (x *XLSX) Bytes() ([]byte, error) {
	var buf bytes.Buffer
	if _, err := x.WriteTo(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteTo streams the compiled .xlsx workbook directly to w. Implements io.WriterTo.
func (x *XLSX) WriteTo(w io.Writer) (int64, error) {
	if len(x.sheets) == 0 {
		x.AddSheet("Sheet1", nil)
	}

	var out bytes.Buffer
	zw := zip.NewWriter(&out)

	writeFile := func(name, content string) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write([]byte(content))
		return err
	}

	// 1. [Content_Types].xml
	var ct strings.Builder
	ct.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	ct.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	ct.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	ct.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	ct.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	ct.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	for i := range x.sheets {
		fmt.Fprintf(&ct, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i+1)
	}
	ct.WriteString(`</Types>`)
	if err := writeFile("[Content_Types].xml", ct.String()); err != nil {
		return 0, err
	}

	// 2. _rels/.rels
	if err := writeFile("_rels/.rels",
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>`+
			`</Relationships>`); err != nil {
		return 0, err
	}

	// 3. xl/_rels/workbook.xml.rels
	var rels strings.Builder
	rels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	rels.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := range x.sheets {
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
	}
	fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, len(x.sheets)+1)
	rels.WriteString(`</Relationships>`)
	if err := writeFile("xl/_rels/workbook.xml.rels", rels.String()); err != nil {
		return 0, err
	}

	// 4. xl/workbook.xml
	var wb strings.Builder
	wb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	wb.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	for i, s := range x.sheets {
		fmt.Fprintf(&wb, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEscape(s.name), i+1, i+1)
	}
	wb.WriteString(`</sheets></workbook>`)
	if err := writeFile("xl/workbook.xml", wb.String()); err != nil {
		return 0, err
	}

	// 5. xl/styles.xml (0: default, 1: header blue bold, 2: zebra gray)
	const stylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<fonts count="2">` +
		`<font><sz val="11"/><color rgb="FF0F172A"/><name val="Calibri"/></font>` +
		`<font><b/><sz val="11"/><color rgb="FFFFFFFF"/><name val="Calibri"/></font>` +
		`</fonts>` +
		`<fills count="4">` +
		`<fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="gray125"/></fill>` +
		`<fill><patternFill patternType="solid"><fgColor rgb="FF2563EB"/><bgColor indexed="64"/></patternFill></fill>` +
		`<fill><patternFill patternType="solid"><fgColor rgb="FFF1F5F9"/><bgColor indexed="64"/></patternFill></fill>` +
		`</fills>` +
		`<borders count="2">` +
		`<border><left/><right/><top/><bottom/><diagonal/></border>` +
		`<border><left style="thin"><color rgb="FFE2E8F0"/></left><right style="thin"><color rgb="FFE2E8F0"/></right><top style="thin"><color rgb="FFE2E8F0"/></top><bottom style="thin"><color rgb="FFE2E8F0"/></bottom><diagonal/></border>` +
		`</borders>` +
		`<cellXfs count="3">` +
		`<xf numFmtId="0" fontId="0" fillId="0" borderId="1" applyBorder="1"/>` +
		`<xf numFmtId="0" fontId="1" fillId="2" borderId="1" applyFont="1" applyFill="1" applyBorder="1"/>` +
		`<xf numFmtId="0" fontId="0" fillId="3" borderId="1" applyFill="1" applyBorder="1"/>` +
		`</cellXfs>` +
		`</styleSheet>`
	if err := writeFile("xl/styles.xml", stylesXML); err != nil {
		return 0, err
	}

	// 6. xl/worksheets/sheetN.xml (inline strings avoid sharedStrings table overhead & are super fast!)
	for i, s := range x.sheets {
		wsXML := buildXLSXWorksheet(s)
		if err := writeFile(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), wsXML); err != nil {
			return 0, err
		}
	}

	if err := zw.Close(); err != nil {
		return 0, err
	}

	n, err := w.Write(out.Bytes())
	return int64(n), err
}

// SaveToFile writes the compiled .xlsx file directly to disk.
func (x *XLSX) SaveToFile(path string) error {
	data, err := x.Bytes()
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func buildXLSXWorksheet(s xlsxSheet) string {
	var b strings.Builder
	b.Grow(len(s.rows)*128 + 512)
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)

	if s.freezeFirst {
		b.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	}

	if len(s.colWidths) > 0 {
		b.WriteString(`<cols>`)
		for i, w := range s.colWidths {
			if w > 0 {
				fmt.Fprintf(&b, `<col min="%d" max="%d" width="%.2f" customWidth="1"/>`, i+1, i+1, w)
			}
		}
		b.WriteString(`</cols>`)
	}

	b.WriteString(`<sheetData>`)
	for rIdx, row := range s.rows {
		rowNum := rIdx + 1
		isHeader := rIdx == 0
		styleID := 0
		if isHeader {
			styleID = 1
		} else if rIdx%2 == 0 {
			styleID = 2
		}

		fmt.Fprintf(&b, `<row r="%d">`, rowNum)
		for cIdx, cell := range row {
			ref := excelColName(cIdx) + strconv.Itoa(rowNum)
			writeXLSXCell(&b, ref, styleID, cell, isHeader)
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return b.String()
}

func writeXLSXCell(b *strings.Builder, ref string, styleID int, v any, isHeader bool) {
	switch val := v.(type) {
	case nil:
		fmt.Fprintf(b, `<c r="%s" s="%d"/>`, ref, styleID)
	case int:
		fmt.Fprintf(b, `<c r="%s" s="%d"><v>%d</v></c>`, ref, styleID, val)
	case int64:
		fmt.Fprintf(b, `<c r="%s" s="%d"><v>%d</v></c>`, ref, styleID, val)
	case int32:
		fmt.Fprintf(b, `<c r="%s" s="%d"><v>%d</v></c>`, ref, styleID, val)
	case uint:
		fmt.Fprintf(b, `<c r="%s" s="%d"><v>%d</v></c>`, ref, styleID, val)
	case uint64:
		fmt.Fprintf(b, `<c r="%s" s="%d"><v>%d</v></c>`, ref, styleID, val)
	case float64:
		fmt.Fprintf(b, `<c r="%s" s="%d"><v>%s</v></c>`, ref, styleID, strconv.FormatFloat(val, 'f', -1, 64))
	case float32:
		fmt.Fprintf(b, `<c r="%s" s="%d"><v>%s</v></c>`, ref, styleID, strconv.FormatFloat(float64(val), 'f', -1, 32))
	case bool:
		bv := "0"
		if val {
			bv = "1"
		}
		fmt.Fprintf(b, `<c r="%s" s="%d" t="b"><v>%s</v></c>`, ref, styleID, bv)
	case string:
		if !isHeader && len(val) > 1 && val[0] == '=' {
			fmt.Fprintf(b, `<c r="%s" s="%d"><f>%s</f></c>`, ref, styleID, xmlEscape(val[1:]))
		} else if !isHeader && isPlainNumber(val) {
			fmt.Fprintf(b, `<c r="%s" s="%d"><v>%s</v></c>`, ref, styleID, val)
		} else {
			fmt.Fprintf(b, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`,
				ref, styleID, xmlEscape(val))
		}
	default:
		s := formatCSVCell(v)
		fmt.Fprintf(b, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`,
			ref, styleID, xmlEscape(s))
	}
}

// excelColName converts a 0-based column index to Excel letters (0->A, 25->Z, 26->AA).
func excelColName(index int) string {
	var buf [8]byte
	pos := len(buf)
	n := index
	for {
		pos--
		buf[pos] = byte('A' + (n % 26))
		n = n/26 - 1
		if n < 0 {
			break
		}
	}
	return string(buf[pos:])
}
