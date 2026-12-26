package docx

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
)

// CSV generates formatted CSV or TSV spreadsheet data with optional UTF-8 BOM for Excel compatibility.
type CSV struct {
	buf       bytes.Buffer
	writer    *csv.Writer
	enableBOM bool
}

// NewCSV creates a new CSV builder (with optional UTF-8 BOM header for Excel).
func NewCSV(enableBOM ...bool) *CSV {
	c := &CSV{}
	if len(enableBOM) > 0 && enableBOM[0] {
		c.enableBOM = true
		c.buf.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM
	}
	c.writer = csv.NewWriter(&c.buf)
	return c
}

// NewTSV creates a Tab-Separated Values builder.
func NewTSV() *CSV {
	c := NewCSV()
	c.writer.Comma = '\t'
	return c
}

// WriteHeader writes table column headers.
func (c *CSV) WriteHeader(headers ...string) error {
	return c.writer.Write(headers)
}

// WriteRow writes a single row of data.
func (c *CSV) WriteRow(row ...any) error {
	record := make([]string, len(row))
	for i, v := range row {
		record[i] = fmt.Sprint(v)
	}
	return c.writer.Write(record)
}

// WriteRows writes multiple rows of data.
func (c *CSV) WriteRows(rows [][]any) error {
	for _, row := range rows {
		if err := c.WriteRow(row...); err != nil {
			return err
		}
	}
	return nil
}

// Flush flushes buffered CSV data.
func (c *CSV) Flush() {
	c.writer.Flush()
}

// Bytes returns compiled CSV file bytes.
func (c *CSV) Bytes() []byte {
	c.writer.Flush()
	return c.buf.Bytes()
}

// StreamTo writes CSV records directly to an io.Writer (e.g. http.ResponseWriter).
func (c *CSV) StreamTo(w io.Writer, headers []string, rows [][]any) error {
	cw := csv.NewWriter(w)
	if c.enableBOM {
		_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	}
	if len(headers) > 0 {
		if err := cw.Write(headers); err != nil {
			return err
		}
	}
	for _, row := range rows {
		record := make([]string, len(row))
		for i, v := range row {
			record[i] = fmt.Sprint(v)
		}
		if err := cw.Write(record); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
