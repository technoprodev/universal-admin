package store

import (
	"archive/zip"
	"bufio"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Sheet is where a download's rows go: CSV text, or an Excel workbook. The
// first row is the header. Nothing is written until the first row, so an
// error before it can still be answered as JSON.
type Sheet interface {
	Row(cells []any) error
	Close() error
}

// Values a row may hold: nil, string, bool, int64, float64, json.Number (a
// decimal kept exact), or JSON (map, slice) which both write as JSON text.

// NewCSV writes rows as CSV.
func NewCSV(w io.Writer) Sheet { return &csvSheet{w: csv.NewWriter(w)} }

type csvSheet struct{ w *csv.Writer }

func (c *csvSheet) Row(cells []any) error {
	line := make([]string, len(cells))
	for i, v := range cells {
		line[i] = cellText(v)
	}
	return c.w.Write(line)
}

func (c *csvSheet) Close() error {
	c.w.Flush()
	return c.w.Error()
}

// cellText is a value as text: empty for no value, JSON as JSON.
func cellText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		return string(b)
	}
	return fmt.Sprint(v)
}

// NewXLSX writes rows as an Excel workbook of one sheet, named name: numbers
// as numbers, yes/no as TRUE/FALSE, the rest as text; the header row bold
// and kept in view while scrolling.
func NewXLSX(w io.Writer, name string) Sheet { return &xlsxSheet{out: w, name: sheetName(name)} }

type xlsxSheet struct {
	out   io.Writer
	name  string
	zip   *zip.Writer
	sheet *bufio.Writer
	rows  int
	full  bool // Excel's last row is taken by the note that says so
}

// Excel's limits: 31 characters for a sheet's name, without []:*?/\,
// 32,767 characters in a cell, and 1,048,576 rows in a sheet. A workbook
// with more rows won't open, so the sheet stops one short and its last row
// says where it stopped.
const xlsxCellMax = 32767

var xlsxRowMax = 1048576 // a var only so a test can lower it

func sheetName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return '_'
		}
		return r
	}, s)
	if s == "" {
		s = "Sheet1"
	}
	for utf8.RuneCountInString(s) > 31 {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

func (x *xlsxSheet) start() error {
	x.zip = zip.NewWriter(x.out)
	files := []struct{ name, body string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="` + xmlText(x.name) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`},
		// Style 1 is bold, for the header.
		{"xl/styles.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs></styleSheet>`},
	}
	for _, f := range files {
		fw, err := x.zip.Create(f.name)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(fw, f.body); err != nil {
			return err
		}
	}
	fw, err := x.zip.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return err
	}
	x.sheet = bufio.NewWriter(fw)
	_, err = x.sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><sheetData>`)
	return err
}

func (x *xlsxSheet) Row(cells []any) error {
	if x.zip == nil {
		if err := x.start(); err != nil {
			return err
		}
	}
	if x.full {
		return nil
	}
	if x.rows == xlsxRowMax-1 {
		x.full = true
		cells = []any{fmt.Sprintf("Stopped here: Excel holds at most %d rows. Download as CSV for every row.", xlsxRowMax)}
	}
	x.rows++
	r := strconv.Itoa(x.rows)
	b := x.sheet
	b.WriteString(`<row r="` + r + `">`)
	for i, v := range cells {
		ref := column(i) + r
		style := ""
		if x.rows == 1 {
			style = ` s="1"`
		}
		switch v := v.(type) {
		case nil:
			continue
		case int64:
			b.WriteString(`<c r="` + ref + `"` + style + `><v>` + strconv.FormatInt(v, 10) + `</v></c>`)
		case float64:
			b.WriteString(`<c r="` + ref + `"` + style + `><v>` + strconv.FormatFloat(v, 'g', -1, 64) + `</v></c>`)
		case json.Number:
			if _, err := strconv.ParseFloat(string(v), 64); err == nil {
				b.WriteString(`<c r="` + ref + `"` + style + `><v>` + string(v) + `</v></c>`)
				continue
			}
			b.WriteString(`<c r="` + ref + `" t="inlineStr"` + style + `><is><t>` + xmlText(string(v)) + `</t></is></c>`)
		case bool:
			n := "0"
			if v {
				n = "1"
			}
			b.WriteString(`<c r="` + ref + `" t="b"` + style + `><v>` + n + `</v></c>`)
		default:
			s := cellText(v)
			if utf8.RuneCountInString(s) > xlsxCellMax {
				s = string([]rune(s)[:xlsxCellMax])
			}
			b.WriteString(`<c r="` + ref + `" t="inlineStr"` + style + `><is><t xml:space="preserve">` + xmlText(s) + `</t></is></c>`)
		}
	}
	_, err := b.WriteString(`</row>`)
	return err
}

func (x *xlsxSheet) Close() error {
	if x.zip == nil {
		if err := x.start(); err != nil {
			return err
		}
	}
	if _, err := x.sheet.WriteString(`</sheetData></worksheet>`); err != nil {
		return err
	}
	if err := x.sheet.Flush(); err != nil {
		return err
	}
	return x.zip.Close()
}

// column is a column's letters: 0 is A, 25 Z, 26 AA.
func column(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

// xmlText escapes text for XML and drops the control characters XML can't
// hold at all.
func xmlText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteRune(r)
		case r < 0x20 || r == 0xFFFE || r == 0xFFFF:
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
