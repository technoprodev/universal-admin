// Package mcp lets AI tools (Claude, Cursor and others that speak the Model
// Context Protocol) read a database through Universal Admin, the way a
// person would through the admin: only the tables and columns the config
// shows, links named, secrets hidden, and nothing changed. It answers
// JSON-RPC over stdin and stdout (the protocol's stdio transport), one
// message per line.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/technoprodev/universal-admin/internal/model"
	"github.com/technoprodev/universal-admin/internal/store"
	"github.com/technoprodev/universal-admin/internal/workspace"
)

// Server answers one AI tool for one database.
type Server struct {
	WS      *workspace.Workspace
	Query   bool          // the query tool is offered (the config's query isn't off)
	Timeout time.Duration // the most one query may take
	Version string        // Universal Admin's
}

// protocols are the MCP versions this server speaks, newest first.
var protocols = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve answers messages from in on out until in ends.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	scan := bufio.NewScanner(in)
	scan.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	enc := json.NewEncoder(out)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if line == "" {
			continue
		}
		var req request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			enc.Encode(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "not JSON: " + err.Error()}})
			continue
		}
		if len(req.ID) == 0 {
			continue // a notification (initialized, cancelled): nothing to answer
		}
		result, rerr := s.handle(ctx, req)
		resp := response{JSONRPC: "2.0", ID: req.ID, Result: result, Error: rerr}
		if rerr == nil && result == nil {
			resp.Result = struct{}{}
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scan.Err()
}

func (s *Server) handle(ctx context.Context, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p)
		version := protocols[0]
		for _, v := range protocols {
			if v == p.ProtocolVersion {
				version = v
			}
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "universal-admin", "version": s.Version},
			"instructions":    s.instructions(),
		}, nil
	case "ping":
		return struct{}{}, nil
	case "tools/list":
		return map[string]any{"tools": s.tools()}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "params: " + err.Error()}
		}
		text, err := s.call(ctx, p.Name, p.Arguments)
		if err != nil {
			var unknown errUnknownTool
			if errors.As(err, &unknown) {
				return nil, &rpcError{-32602, err.Error()}
			}
			return map[string]any{"content": []any{map[string]any{"type": "text", "text": err.Error()}}, "isError": true}, nil
		}
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}, nil
	}
	return nil, &rpcError{-32601, "no method " + req.Method}
}

func (s *Server) instructions() string {
	d := s.WS.DB.Driver
	name := map[string]string{"sqlite": "SQLite", "mysql": "MySQL", "postgres": "PostgreSQL", "sqlserver": "SQL Server"}[d]
	return "Read-only access to a " + name + " database through Universal Admin, as database account " + quoteOr(s.WS.Account, "of the connection") +
		". Start with list_tables. Links between tables show the linked row's name beside its id. Hidden columns and secrets are left out. Nothing can be changed."
}

func quoteOr(s, empty string) string {
	if s == "" {
		return empty
	}
	return `"` + s + `"`
}

type tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations"`
}

func (s *Server) tools() []tool {
	readOnly := map[string]any{"readOnlyHint": true, "destructiveHint": false, "openWorldHint": false}
	obj := func(props map[string]any, required ...string) map[string]any {
		o := map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			o["required"] = required
		}
		return o
	}
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	list := []tool{
		{"list_tables", "List tables", "The tables you can read, with their labels, notes and row counts.", obj(map[string]any{}), readOnly},
		{"describe_table", "Describe a table", "A table's columns: their kinds, which are required or unique, which link to another table (and the column that names its rows), the choices a column allows, and notes.",
			obj(map[string]any{"table": str("The table's name, as list_tables gives it.")}, "table"), readOnly},
		{"list_rows", "List rows", "Rows of a table, newest first unless sorted, 25 a page (at most 100). Each link has its row's name beside it, as \"column (name)\". Search looks in text columns and linked names.",
			obj(map[string]any{
				"table":    str("The table's name."),
				"search":   str("Words to look for, optional."),
				"sort":     str("A column to sort by; \"-column\" for high to low. Optional."),
				"filters":  map[string]any{"type": "object", "description": "Optional, by column: a list of values (choices, links, yes/no: [\"paid\", \"refunded\"], [7], [true]), {\"from\": .., \"to\": ..} for numbers and dates, or text to look for."},
				"page":     map[string]any{"type": "integer", "minimum": 1},
				"per_page": map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
			}, "table"), readOnly},
		{"get_row", "Get a row", "One row of a table by its key, every column you can read, links named.",
			obj(map[string]any{"table": str("The table's name."), "id": map[string]any{"description": "The row's key."}}, "table", "id"), readOnly},
	}
	if s.Query {
		list = append(list, tool{"query", "Run a read-only query",
			"Runs one SQL statement that reads (" + s.dialect() + "), with the database account's own rights; at most 200 rows come back. A statement that would change data is refused. Hidden columns are hidden from lists, not from SQL: the account's rights decide what SQL can read.",
			obj(map[string]any{"sql": str("One SELECT statement.")}, "sql"), readOnly})
	}
	return list
}

func (s *Server) dialect() string {
	return map[string]string{"sqlite": "SQLite", "mysql": "MySQL", "postgres": "PostgreSQL", "sqlserver": "SQL Server (T-SQL)"}[s.WS.DB.Driver]
}

type errUnknownTool struct{ name string }

