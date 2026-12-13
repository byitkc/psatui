package psa

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Condition is a PSA `conditions` expression, e.g. `board/id = 3 and closedFlag = false`.
//
// Build conditions only with the functions in this file: they quote and escape
// values, so user input can never change the shape of the expression. Field
// names and operators come from code, never from user input.
type Condition struct {
	expr     string
	compound bool // an and/or expression that needs parentheses when nested
}

// String returns the expression to send as a query parameter.
func (c Condition) String() string { return c.expr }

// IsZero reports whether c is empty.
func (c Condition) IsZero() bool { return c.expr == "" }

func compare(field, op string, v any) Condition {
	return Condition{expr: field + " " + op + " " + formatValue(v)}
}

// Eq is `field = v`.
func Eq(field string, v any) Condition { return compare(field, "=", v) }

// NotEq is `field != v`.
func NotEq(field string, v any) Condition { return compare(field, "!=", v) }

// Lt is `field < v`.
func Lt(field string, v any) Condition { return compare(field, "<", v) }

// Le is `field <= v`.
func Le(field string, v any) Condition { return compare(field, "<=", v) }

// Gt is `field > v`.
func Gt(field string, v any) Condition { return compare(field, ">", v) }

// Ge is `field >= v`.
func Ge(field string, v any) Condition { return compare(field, ">=", v) }

// Contains is `field contains "s"`.
func Contains(field, s string) Condition { return compare(field, "contains", s) }

// In is `field in (v1, v2, ...)`. With no values it matches nothing
// (`id < 0`; every PSA record has a positive id).
func In(field string, vs ...any) Condition { return inList(field, "in", vs) }

// NotIn is `field not in (v1, v2, ...)`. With no values it is the empty
// condition, which matches everything and is skipped by And/Or.
func NotIn(field string, vs ...any) Condition { return inList(field, "not in", vs) }

func inList(field, op string, vs []any) Condition {
	if len(vs) == 0 {
		// An empty list is not valid PSA syntax; express the same meaning.
		if op == "in" {
			return Condition{expr: "id < 0"}
		}
		return Condition{}
	}
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = formatValue(v)
	}
	return Condition{expr: field + " " + op + " (" + strings.Join(parts, ", ") + ")"}
}

// And joins conditions with `and`, skipping empty ones.
func And(cs ...Condition) Condition { return join("and", cs) }

// Or joins conditions with `or`, skipping empty ones.
func Or(cs ...Condition) Condition { return join("or", cs) }

func join(op string, cs []Condition) Condition {
	parts := make([]string, 0, len(cs))
	for _, c := range cs {
		switch {
		case c.IsZero():
		case c.compound:
			parts = append(parts, "("+c.expr+")")
		default:
			parts = append(parts, c.expr)
		}
	}
	switch len(parts) {
	case 0:
		return Condition{}
	case 1:
		for _, c := range cs {
			if !c.IsZero() {
				return c
			}
		}
	}
	return Condition{expr: strings.Join(parts, " "+op+" "), compound: true}
}

// formatValue renders v as a PSA condition literal. Strings are double-quoted
// with backslash escaping; times are UTC in square brackets. Any other type is
// a programming error.
func formatValue(v any) string {
	switch v := v.(type) {
	case nil:
		return "null"
	case string:
		return quote(v)
	case bool:
		return strconv.FormatBool(v)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case time.Time:
		return "[" + v.UTC().Format("2006-01-02T15:04:05Z") + "]"
	default:
		panic(fmt.Sprintf("psa: unsupported condition value type %T", v))
	}
}

var quoteReplacer = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

func quote(s string) string {
	return `"` + quoteReplacer.Replace(s) + `"`
}
