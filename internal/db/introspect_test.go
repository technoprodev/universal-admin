package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/technoprodev/universal-admin/internal/db"
	"github.com/technoprodev/universal-admin/internal/dbschema"
	"github.com/technoprodev/universal-admin/internal/testdb"
)

func TestSchemaReadsTheShop(t *testing.T) {
	for _, e := range testdb.Engines(t) {
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			s, err := d.Schema(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, tb := range s.Tables {
				names = append(names, tb.Name)
			}
			if got := strings.Join(names, ","); got != "audit_log,customer_tags,customers,memberships,orders,outlets,schema_migrations,settings,tags" {
				t.Fatalf("tables = %s", got)
			}

			c := s.Table("customers")
			if c.SinglePrimaryKey() != "id" {
				t.Errorf("customers pk = %v", c.PrimaryKey)
			}
			id := c.Column("id")
			if !id.AutoIncrement || id.Nullable || id.Kind != dbschema.KindInt {
				t.Errorf("id: %+v", id)
			}
			// SQLite has no comments; the others keep the database's own notes.
			if e.Name != "sqlite" && (c.Column("notes").Comment != "Anything staff should know" || c.Comment != "People who buy" || c.Column("email").Comment != "") {
				t.Errorf("comments: table %q, notes %q", c.Comment, c.Column("notes").Comment)
			}
			email := c.Column("email")
			if email.Nullable || email.HasDefault || email.Kind != dbschema.KindString {
				t.Errorf("email: %+v", email)
			}
			if o := c.Column("outlet_id"); !o.Nullable || o.Kind != dbschema.KindInt {
				t.Errorf("outlet_id: %+v", o)
			}
			if v := c.Column("vip"); v.Kind != dbschema.KindBool || !v.HasDefault {
				t.Errorf("vip: %+v", v)
			}
			if j := c.Column("joined_on"); j.Kind != dbschema.KindDate {
				t.Errorf("joined_on: %+v", j)
			}
			if j := c.Column("created_at"); j.Kind != dbschema.KindDateTime || !j.HasDefault {
				t.Errorf("created_at: %+v", j)
			}
			status := c.Column("status")
			if e.Name == "sqlite" {
				if status.Kind != dbschema.KindString {
					t.Errorf("sqlite status: %+v", status)
				}
			} else if status.Kind != dbschema.KindEnum || strings.Join(status.EnumValues, ",") != "active,banned" {
				t.Errorf("status: %+v", status)
			}
			notes := c.Column("notes")
			wantNotes := dbschema.KindText
			if e.Name == "postgres" {
				wantNotes = dbschema.KindString // Postgres text is used for short values too
			}
			if notes.Kind != wantNotes {
				t.Errorf("notes: %+v", notes)
			}

			fk := c.ForeignKey("membership_id")
			if fk == nil || fk.RefTable != "memberships" || fk.RefColumn != "id" {
				t.Errorf("membership fk = %+v (sqlite writes it without a column)", fk)
			}
			if fk := c.ForeignKey("outlet_id"); fk == nil || fk.RefTable != "outlets" {
				t.Errorf("outlet fk = %+v", fk)
			}

			o := s.Table("orders")
			if len(o.ForeignKeys) != 2 {
				t.Errorf("orders fks = %+v", o.ForeignKeys)
			}
			if k := o.Column("total").Kind; k != dbschema.KindDecimal {
				t.Errorf("total kind = %s", k)
			}

			ct := s.Table("customer_tags")
			if strings.Join(ct.PrimaryKey, ",") != "customer_id,tag_id" || ct.SinglePrimaryKey() != "" {
				t.Errorf("customer_tags pk = %v", ct.PrimaryKey)
			}
			if len(ct.ForeignKeys) != 2 {
				t.Errorf("customer_tags fks = %+v", ct.ForeignKeys)
			}
			// No primary key: a unique name that can't be empty stands in.
			if st := s.Table("settings"); st.RowKey() != "name" || s.Table("audit_log").RowKey() != "" || c.RowKey() != "id" {
				t.Errorf("row keys: settings %q (indexes %+v), audit_log %q", st.RowKey(), st.Indexes, s.Table("audit_log").RowKey())
			}
			if ix := c.Indexes; len(ix) < 2 || !ix[0].Primary || ix[0].Columns[0] != "id" {
				t.Errorf("customers indexes: %+v", ix)
			}
			if a := s.Table("audit_log"); len(a.PrimaryKey) != 0 {
				t.Errorf("audit_log pk = %v", a.PrimaryKey)
			}
			if m := s.Table("memberships").Column("id"); !m.AutoIncrement {
				t.Errorf("memberships.id (identity) should count as auto-increment: %+v", m)
			}
		})
	}
}

func TestParseMySQLEnum(t *testing.T) {
	got := db.ParseEnumForTest("enum('a','b''s','c,d')")
	if strings.Join(got, "|") != "a|b's|c,d" {
		t.Errorf("got %q", got)
	}
}

func TestStatsCountsSmallTables(t *testing.T) {
	for _, e := range testdb.Engines(t) {
		t.Run(e.Name, func(t *testing.T) {
			d := testdb.Open(t, e)
			st, err := d.Stats(context.Background(), []string{"customers", "orders"})
			if err != nil {
				t.Fatal(err)
			}
			if st["customers"].Rows != 3 || st["customers"].Estimated || st["orders"].Rows != 3 || len(st) != 2 {
				t.Errorf("stats: %+v", st)
			}
			if e.Name != "sqlite" && st["customers"].Bytes <= 0 {
				t.Errorf("size: %+v", st["customers"])
			}
		})
	}
}
