package config

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

func compiledSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(JSONSchema))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("schema.json", doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile("schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// asJSON turns YAML into the plain values a JSON Schema validator expects.
func asJSON(t *testing.T, src string) any {
	t.Helper()
	var v any
	if err := yaml.Unmarshal([]byte(src), &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	out, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

const fullExample = `
app_name: Shop
database: postgres://admin:${DB_PASS}@localhost:5432/shop
listen: ":8080"
users:
  - username: fandy
    password_hash: "$2a$10$abcdefghijklmnopqrstuuK0nY6hJ5r5mE1x5dYJ3lq8C2W6uQyO."
only_listed: false
tables:
  customers:
    label: Customers
    list_columns: [email, outlet_id, status]
    sort: created_at desc
    permissions: {delete: false}
    bulk_edit: [status]
    related: [{table: orders, via: customer_id, label: Purchases}]
    columns:
      notes: {hidden: true}
      status:
        type: enum
        widget: select
        filter: in
        options: [active, {value: banned, label: Banned}]
      outlet_id: {relation: {table: outlets, key: id, display: city}, readonly: false, required: true, label: Outlet}
  audit_log: {hidden: true}
views:
  sales_by_city:
    label: Sales by city
    base: orders
    columns: [id, total, outlets.city]
`

func TestSchemaAcceptsValidConfigs(t *testing.T) {
	s := compiledSchema(t)
	for name, src := range map[string]string{
		"minimal": "database: sqlite:./app.db\n",
		"full":    fullExample,
	} {
		if err := s.Validate(asJSON(t, src)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	t.Setenv("DB_PASS", "x")
	if _, err := Parse([]byte(fullExample)); err != nil {
		t.Errorf("the Go parser should accept the full example too: %v", err)
	}
}

func TestSchemaRejectsBadConfigs(t *testing.T) {
	s := compiledSchema(t)
	for name, src := range map[string]string{
		"no database":   "app_name: X\n",
		"typo":          "database: sqlite:a.db\ntabels: {}\n",
		"bad driver":    "database: oracle://h/d\n",
		"plain pass":    "database: sqlite:a.db\nusers: [{username: a, password_hash: hunter2}]\n",
		"bad widget":    "database: sqlite:a.db\ntables: {t: {columns: {c: {widget: slider}}}}\n",
		"bad sort":      "database: sqlite:a.db\ntables: {t: {sort: a b c}}\n",
		"view no base":  "database: sqlite:a.db\nviews: {v: {columns: [a]}}\n",
		"relation bare": "database: sqlite:a.db\ntables: {t: {columns: {c: {relation: {key: id}}}}}\n",
	} {
		if err := s.Validate(asJSON(t, src)); err == nil {
			t.Errorf("%s: schema accepted it", name)
		}
	}
}

// TestSchemaMatchesGoTypes keeps schema.json and the structs in step: every
// YAML key in Go is described in the schema, and the schema has no extras.
func TestSchemaMatchesGoTypes(t *testing.T) {
	var root map[string]any
	if err := json.Unmarshal(JSONSchema, &root); err != nil {
		t.Fatal(err)
	}
	defs := root["$defs"].(map[string]any)
	resolve := func(node map[string]any) map[string]any {
		for {
			if ref, ok := node["$ref"].(string); ok {
				node = defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
				continue
			}
			if items, ok := node["items"].(map[string]any); ok && node["type"] == "array" {
				node = items
				continue
			}
			if ap, ok := node["additionalProperties"].(map[string]any); ok && node["properties"] == nil {
				node = ap
				continue
			}
			return node
		}
	}

	var walk func(path string, typ reflect.Type, node map[string]any)
	walk = func(path string, typ reflect.Type, node map[string]any) {
		for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct || typ == reflect.TypeOf(Option{}) {
			return
		}
		if typ.Name() == "" || strings.HasPrefix(typ.Name(), "Ordered[") {
			typ = typ.Field(1).Type.Elem() // Ordered[T].Values is map[string]T
			walk(path, typ, node)
			return
		}
		node = resolve(node)
		props, _ := node["properties"].(map[string]any)
		var goKeys []string
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			key, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
			if key == "" || key == "-" {
				continue
			}
			goKeys = append(goKeys, key)
			child, ok := props[key].(map[string]any)
			if !ok {
				t.Errorf("%s.%s is in Go but not in schema.json", path, key)
				continue
			}
			ft := f.Type
			if strings.HasPrefix(ft.Name(), "Ordered[") {
				ft = ft.Field(1).Type.Elem()
			}
			walk(path+"."+key, ft, child)
		}
		for key := range props {
			if !contains(goKeys, key) {
				t.Errorf("%s.%s is in schema.json but not in Go", path, key)
			}
		}
	}
	walk("config", reflect.TypeOf(Config{}), root)

	enums := func(def, prop string) []string {
		var out []string
		for _, v := range defs[def].(map[string]any)["properties"].(map[string]any)[prop].(map[string]any)["enum"].([]any) {
			out = append(out, v.(string))
		}
		sort.Strings(out)
		return out
	}
	sorted := func(s []string) []string {
		s = append([]string{}, s...)
		sort.Strings(s)
		return s
	}
	for prop, goList := range map[string][]string{"type": Types, "widget": Widgets, "filter": Filters, "auto": Autos} {
		if !reflect.DeepEqual(enums("column", prop), sorted(goList)) {
			t.Errorf("column.%s: schema %v, Go %v", prop, enums("column", prop), sorted(goList))
		}
	}
}
