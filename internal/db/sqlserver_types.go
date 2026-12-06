package db

import (
	"strconv"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// sqlserverType writes a column's type as SQL Server's tools show it:
// nvarchar(100), varchar(max), decimal(10,2).
func sqlserverType(typ string, maxLen, precision, scale int) string {
	switch typ {
	case "char", "varchar", "binary", "varbinary":
		if maxLen == -1 {
			return typ + "(max)"
		}
		return typ + "(" + strconv.Itoa(maxLen) + ")"
	case "nchar", "nvarchar":
		if maxLen == -1 {
			return typ + "(max)"
		}
		return typ + "(" + strconv.Itoa(maxLen/2) + ")" // two bytes a character
	case "decimal", "numeric":
		return typ + "(" + strconv.Itoa(precision) + "," + strconv.Itoa(scale) + ")"
	}
	return typ
}

func sqlserverKind(typ string, maxLen int) dbschema.Kind {
	switch typ {
	case "bit":
		return dbschema.KindBool
	case "tinyint", "smallint", "int", "bigint":
		return dbschema.KindInt
	case "decimal", "numeric", "money", "smallmoney", "float", "real":
		return dbschema.KindDecimal
	case "char", "varchar", "nchar", "nvarchar":
		if maxLen == -1 {
			return dbschema.KindText // varchar(max): long text
		}
		return dbschema.KindString
	case "text", "ntext", "xml":
		return dbschema.KindText
	case "date":
		return dbschema.KindDate
	case "datetime", "datetime2", "smalldatetime", "datetimeoffset":
		return dbschema.KindDateTime
	case "time":
		return dbschema.KindTime
	case "json":
		return dbschema.KindJSON
	case "binary", "varbinary", "image", "timestamp":
		return dbschema.KindBinary
	}
	return dbschema.KindString // uniqueidentifier, sql_variant, geography...
}
