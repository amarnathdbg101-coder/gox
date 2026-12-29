package docx

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"
)

// CSV generates high-throughput CSV or TSV spreadsheet data with optional UTF-8 BOM
// and OWASP CWE-1236 CSV formula-injection protection.
type CSV struct {
	buf              bytes.Buffer
	writer           *csv.Writer
	enableBOM        bool
	protectFormulas  bool
	recordScratch    []string
}

// NewCSV creates a new CSV builder (with optional UTF-8 BOM header for Microsoft Excel).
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

// SetDelimiter changes the field delimiter (e.g. ';', '|', '\t').
func (c *CSV) SetDelimiter(delim rune) *CSV {
	c.writer.Comma = delim
	return c
}

// SetFormulaProtection enables or disables OWASP CSV formula injection neutralization.
// When enabled, cells starting with '=', '+', '-', '@', '\t', or '\r' are prefixed with a single quote.
func (c *CSV) SetFormulaProtection(enabled bool) *CSV {
	c.protectFormulas = enabled
	return c
}

// WriteHeader writes table column headers.
func (c *CSV) WriteHeader(headers ...string) error {
	if !c.protectFormulas {
		return c.writer.Write(headers)
	}
	rec := c.growScratch(len(headers))
	for i, h := range headers {
		rec[i] = sanitizeCSVFormula(h)
	}
	return c.writer.Write(rec)
}

// WriteRow writes a single row of data using a fast type switch (minimal allocations).
func (c *CSV) WriteRow(row ...any) error {
	rec := c.growScratch(len(row))
	for i, v := range row {
		s := formatCSVCell(v)
		if c.protectFormulas {
			s = sanitizeCSVFormula(s)
		}
		rec[i] = s
	}
	return c.writer.Write(rec)
}

// WriteStringRow writes a pre-formatted slice of strings with zero interface boxing overhead.
func (c *CSV) WriteStringRow(row []string) error {
	if !c.protectFormulas {
		return c.writer.Write(row)
	}
	rec := c.growScratch(len(row))
	for i, s := range row {
		rec[i] = sanitizeCSVFormula(s)
	}
	return c.writer.Write(rec)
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

// Error reports any error encountered during buffered CSV writing.
func (c *CSV) Error() error {
	return c.writer.Error()
}

// Bytes returns compiled CSV file bytes.
func (c *CSV) Bytes() []byte {
	c.writer.Flush()
	return c.buf.Bytes()
}

// WriteTo writes the compiled CSV buffer directly to w. Implements io.WriterTo.
func (c *CSV) WriteTo(w io.Writer) (int64, error) {
	c.writer.Flush()
	if err := c.writer.Error(); err != nil {
		return 0, err
	}
	n, err := w.Write(c.buf.Bytes())
	return int64(n), err
}

// SaveToFile writes the compiled CSV file directly to disk.
func (c *CSV) SaveToFile(path string) error {
	c.writer.Flush()
	if err := c.writer.Error(); err != nil {
		return err
	}
	return os.WriteFile(path, c.buf.Bytes(), 0o644)
}

// StreamTo writes CSV records directly to an io.Writer (e.g. http.ResponseWriter).
func (c *CSV) StreamTo(w io.Writer, headers []string, rows [][]any) error {
	idx := 0
	return c.StreamFunc(w, headers, func() ([]any, bool) {
		if idx >= len(rows) {
			return nil, false
		}
		r := rows[idx]
		idx++
		return r, true
	})
}

// StreamFunc streams rows lazily from a generator callback with O(1) memory usage.
// Ideal for exporting millions of PostgreSQL rows over HTTP without loading all rows into RAM.
func (c *CSV) StreamFunc(w io.Writer, headers []string, next func() ([]any, bool)) error {
	cw := csv.NewWriter(w)
	cw.Comma = c.writer.Comma

	if c.enableBOM {
		if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
			return err
		}
	}
	if len(headers) > 0 {
		if c.protectFormulas {
			safeHeaders := make([]string, len(headers))
			for i, h := range headers {
				safeHeaders[i] = sanitizeCSVFormula(h)
			}
			if err := cw.Write(safeHeaders); err != nil {
				return err
			}
		} else if err := cw.Write(headers); err != nil {
			return err
		}
	}

	var scratch []string
	for {
		row, ok := next()
		if !ok {
			break
		}
		if cap(scratch) < len(row) {
			scratch = make([]string, len(row))
		} else {
			scratch = scratch[:len(row)]
		}
		for i, v := range row {
			s := formatCSVCell(v)
			if c.protectFormulas {
				s = sanitizeCSVFormula(s)
			}
			scratch[i] = s
		}
		if err := cw.Write(scratch); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func (c *CSV) growScratch(n int) []string {
	if cap(c.recordScratch) < n {
		c.recordScratch = make([]string, n)
	} else {
		c.recordScratch = c.recordScratch[:n]
	}
	return c.recordScratch
}

// formatCSVCell converts common Go types to strings quickly without reflection overhead.
func formatCSVCell(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case int32:
		return strconv.FormatInt(int64(val), 10)
	case uint:
		return strconv.FormatUint(uint64(val), 10)
	case uint64:
		return strconv.FormatUint(val, 10)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(val), 'f', -1, 32)
	case bool:
		return strconv.FormatBool(val)
	case time.Time:
		return val.Format(time.RFC3339)
	case []byte:
		return string(val)
	default:
		return fmt.Sprint(v)
	}
}

// sanitizeCSVFormula neutralizes dangerous formula prefixes per OWASP CWE-1236.
func sanitizeCSVFormula(s string) string {
	if len(s) == 0 {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		// Allow plain negative numbers like -42 or -3.14
		if s[0] == '-' {
			if _, err := strconv.ParseFloat(s, 64); err == nil {
				return s
			}
		}
		return "'" + s
	default:
		return s
	}
}
