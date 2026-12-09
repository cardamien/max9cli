package cmd

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// validatorWith opens the seeded test DB with extra rows.
func validatorWith(t *testing.T, extra ...string) *validatorDB {
	t.Helper()
	c, err := sql.Open("sqlite", seedValidatorDB(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	for _, s := range extra {
		if _, err := c.Exec(s); err != nil {
			t.Fatalf("%v: %s", err, s)
		}
	}
	return newValidatorDB(c)
}

func ports(n int) string {
	var l []string
	for i := 0; i < n; i++ {
		l = append(l, fmt.Sprintf(`{"id":"%d","type":"anything"}`, i))
	}
	return "[" + strings.Join(l, ",") + "]"
}

func objRow(name, module string, in, out int, args string) string {
	return fmt.Sprintf(`INSERT INTO objects VALUES ('%s','%s','%s','%s','%s','[]','[]')`, name, module, ports(in), ports(out), args)
}

// codesFor validates one object A (any text) wired to ezdac~ / from a bang source.
func findingsFor(t *testing.T, v *validatorDB, text string, conns ...[]any) []Finding {
	t.Helper()
	raw, _ := json.Marshal(text)
	s := &Spec{Objects: []SpecObject{
		{Name: "A", Text: raw},
		{Name: "Src", Text: json.RawMessage(`"cycle~ 440"`)},
		{Name: "Dst", Text: json.RawMessage(`"ezdac~"`)},
	}}
	for _, c := range conns {
		s.Connections = append(s.Connections, c)
	}
	return ValidateSpec(s, v, nil)
}

func hasCode(f []Finding, code, where string) bool {
	for _, x := range f {
		if x.Code == code && x.Where == where {
			return true
		}
	}
	return false
}

func TestValidatorArgumentRules(t *testing.T) {
	v := validatorWith(t,
		objRow("join", "max", 2, 1, "[]"), objRow("gate", "max", 2, 1, "[]"), objRow("unjoin", "max", 1, 3, "[]"),
		objRow("select", "max", 2, 2, "[]"), objRow("funnel", "max", 2, 1, "[]"), objRow("spray", "max", 1, 1, "[]"),
		objRow("tapout~", "msp", 1, 1, `[{"name":"initial-delay","description":"one for each delay tap inlet-outlet pair"}]`),
		objRow("wave~", "msp", 3, 1, "[]"))
	cases := []struct {
		text            string
		lastIn, lastOut int
	}{
		{"join 4", 3, 0}, {"join @inlets 3", 2, 0}, {"funnel 6 1", 5, 0},
		{"gate 0", 1, 0}, {"gate 3 1", 1, 2}, {"unjoin 2", 0, 2}, {"spray 8 0 1", 0, 7},
		{"sel 1 2", 2, 2}, {"tapout~ 50 50", 1, 1},
	}
	for _, c := range cases {
		ok := findingsFor(t, v, c.text, []any{"Src", 0, "A", c.lastIn}, []any{"A", c.lastOut, "Dst", 0})
		if hasCode(ok, "E-INLET", fmt.Sprintf("Src:0->A:%d", c.lastIn)) || hasCode(ok, "E-OUTLET", fmt.Sprintf("A:%d->Dst:0", c.lastOut)) {
			t.Errorf("%q: last valid ports refused: %v", c.text, ok)
		}
		bad := findingsFor(t, v, c.text, []any{"Src", 0, "A", c.lastIn + 1}, []any{"A", c.lastOut + 1, "Dst", 0})
		if !hasCode(bad, "E-INLET", fmt.Sprintf("Src:0->A:%d", c.lastIn+1)) || !hasCode(bad, "E-OUTLET", fmt.Sprintf("A:%d->Dst:0", c.lastOut+1)) {
			t.Errorf("%q: one past the last port not refused: %v", c.text, bad)
		}
	}
}

func TestValidatorNestedBadConnection(t *testing.T) {
	v := validatorWith(t)
	s := &Spec{Objects: []SpecObject{{Name: "P", Text: json.RawMessage(`"p sub"`),
		Patcher: &Spec{Connections: [][]any{{"a", "zero", "b", 0}}}}}}
	if f := ValidateSpec(s, v, nil); !hasCode(f, "E-CONN", "P/connections") {
		t.Errorf("nested malformed connection not reported: %v", f)
	}
}
