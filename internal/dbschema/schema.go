// Package dbschema describes a database's structure as read from the database
// itself: tables, columns, primary keys and foreign keys. Each driver fills it
// in; the rest of the app only sees these types.
package dbschema

// Kind is the normalized data kind of a column, independent of the driver.
type Kind string

const (
	KindString   Kind = "string"
	KindText     Kind = "text"
	KindInt      Kind = "int"
	KindDecimal  Kind = "decimal"
	KindBool     Kind = "bool"
	KindDate     Kind = "date"
	KindDateTime Kind = "datetime"
	KindTime     Kind = "time"
	KindEnum     Kind = "enum"
	KindJSON     Kind = "json"
	KindBinary   Kind = "binary"
)

// Kinds lists every kind, in the order docs and the JSON Schema show them.
var Kinds = []Kind{KindString, KindText, KindInt, KindDecimal, KindBool, KindDate, KindDateTime, KindTime, KindEnum, KindJSON, KindBinary}

type Schema struct {
	Tables []*Table
}

type Table struct {
	Name        string
	Comment     string // the database's own note on the table, if any
	Columns     []*Column
	PrimaryKey  []string
	ForeignKeys []ForeignKey
}

type Column struct {
	Name          string
	SQLType       string // as the database reports it, e.g. "varchar(255)"
	Kind          Kind
	Nullable      bool
	HasDefault    bool
	AutoIncrement bool
	EnumValues    []string // only for KindEnum columns the database enumerates (MySQL ENUM, Postgres enum types)
	Comment       string   // the database's own note on the column (COMMENT), if any
}

// ForeignKey is a single-column reference. Composite foreign keys are left out
// by the drivers, since a dropdown can only pick one value.
type ForeignKey struct {
	Column    string
	RefTable  string
	RefColumn string
}

func (s *Schema) Table(name string) *Table {
	for _, t := range s.Tables {
		if t.Name == name {
			return t
		}
	}
	return nil
}

func (t *Table) Column(name string) *Column {
	for _, c := range t.Columns {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (t *Table) ForeignKey(column string) *ForeignKey {
	for i := range t.ForeignKeys {
		if t.ForeignKeys[i].Column == column {
			return &t.ForeignKeys[i]
		}
	}
	return nil
}

// SinglePrimaryKey returns the primary key column when there is exactly one.
// Tables without one can be browsed but not edited, since a row can't be
// addressed safely.
func (t *Table) SinglePrimaryKey() string {
	if len(t.PrimaryKey) == 1 {
		return t.PrimaryKey[0]
	}
	return ""
}