func (e errUnknownTool) Error() string { return "no tool " + e.name }

// call runs a tool and gives its answer as JSON text.
func (s *Server) call(ctx context.Context, name string, raw json.RawMessage) (string, error) {
	var args struct {
		Table   string                     `json:"table"`
		Search  string                     `json:"search"`
		Sort    string                     `json:"sort"`
		Filters map[string]json.RawMessage `json:"filters"`
		Page    int                        `json:"page"`
		PerPage int                        `json:"per_page"`
		ID      any                        `json:"id"`
		SQL     string                     `json:"sql"`
	}
	if len(raw) > 0 {
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.UseNumber()
		if err := dec.Decode(&args); err != nil {
			return "", fmt.Errorf("arguments: %w", err)
		}
	}
	m := s.WS.Store.Model
	table := func() (*model.Table, error) {
		if t := m.Table(args.Table); t != nil {
			return t, nil
		}
		return nil, fmt.Errorf("no table %q you can read; list_tables names them", args.Table)
	}
	var out any
	switch name {
	case "list_tables":
		names := make([]string, len(m.Tables))
		for i, t := range m.Tables {
			names[i] = t.Name
		}
		stats, _ := s.WS.DB.Stats(ctx, names)
		var tables []map[string]any
		for _, t := range m.Tables {
			row := map[string]any{"name": t.Name, "label": t.Label, "columns": len(t.Columns)}
			if t.Comment != "" {
				row["note"] = t.Comment
			}
			if st, ok := stats[t.Name]; ok {
				row["rows"] = st.Rows
				if st.Estimated {
					row["rows_estimated"] = true
				}
			}
			tables = append(tables, row)
		}
		out = map[string]any{"tables": tables}
	case "describe_table":
		t, err := table()
		if err != nil {
			return "", err
		}
		out = describe(t)
	case "list_rows":
		t, err := table()
		if err != nil {
			return "", err
		}
		p := store.ListParams{Page: args.Page, PerPage: args.PerPage, Search: args.Search, Filters: args.Filters}
		if p.PerPage <= 0 {
			p.PerPage = 25
		}
		if p.PerPage > 100 {
			p.PerPage = 100
		}
		if args.Sort != "" {
			p.Sort = &store.SortParam{Column: strings.TrimPrefix(args.Sort, "-"), Desc: strings.HasPrefix(args.Sort, "-")}
		}
		r, err := s.WS.Store.List(ctx, t.Name, p)
		if err != nil {
			return "", err
		}
		rows := make([]map[string]any, len(r.Rows))
		for i, row := range r.Rows {
			rows[i] = named(row)
		}
		out = map[string]any{"total": r.Total, "page": max(p.Page, 1), "per_page": p.PerPage, "rows": rows}
	case "get_row":
		t, err := table()
		if err != nil {
			return "", err
		}
		row, err := s.WS.Store.Get(ctx, t.Name, fmt.Sprint(args.ID))
		if err != nil {
			return "", err
		}
		out = named(*row)
	case "query":
		if !s.Query {
			return "", errUnknownTool{name}
		}
		r, err := s.WS.Store.Query(ctx, args.SQL, store.QueryOptions{Timeout: s.Timeout, Rows: 200})
		if errors.Is(err, store.ErrQueryReadOnly) || errors.Is(err, store.ErrQueryNeedsConfirm) {
			return "", errors.New("this connection only reads, and that statement would change data")
		}
		if err != nil {
			return "", err
		}
		out = map[string]any{"columns": r.Columns, "rows": r.Rows, "truncated": r.Truncated}
	default:
		return "", errUnknownTool{name}
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// named is a row as one object: each link's name beside its id.
func named(r store.Row) map[string]any {
	out := map[string]any{}
	for k, v := range r.Values {
		out[k] = v
	}
	for k, l := range r.Labels {
		out[k+" (name)"] = l
	}
	return out
}

// describe is a table's columns for an AI: what each holds and allows.
func describe(t *model.Table) map[string]any {
	var cols []map[string]any
	for _, c := range t.Columns {
		col := map[string]any{"name": c.Name, "label": c.Label, "kind": c.Type}
		if c.Name == t.PrimaryKey {
			col["key"] = true
		}
		if c.Required {
			col["required"] = true
		}
		if c.Unique {
			col["unique"] = true
		}
		if c.Readonly {
			col["filled_in_by_the_database"] = true
		}
		if c.Relation != nil {
			col["links_to"] = c.Relation.Table + "." + c.Relation.Key
			col["named_by"] = c.Relation.Display
		}
		if len(c.Options) > 0 {
			var choices []any
			for _, o := range c.Options {
				choices = append(choices, o.Value)
			}
			col["choices"] = choices
		}
		if c.Comment != "" {
			col["note"] = c.Comment
		}
		cols = append(cols, col)
	}
	out := map[string]any{"name": t.Name, "label": t.Label, "key": t.PrimaryKey, "columns": cols}
	if t.Comment != "" {
		out["note"] = t.Comment
	}
	if len(t.UniqueTogether) > 0 {
		out["unique_together"] = t.UniqueTogether
	}
	var related []string
	for _, r := range t.Related {
		related = append(related, r.Table)
	}
	if len(related) > 0 {
		sort.Strings(related)
		out["rows_link_here_from"] = related
	}
	return out
}
