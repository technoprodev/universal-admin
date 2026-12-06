package db

import "testing"

// The table people read says what the code does: every example maps to
// its row's kind, and unknown types to the fallback.
func TestTypeTableMatchesTheMapping(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql", "postgres", "sqlserver"} {
		rows, fallback := TypeTable(driver)
		if len(rows) == 0 {
			t.Fatalf("%s: no table", driver)
		}
		for _, r := range rows {
			if len(r.Types) == 0 {
				t.Errorf("%s %s: nothing listed", driver, r.Kind)
			}
			for _, ex := range r.examples {
				if got := kindOf(driver, ex); got != r.Kind {
					t.Errorf("%s: %q is read as %s, the table says %s", driver, ex, got, r.Kind)
				}
			}
		}
		if got := kindOf(driver, "made_up_type"); got != fallback {
			t.Errorf("%s: an unknown type is %s, the table says %s", driver, got, fallback)
		}
	}
	// Two that need their full column type to tell.
	if mysqlKind("tinyint", "tinyint(1)") != "bool" || mysqlKind("bit", "bit(1)") != "bool" {
		t.Error("mysql: tinyint(1) and bit(1) are yes or no")
	}
}
