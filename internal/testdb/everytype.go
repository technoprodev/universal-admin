package testdb

// EveryType is a table with one column of each type the engine has that
// the admin reads, for round trips: write a value, read it back, filter by
// it, change it, clear it. Made in the test database next to the shop and
// dropped again by the test that uses it.
var EveryType = map[string][]string{
	"sqlite": {
		`DROP TABLE IF EXISTS every_column_type`,
		`CREATE TABLE every_column_type (
  id INTEGER PRIMARY KEY,
  a_varchar VARCHAR(50), a_text TEXT, a_clob CLOB,
  an_integer INTEGER, a_bigint BIGINT,
  a_numeric NUMERIC(14,4), a_real REAL, a_double DOUBLE,
  a_boolean BOOLEAN,
  a_date DATE, a_datetime DATETIME, a_timestamp TIMESTAMP, a_time TIME,
  a_json JSON
)`,
	},
	"mysql": {
		`DROP TABLE IF EXISTS every_column_type`,
		`CREATE TABLE every_column_type (
  id INT AUTO_INCREMENT PRIMARY KEY,
  a_varchar VARCHAR(50), a_char CHAR(3), a_text TEXT, a_longtext LONGTEXT,
  a_tinyint TINYINT, a_smallint SMALLINT, an_int INT, a_bigint BIGINT, a_year YEAR,
  a_decimal DECIMAL(14,4), a_float FLOAT, a_double DOUBLE,
  a_bool TINYINT(1), a_bit BIT(1),
  a_date DATE, a_datetime DATETIME, a_timestamp TIMESTAMP NULL, a_time TIME,
  an_enum ENUM('todo', 'doing', 'done'), a_set SET('red', 'green'),
  a_json JSON
)`,
	},
	"postgres": {
		`DROP TABLE IF EXISTS every_column_type`,
		`DROP TYPE IF EXISTS every_state`,
		`CREATE TYPE every_state AS ENUM ('todo', 'doing', 'done')`,
		`CREATE TABLE every_column_type (
  id SERIAL PRIMARY KEY,
  a_varchar VARCHAR(50), a_char CHAR(3), a_text TEXT, a_uuid UUID, an_inet INET, a_cidr CIDR, a_macaddr MACADDR,
  a_smallint SMALLINT, an_integer INTEGER, a_bigint BIGINT,
  a_numeric NUMERIC(14,4), a_real REAL, a_double DOUBLE PRECISION, a_money MONEY,
  a_boolean BOOLEAN,
  a_date DATE, a_timestamp TIMESTAMP, a_timestamptz TIMESTAMPTZ, a_time TIME, a_timetz TIMETZ,
  an_enum every_state,
  a_json JSON, a_jsonb JSONB
)`,
	},
}

// EveryTypeDrop removes it again.
var EveryTypeDrop = map[string][]string{
	"sqlite":   {`DROP TABLE IF EXISTS every_column_type`},
	"mysql":    {`DROP TABLE IF EXISTS every_column_type`},
	"postgres": {`DROP TABLE IF EXISTS every_column_type`, `DROP TYPE IF EXISTS every_state`},
}
