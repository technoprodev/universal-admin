package store

import (
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/technoprodev/universal-admin/internal/dbschema"
)

// readValue turns what a driver hands back into one plain JSON shape per
// kind, so the UI sees the same thing on every engine: ints as numbers,
// decimals as strings (no float rounding), dates as "2006-01-02".
func readValue(kind dbschema.Kind, v any) any {
	if v == nil {
		return nil
	}
	if b, ok := v.([]byte); ok {
		if kind == dbschema.KindBinary {
			return fmt.Sprintf("(%d bytes)", len(b))
		}
		v = string(b)
	}
	switch kind {
	case dbschema.KindBool:
		switch x := v.(type) {
		case bool:
			return x
		case int64:
			return x != 0
		case string:
			// MySQL's BIT(1) arrives as one raw byte.
			return x == "1" || x == "\x01" || strings.EqualFold(x, "true") || x == "t"
		}
	case dbschema.KindInt:
		switch x := v.(type) {
		case string:
			if n, err := strconv.ParseInt(x, 10, 64); err == nil {
				return n
			}
		case float64:
			return int64(x)
		}
	case dbschema.KindDecimal:
		switch x := v.(type) {
		case float64:
			return strconv.FormatFloat(x, 'f', -1, 64)
		case int64:
			return strconv.FormatInt(x, 10)
		}
	case dbschema.KindDate:
		switch x := v.(type) {
		case time.Time:
			return x.Format("2006-01-02")
		case string:
			if len(x) > 10 && (x[10] == 'T' || x[10] == ' ') {
				return x[:10]
			}
		}
	case dbschema.KindDateTime:
		switch x := v.(type) {
		case time.Time:
			return x.UTC().Format("2006-01-02 15:04:05")
		case string:
			if t, err := time.Parse(time.RFC3339Nano, x); err == nil {
				return t.Format("2006-01-02 15:04:05")
			}
		}
	case dbschema.KindTime:
		if x, ok := v.(time.Time); ok {
			return x.Format("15:04:05")
		}
	case dbschema.KindJSON:
		if _, ok := v.(string); !ok {
			if b, err := json.Marshal(v); err == nil {
				return string(b)
			}
		}
	}
	switch x := v.(type) {
	case time.Time:
		return x.Format("2006-01-02 15:04:05")
	case float64, int64, string, bool:
		return x
	}
	return fmt.Sprint(v)
}

// writeValue checks a value from a request against a column's kind and
// converts it to what the drivers accept. Requests are decoded with
// UseNumber, so numbers arrive as json.Number.
func writeValue(kind dbschema.Kind, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	if s, ok := v.(string); ok && s == "" && kind != dbschema.KindString && kind != dbschema.KindText {
		return nil, nil // an emptied number or date field means no value
	}
	switch kind {
	case dbschema.KindString, dbschema.KindText:
		switch x := v.(type) {
		case string:
			return x, nil
		case json.Number:
			return x.String(), nil
		case bool:
			return strconv.FormatBool(x), nil
		}
		return nil, fmt.Errorf("must be text")
	case dbschema.KindInt:
		s := fmt.Sprint(v)
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("must be a whole number")
		}
		return n, nil
	case dbschema.KindDecimal:
		s := strings.TrimSpace(fmt.Sprint(v))
		if _, ok := new(big.Rat).SetString(s); !ok || strings.ContainsAny(s, "/eE") {
			return nil, fmt.Errorf("must be a number")
		}
		return s, nil
	case dbschema.KindBool:
		switch x := v.(type) {
		case bool:
			return x, nil
		case json.Number:
			if x == "0" || x == "1" {
				return x == "1", nil
			}
		case string:
			switch strings.ToLower(x) {
			case "1", "true":
				return true, nil
			case "0", "false":
				return false, nil
			}
		}
		return nil, fmt.Errorf("must be true or false")
	case dbschema.KindDate:
		return timeString(v, "must be a date like 2024-12-31", "2006-01-02")
	case dbschema.KindDateTime:
		return timeString(v, "must be a date and time like 2024-12-31 23:59", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02T15:04", time.RFC3339, "2006-01-02")
	case dbschema.KindTime:
		return timeString(v, "must be a time like 23:59", "15:04:05", "15:04")
	case dbschema.KindEnum:
		switch x := v.(type) {
		case string:
			return x, nil
		case json.Number:
			if n, err := x.Int64(); err == nil {
				return n, nil
			}
			return x.String(), nil
		}
		return nil, fmt.Errorf("must be one of the choices")
	case dbschema.KindJSON:
		if s, ok := v.(string); ok {
			if !json.Valid([]byte(s)) {
				return nil, fmt.Errorf("must be valid JSON")
			}
			return s, nil
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("must be valid JSON")
		}
		return string(b), nil
	case dbschema.KindBinary:
		return nil, fmt.Errorf("is a file: upload it on its own")
	}
	return v, nil
}

// timeString normalizes a date or time to the first layout, which every
// engine accepts as text.
func timeString(v any, msg string, layouts ...string) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("%s", msg)
	}
	s = strings.TrimSpace(s)
	// A time with its zone ("18:30:16+07", Postgres's timetz) goes as written.
	if timeWithZone.MatchString(s) {
		return s, nil
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.Format(layouts[0]), nil
		}
	}
	return nil, fmt.Errorf("%s", msg)
}

// sameValue compares a request value with an option value from the config
// or the database, which may differ in type (json.Number vs int).
func sameValue(a, b any) bool {
	return fmt.Sprint(a) == fmt.Sprint(b)
}

var timeWithZone = regexp.MustCompile(`^\d{2}:\d{2}(:\d{2}(\.\d+)?)?([+-]\d{2}(:?\d{2})?|Z)$`)
