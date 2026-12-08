package store_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/store"
)

// A list downloads as an Excel workbook: a header row, numbers as numbers,
// text as text, a link's name beside its id. UA_XLSX_OUT keeps the file,
// to open it in a real spreadsheet program.
func TestListAsExcel(t *testing.T) {
	each(t, func(t *testing.T, s *store.Store) {
		var b bytes.Buffer
		if err := s.ListExport(context.Background(), "orders", store.ListParams{Sort: &store.SortParam{Column: "id"}}, store.NewXLSX(&b, "orders")); err != nil {
			t.Fatal(err)
		}
		if out := os.Getenv("UA_XLSX_OUT"); out != "" && s.Driver() == "sqlite" {
			os.WriteFile(out, b.Bytes(), 0o644)
		}
		z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
		if err != nil {
			t.Fatal("not a zip:", err)
		}
		files := map[string]string{}
		for _, f := range z.File {
			r, _ := f.Open()
			data, _ := io.ReadAll(r)
			files[f.Name] = string(data)
		}
		for _, want := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/styles.xml", "xl/worksheets/sheet1.xml"} {
			if _, ok := files[want]; !ok {
				t.Errorf("missing %s", want)
			}
		}
		sheet := files["xl/worksheets/sheet1.xml"]
		for _, want := range []string{
			`<c r="A1" t="inlineStr" s="1"><is><t xml:space="preserve">id</t></is></c>`, // the header, bold
			`<c r="C1" t="inlineStr" s="1"><is><t xml:space="preserve">customer_id (name)</t></is></c>`,
			`<c r="A2"><v>1</v></c>`,                // a number
			`<t xml:space="preserve">ana@x.com</t>`, // the link's name
			`<v>100.5`,                              // a decimal, as a number (100.50 or 100.5)
		} {
			if !strings.Contains(sheet, want) {
				t.Errorf("sheet lacks %s:\n%s", want, sheet[:min(len(sheet), 1200)])
			}
		}
		if !strings.Contains(files["xl/workbook.xml"], `name="orders"`) {
			t.Error("the sheet is named after the table")
		}
	})
}

func TestEmptyExcelIsStillAWorkbook(t *testing.T) {
	var b bytes.Buffer
	x := store.NewXLSX(&b, "a/b:c*d?e[f]g long name over thirty one characters")
	if err := x.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if f.Name == "xl/workbook.xml" {
			r, _ := f.Open()
			data, _ := io.ReadAll(r)
			if !strings.Contains(string(data), `name="a_b_c_d_e_f_g long name over th"`) {
				t.Errorf("sheet name: %s", data)
			}
		}
	}
}
