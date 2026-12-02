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
		`"format.thousands": "."`,
		`"format.months": "1 2 3 4 5 6 7 8 9 10 11 12"`,
		`"format.date": "{day}/{month}/{year}"`,
		`"format.datetime": "{day}/{month}/{year} {hour}:{minute}"`,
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

func TestNegotiate(t *testing.T) {
	c := load(t, fstest.MapFS{"en.json": file("English"), "it.json": file("Italiano")})
	tests := map[string]string{
		"":                                 "en",
		"it":                               "it",
		"it-IT,it;q=0.9,en-US;q=0.8":       "it",
		"en-US,en;q=0.9,it;q=0.8":          "en",
		"fr-FR,fr;q=0.9,it;q=0.8,en;q=0.7": "it", // Italian before English
		"fr-FR,fr;q=0.9,en;q=0.8,it;q=0.7": "en",
		"de":                               "en", // neither: English
		"en;q=0.5,it;q=0.9":                "it", // by q, not by position
		"it;q=0,en":                        "en", // q=0: not Italian
		"IT-it":                            "it",
		"it;q=x":                           "en", // malformed entry skipped
	}
	for header, want := range tests {
		if got := c.Negotiate(header).Code; got != want {
			t.Errorf("Negotiate(%q) = %s, want %s", header, got, want)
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

func TestFormat(t *testing.T) {
	c := load(t, fstest.MapFS{"en.json": file("English")})
	en, _ := c.Lookup("en")

	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1.000", -1234567: "-1.234.567"} {
		if got := en.Number(n); got != want {
			t.Errorf("Number(%d) = %q, want %q", n, got, want)
		}
	}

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
