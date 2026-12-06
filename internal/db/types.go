package db

import "github.com/technoprodev/universal-admin/internal/dbschema"

// TypeRow says which of a database's types become one kind. It's the
// mapping in sqliteKind, mysqlKind, postgresKind and sqlserverKind written out for people
// (the Setup page shows it); a test checks every example against them, so
// the two can't drift apart.
type TypeRow struct {
	Kind  dbschema.Kind `json:"kind"`
	Types []string      `json:"types"` // as people would read them
	// examples are real declared types that must map to Kind.
	examples []string
}

// TypeTable is the mapping for one driver, in the order the kinds are
// usually met; Fallback names what anything else becomes.
func TypeTable(driver string) (rows []TypeRow, fallback dbschema.Kind) {
	switch driver {
	case "sqlite":
		return []TypeRow{
			{dbschema.KindString, []string{"CHAR…", "VARCHAR…", "TEXT", "no type"}, []string{"VARCHAR(100)", "TEXT", ""}},
			{dbschema.KindText, []string{"CLOB"}, []string{"CLOB"}},
			{dbschema.KindInt, []string{"INTEGER", "anything with INT"}, []string{"INTEGER", "BIGINT", "SMALLINT"}},
			{dbschema.KindDecimal, []string{"REAL", "FLOAT", "DOUBLE", "NUMERIC", "DECIMAL"}, []string{"REAL", "FLOAT", "DOUBLE", "NUMERIC(10,2)", "DECIMAL"}},
			{dbschema.KindBool, []string{"BOOLEAN", "TINYINT(1)"}, []string{"BOOLEAN", "BOOL", "TINYINT(1)", "tinyint(1)"}},
			{dbschema.KindDate, []string{"DATE"}, []string{"DATE"}},
			{dbschema.KindDateTime, []string{"DATETIME", "TIMESTAMP"}, []string{"DATETIME", "TIMESTAMP"}},
			{dbschema.KindTime, []string{"TIME"}, []string{"TIME"}},
			{dbschema.KindJSON, []string{"JSON"}, []string{"JSON"}},
			{dbschema.KindBinary, []string{"BLOB"}, []string{"BLOB"}},
		}, dbschema.KindString
	case "mysql":
		return []TypeRow{
			{dbschema.KindString, []string{"char", "varchar", "set"}, []string{"char", "varchar", "set"}},
			{dbschema.KindText, []string{"tinytext", "text", "mediumtext", "longtext"}, []string{"tinytext", "text", "mediumtext", "longtext"}},
			{dbschema.KindInt, []string{"tinyint", "smallint", "mediumint", "int", "bigint", "year", "bit(n)"}, []string{"tinyint", "smallint", "mediumint", "int", "bigint", "year"}},
			{dbschema.KindDecimal, []string{"decimal", "numeric", "float", "double", "real"}, []string{"decimal", "numeric", "float", "double", "real"}},
			{dbschema.KindBool, []string{"tinyint(1)", "bit(1)"}, nil},
			{dbschema.KindDate, []string{"date"}, []string{"date"}},
			{dbschema.KindDateTime, []string{"datetime", "timestamp"}, []string{"datetime", "timestamp"}},
			{dbschema.KindTime, []string{"time"}, []string{"time"}},
			{dbschema.KindEnum, []string{"enum"}, []string{"enum"}},
			{dbschema.KindJSON, []string{"json"}, []string{"json"}},
			{dbschema.KindBinary, []string{"binary", "varbinary", "blob types", "geometry types"}, []string{"binary", "varbinary", "tinyblob", "blob", "mediumblob", "longblob", "geometry", "point"}},
		}, dbschema.KindString
	case "postgres":
		return []TypeRow{
			{dbschema.KindString, []string{"character varying", "character", "text", "uuid", "citext", "inet", "cidr", "macaddr", "money"}, []string{"character varying", "character", "text", "uuid", "inet", "cidr", "macaddr", "money"}},
			{dbschema.KindInt, []string{"smallint", "integer", "bigint"}, []string{"smallint", "integer", "bigint"}},
			{dbschema.KindDecimal, []string{"numeric", "real", "double precision"}, []string{"numeric", "real", "double precision"}},
			{dbschema.KindBool, []string{"boolean"}, []string{"boolean"}},
			{dbschema.KindDate, []string{"date"}, []string{"date"}},
			{dbschema.KindDateTime, []string{"timestamp without time zone", "timestamp with time zone"}, []string{"timestamp without time zone", "timestamp with time zone"}},
			{dbschema.KindTime, []string{"time without time zone", "time with time zone"}, []string{"time without time zone", "time with time zone"}},
			{dbschema.KindEnum, []string{"your own enum types"}, nil},
			{dbschema.KindJSON, []string{"json", "jsonb"}, []string{"json", "jsonb"}},
			{dbschema.KindBinary, []string{"bytea"}, []string{"bytea"}},
		}, dbschema.KindString
	case "sqlserver":
		return []TypeRow{
			{dbschema.KindString, []string{"char", "varchar", "nchar", "nvarchar", "uniqueidentifier"}, []string{"char", "varchar", "nchar", "nvarchar", "uniqueidentifier"}},
			{dbschema.KindText, []string{"varchar(max)", "nvarchar(max)", "text", "ntext", "xml"}, []string{"text", "ntext", "xml"}},
			{dbschema.KindInt, []string{"tinyint", "smallint", "int", "bigint"}, []string{"tinyint", "smallint", "int", "bigint"}},
			{dbschema.KindDecimal, []string{"decimal", "numeric", "money", "smallmoney", "float", "real"}, []string{"decimal", "numeric", "money", "smallmoney", "float", "real"}},
			{dbschema.KindBool, []string{"bit"}, []string{"bit"}},
			{dbschema.KindDate, []string{"date"}, []string{"date"}},
			{dbschema.KindDateTime, []string{"datetime", "datetime2", "smalldatetime", "datetimeoffset"}, []string{"datetime", "datetime2", "smalldatetime", "datetimeoffset"}},
			{dbschema.KindTime, []string{"time"}, []string{"time"}},
			{dbschema.KindJSON, []string{"json"}, []string{"json"}},
			{dbschema.KindBinary, []string{"binary", "varbinary", "image", "rowversion"}, []string{"binary", "varbinary", "image", "timestamp"}},
		}, dbschema.KindString
	}
	return nil, dbschema.KindString
}

// kindOf maps one declared type the way reading a real database does.
func kindOf(driver, t string) dbschema.Kind {
	switch driver {
	case "sqlite":
		return sqliteKind(t)
	case "mysql":
		return mysqlKind(t, t)
	case "postgres":
		return postgresKind(t, t, nil)
	case "sqlserver":
		return sqlserverKind(t, 0)
	}
	return dbschema.KindString
}
