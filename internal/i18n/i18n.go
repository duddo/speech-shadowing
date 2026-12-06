// Package i18n holds the UI languages: their messages and the formatting
// of dates (FR-I18N).
//
// Each language is one message file, <code>.json: a flat JSON object of
// message keys and texts (FR-I18N-08). A text may hold {name} placeholders,
// filled in by T. Adding a file adds a language, with no code changes.
package i18n

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Europe/Rome even where the system has no time zone files
)

// Default is the language used when the browser prefers none of ours
// (FR-I18N-03). Its message file is the reference the others are checked
// against.
const Default = "en"

// Rome is the time zone of every date shown, whatever the language
// (FR-I18N-06, D131).
var Rome = mustLoadLocation("Europe/Rome")

// Keys every message file must have, used by the code itself.
const (
	keyName     = "language.name"   // the language's name in itself, e.g. "Italiano"
	keyMonths   = "format.months"   // 12 month names, separated by spaces
	keyDate     = "format.date"     // placeholders {day} {month} {year}
	keyDateTime = "format.datetime" // the same, plus {hour} {minute}
	keyDecimal  = "format.decimal"  // the decimal separator, e.g. ","
)

var (
	validCode   = regexp.MustCompile(`^[a-z]{2,3}$`)
	placeholder = regexp.MustCompile(`\{(\w+)\}`)
)

// Catalog holds the UI languages.
type Catalog struct {
	byCode map[string]*Lang
	list   []*Lang // sorted by code
}

// Lang is one UI language.
type Lang struct {
	Code string // e.g. "it", the name of its message file
	Name string // in the language itself, e.g. "Italiano"

	messages map[string]string
	params   map[string][]string // message key → its placeholder names, sorted
	months   []string
}

// Load reads the message files in the root of fsys. Every file must have
// exactly the keys of the default language's file, each with the same
// placeholders, so a missing translation stops the app at start-up instead
// of reaching a user.
func Load(fsys fs.FS) (*Catalog, error) {
	files, err := fs.Glob(fsys, "*.json") // sorted
	if err != nil {
		return nil, err
	}
	c := &Catalog{byCode: map[string]*Lang{}}
	for _, file := range files {
		lang, err := loadLang(fsys, file)
		if err != nil {
			return nil, fmt.Errorf("message file %s: %w", file, err)
		}
		c.byCode[lang.Code] = lang
		c.list = append(c.list, lang)
	}
	def, ok := c.byCode[Default]
	if !ok {
		return nil, fmt.Errorf("message file %s.json is missing", Default)
	}
	for _, lang := range c.list {
		if err := sameKeys(def, lang); err != nil {
			return nil, fmt.Errorf("message file %s.json: %w", lang.Code, err)
		}
	}
	return c, nil
}

func loadLang(fsys fs.FS, file string) (*Lang, error) {
	code := strings.TrimSuffix(file, ".json")
	if !validCode.MatchString(code) {
		return nil, fmt.Errorf("the file name must be a lower-case language code, e.g. it.json")
	}
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	var messages map[string]string
	if err := json.Unmarshal(data, &messages); err != nil {
		return nil, err
	}
	for _, key := range []string{keyName, keyMonths, keyDate, keyDateTime, keyDecimal} {
		if _, ok := messages[key]; !ok {
			return nil, fmt.Errorf("missing %q", key)
		}
	}
	months := strings.Fields(messages[keyMonths])
	if len(months) != 12 {
		return nil, fmt.Errorf("%q has %d month names, want 12", keyMonths, len(months))
	}
	params := map[string][]string{}
	for key, text := range messages {
		params[key] = placeholders(text)
	}
	return &Lang{
		Code:     code,
		Name:     messages[keyName],
		messages: messages,
		params:   params,
		months:   months,
	}, nil
}

// sameKeys reports the first difference between lang's keys and def's: a
// key missing or added, or a text with other placeholders.
func sameKeys(def, lang *Lang) error {
	for _, key := range slices.Sorted(maps.Keys(def.messages)) {
		got, ok := lang.params[key]
		if !ok {
			return fmt.Errorf("missing %q", key)
		}
		if want := def.params[key]; !slices.Equal(got, want) {
			return fmt.Errorf("%q has placeholders %v, want %v as in %s.json", key, got, want, Default)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(lang.messages)) {
		if _, ok := def.messages[key]; !ok {
			return fmt.Errorf("%q is not in %s.json", key, Default)
		}
	}
	return nil
}

// placeholders returns the distinct placeholder names in text, sorted.
func placeholders(text string) []string {
	var names []string
	for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
		names = append(names, m[1])
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// Languages returns the UI languages, sorted by code.
func (c *Catalog) Languages() []*Lang {
	return c.list
}

// Lookup returns the language with the given code, if there is one.
func (c *Catalog) Lookup(code string) (*Lang, bool) {
	lang, ok := c.byCode[code]
	return lang, ok
}

// T returns the message with the given key. args are name, value pairs:
// each {name} placeholder in the text is replaced by its value. An unknown
// key or a missing value is an error, so a template with a mistyped key
// fails instead of showing it.
func (l *Lang) T(key string, args ...any) (string, error) {
	text, ok := l.messages[key]
	if !ok {
		return "", fmt.Errorf("unknown message key %q", key)
	}
	if len(args)%2 != 0 {
		return "", fmt.Errorf("message %q: arguments must be name, value pairs", key)
	}
	values := map[string]string{}
	for i := 0; i < len(args); i += 2 {
		values[fmt.Sprint(args[i])] = fmt.Sprint(args[i+1])
	}
	var pairs []string
	for _, name := range l.params[key] {
		v, ok := values[name]
		if !ok {
			return "", fmt.Errorf("message %q: no value for {%s}", key, name)
		}
		pairs = append(pairs, "{"+name+"}", v)
	}
	if len(pairs) == 0 {
		return text, nil
	}
	// One pass, so a value that contains "{name}" is left as it is.
	return strings.NewReplacer(pairs...).Replace(text), nil
}

// Date formats the date of t in Europe/Rome time, e.g. "2 Dec 2026"
// (FR-I18N-06, D131).
func (l *Lang) Date(t time.Time) (string, error) {
	return l.formatTime(keyDate, t)
}

// DateTime formats the date and time of t in Europe/Rome time, e.g.
// "2 Dec 2026, 14:30" (FR-I18N-06, D131).
func (l *Lang) DateTime(t time.Time) (string, error) {
	return l.formatTime(keyDateTime, t)
}

// Decimal formats v with the given number of decimal places, e.g. "1,5"
// in Italian (FR-I18N-06).
func (l *Lang) Decimal(v float64, places int) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', places, 64), ".", l.messages[keyDecimal], 1)
}

func (l *Lang) formatTime(key string, t time.Time) (string, error) {
	t = t.In(Rome)
	return l.T(key,
		"day", t.Day(),
		"month", l.months[t.Month()-1],
		"year", t.Year(),
		"hour", fmt.Sprintf("%02d", t.Hour()),
		"minute", fmt.Sprintf("%02d", t.Minute()),
	)
}

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}
