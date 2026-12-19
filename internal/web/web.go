// Package web holds the files served or rendered by the app: templates,
// static files and message files, embedded in the executable (D136).
package web

import (
	"embed"
	"io/fs"
)

//go:embed templates
var templates embed.FS

//go:embed static
var static embed.FS

//go:embed i18n
var messages embed.FS

//go:embed content
var content embed.FS

// Robots is the robots.txt file, served at /robots.txt (D198).
//
//go:embed robots.txt
var Robots []byte

// Templates holds the html/template files.
var Templates = mustSub(templates, "templates")

// Static holds CSS, JavaScript and images, served under /static/.
var Static = mustSub(static, "static")

// I18n holds the message files, one per UI language (FR-I18N-08).
var I18n = mustSub(messages, "i18n")

// Content holds the long texts of static pages, one file per page and UI
// language, e.g. about.it.html (D91).
var Content = mustSub(content, "content")

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
