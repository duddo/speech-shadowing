package i18n

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// file returns a message file with the keys every language needs, plus
// extra lines.
func file(name string, extra ...string) *fstest.MapFile {
	lines := append([]string{
		`"language.name": "` + name + `"`,
		`"format.months": "1 2 3 4 5 6 7 8 9 10 11 12"`,
		`"format.date": "{day}/{month}/{year}"`,
		`"format.datetime": "{day}/{month}/{year} {hour}:{minute}"`,
		`"format.decimal": ","`,
	}, extra...)
	return &fstest.MapFile{Data: []byte("{" + strings.Join(lines, ",") + "}")}
}

func load(t *testing.T, fsys fstest.MapFS) *Catalog {
	t.Helper()
	c, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLoadErrors(t *testing.T) {
	tests := map[string]fstest.MapFS{
		"no default language": {"it.json": file("Italiano")},
		"key missing":         {"en.json": file("English", `"a": "x"`), "it.json": file("Italiano")},
		"key added":           {"en.json": file("English"), "it.json": file("Italiano", `"a": "x"`)},
		"other placeholders":  {"en.json": file("English", `"a": "{n} x"`), "it.json": file("Italiano", `"a": "{m} x"`)},
		"name not a code":     {"en.json": file("English"), "Italian.json": file("Italiano")},
		"not JSON":            {"en.json": &fstest.MapFile{Data: []byte("a = 1")}},
	}
	for name, fsys := range tests {
		if _, err := Load(fsys); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestT(t *testing.T) {
	c := load(t, fstest.MapFS{"en.json": file("English", `"hi": "Hi {name}, {n} new"`)})
	en, _ := c.Lookup("en")
	if got, err := en.T("hi", "name", "{n}", "n", 3); err != nil || got != "Hi {n}, 3 new" {
		t.Errorf(`T("hi") = %q, %v; want "Hi {n}, 3 new"`, got, err)
	}
	if _, err := en.T("hi", "name", "Ann"); err == nil {
		t.Error("T with a value missing: no error")
	}
	if _, err := en.T("missing"); err == nil {
		t.Error("T with an unknown key: no error")
	}
}

func TestDateTime(t *testing.T) {
	c := load(t, fstest.MapFS{"en.json": file("English")})
	en, _ := c.Lookup("en")

	tests := map[time.Time]string{
		// Rome is UTC+1 in winter, UTC+2 in summer.
		time.Date(2026, 12, 31, 23, 5, 0, 0, time.UTC): "1/1/2027 00:05",
		time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC):   "1/7/2026 14:00",
	}
	for tm, want := range tests {
		if got, err := en.DateTime(tm); err != nil || got != want {
			t.Errorf("DateTime(%v) = %q, %v; want %q", tm, got, err, want)
		}
	}
}

func TestDecimal(t *testing.T) {
	c := load(t, fstest.MapFS{"en.json": file("English")})
	en, _ := c.Lookup("en")
	if got := en.Decimal(1.5, 1); got != "1,5" {
		t.Errorf("Decimal(1.5, 1) = %q, want 1,5", got)
	}
}
