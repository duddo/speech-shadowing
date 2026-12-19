package web

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// keyLiteral is a quoted string that looks like a message key, e.g.
// "author.error.busy" or "voice.en-GB-f".
var keyLiteral = regexp.MustCompile(`"([a-z_]+(?:\.[a-z0-9_-]+)+)"`)

// staticCall is a template's call of "static" with a file name, e.g.
// {{static "practice.js"}}: a file, not a message key.
var staticCall = regexp.MustCompile(`\{\{static "[^"]*"\}\}`)

// TestMessageKeys checks that every message key the app's Go code and its
// templates name exists in the default language's file. A mistyped key
// would otherwise fail only when its page, or its branch of a page,
// renders. i18n.Load already checks that every language has the same keys.
//
// A quoted string counts as a key when its first part is the first part of
// some key, e.g. "author". Keys built at run time, e.g. "voice.%s", are
// left to the tests that render them.
func TestMessageKeys(t *testing.T) {
	b, err := fs.ReadFile(I18n, "en.json")
	if err != nil {
		t.Fatal(err)
	}
	var messages map[string]string
	if err := json.Unmarshal(b, &messages); err != nil {
		t.Fatal(err)
	}
	prefixes := map[string]bool{}
	for key := range messages {
		prefixes[strings.SplitN(key, ".", 2)[0]] = true
	}

	checked := 0
	check := func(file, text string) {
		text = staticCall.ReplaceAllString(text, "")
		for _, m := range keyLiteral.FindAllStringSubmatch(text, -1) {
			key := m[1]
			if !prefixes[strings.SplitN(key, ".", 2)[0]] {
				continue
			}
			checked++
			if _, ok := messages[key]; !ok {
				t.Errorf("%s: message key %q isn't in en.json", file, key)
			}
		}
	}

	// The Go code of the app, tests left out. The test runs in this
	// package's folder: internal/web.
	for _, root := range []string{"..", filepath.Join("..", "..", "cmd")} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err == nil {
				check(path, string(src))
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	err = fs.WalkDir(Templates, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(Templates, path)
		if err == nil {
			check("templates/"+path, string(src))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 100 { // the scan found next to nothing: it is broken
		t.Errorf("only %d keys found in the code and the templates", checked)
	}
}
