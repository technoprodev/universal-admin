package db

import (
	"reflect"
	"testing"
)

func TestCheckValues(t *testing.T) {
	cases := []struct {
		expr string
		want map[string][]string
	}{
		{`status IN ('placed', 'paid', 'refunded')`, map[string][]string{"status": {"placed", "paid", "refunded"}}},
		{`"status" in ('it''s', 'a, b')`, map[string][]string{"status": {"it's", "a, b"}}},
		{"(`status` in (_utf8mb4'placed',_utf8mb4'paid'))", map[string][]string{"status": {"placed", "paid"}}},
		{`((status)::text = ANY ((ARRAY['placed'::character varying, 'paid'::character varying])::text[]))`, map[string][]string{"status": {"placed", "paid"}}},
		{`(status = ANY (ARRAY['a'::text, 'b'::text]))`, map[string][]string{"status": {"a", "b"}}},
		{`status IN ('a', 'b') OR status IS NULL`, map[string][]string{"status": {"a", "b"}}},
		{`((status IS NULL) OR ((status)::text = ANY ((ARRAY['a'::character varying])::text[])))`, map[string][]string{"status": {"a"}}},
		{`status NOT IN ('a', 'b')`, nil},
		{`status IN ('a', 'b') OR kind = 'x'`, nil},
		{`level IN (1, 2, 3)`, nil},
		{`price > 0`, nil},
	}
	for _, c := range cases {
		if got := checkValues(c.expr); !reflect.DeepEqual(got, c.want) {
			t.Errorf("checkValues(%s) = %v, want %v", c.expr, got, c.want)
		}
	}
}

func TestCreateChecks(t *testing.T) {
	create := `CREATE TABLE orders (
		id INTEGER PRIMARY KEY,
		note TEXT DEFAULT 'check (this)',
		status TEXT NOT NULL CHECK (status IN ('placed', 'paid')),
		total INTEGER, CONSTRAINT total_positive CHECK(total > 0)
	)`
	got := createChecks(create)
	if len(got) != 2 || got[0].Expr != "status IN ('placed', 'paid')" || got[0].Name != "" || got[1].Expr != "total > 0" || got[1].Name != "total_positive" {
		t.Errorf("createChecks = %+v", got)
	}
	if b := checkBody("CHECK ((price > 0)) NOT VALID"); b != "price > 0" {
		t.Errorf("checkBody = %q", b)
	}
}
