package store

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

// Excel's row limit: the sheet stops one row short and says so, so the
// workbook still opens; nothing after the note is written.
func TestXLSXStopsAtExcelsRowLimit(t *testing.T) {
	saved := xlsxRowMax
	xlsxRowMax = 3
	defer func() { xlsxRowMax = saved }()
	var buf bytes.Buffer
	sh := NewXLSX(&buf, "t")
	for i := 0; i < 6; i++ {
		if err := sh.Row([]any{int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := sh.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(f)
	if n := strings.Count(string(body), "<row "); n != 3 {
		t.Errorf("rows = %d, want 3 (two, then the note)", n)
	}
	if !strings.Contains(string(body), "Stopped here: Excel holds at most 3 rows") {
		t.Errorf("no note in the last row: %s", body)
	}
}
