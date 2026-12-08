package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

// An AI tool's conversation with `universal-admin mcp`: it starts, lists the
// tools, reads tables, rows and a query, and is refused a change.
func TestMCPReadsAndNeverWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shop.db")
	d, err := db.Open(context.Background(), "sqlite:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if err := testdb.Load(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	d.Close()

	call := func(id int, name string, args string) string {
		return `{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
	}
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		call(3, "list_tables", `{}`),
		call(4, "describe_table", `{"table":"orders"}`),
		call(5, "list_rows", `{"table":"orders","sort":"id","search":"budi"}`),
		call(6, "get_row", `{"table":"customers","id":1}`),
		call(7, "query", `{"sql":"SELECT count(*) AS n FROM orders"}`),
		call(8, "query", `{"sql":"DELETE FROM orders"}`),
		call(9, "list_rows", `{"table":"nope"}`),
		call(10, "query", `{"sql":"SELECT count(*) AS n FROM orders"}`),
	}, "\n") + "\n"
	var out, errOut bytes.Buffer
	if err := run([]string{"mcp", "--db", "sqlite:" + path}, strings.NewReader(in), &out, &errOut); err != nil {
		t.Fatal(err, errOut.String())
	}
	answers := map[int]map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("not JSON on stdout: %q", line)
		}
		answers[int(r["id"].(float64))] = r
	}
	if len(answers) != 10 {
		t.Fatalf("want 10 answers (the notification gets none), got %d:\n%s", len(answers), out.String())
	}
	text := func(id int) (string, bool) {
		res := answers[id]["result"].(map[string]any)
		isErr, _ := res["isError"].(bool)
		return res["content"].([]any)[0].(map[string]any)["text"].(string), isErr
	}
	if v := answers[1]["result"].(map[string]any)["protocolVersion"]; v != "2025-06-18" {
		t.Errorf("protocol: %v", v)
	}
	var names []string
	for _, tl := range answers[2]["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "list_tables,describe_table,list_rows,get_row,query" {
		t.Errorf("tools: %v", names)
	}
	for id, want := range map[int][]string{
		3: {`"name":"customers"`, `"rows":3`},
		4: {`"links_to":"customers.id"`, `"named_by":"email"`},
		5: {`"total":2`, `"customer_id (name)":"budi@x.com"`, `"referrer_id (name)":"budi@x.com"`}, // budi bought one and referred one
		6: {`"email":"ana@x.com"`, `"outlet_id (name)":"Downtown"`},
		7: {`"columns":["n"]`, `[[3]]`},
	} {
		got, isErr := text(id)
		for _, w := range want {
			if isErr || !strings.Contains(got, w) {
				t.Errorf("answer %d lacks %s: %s", id, w, got)
			}
		}
	}
	if got, isErr := text(8); !isErr || !strings.Contains(got, "only reads") {
		t.Errorf("a change is refused: %v %s", isErr, got)
	}
	if got, isErr := text(9); !isErr || !strings.Contains(got, "list_tables") {
		t.Errorf("an unknown table: %v %s", isErr, got)
	}
	if got, _ := text(10); !strings.Contains(got, "[[3]]") {
		t.Errorf("the refused DELETE changed nothing: %s", got)
	}
	if !strings.Contains(errOut.String(), "read-only") {
		t.Errorf("stderr says what it is: %q", errOut.String())
	}
}
