// Package web holds the files served or rendered by the app: templates and
// static files, embedded in the executable (D136).
package web

import (
	"embed"
	"io/fs"
)

//go:embed templates
var templates embed.FS

//go:embed static
var static embed.FS

// Templates holds the html/template files.
var Templates = mustSub(templates, "templates")

// Static holds CSS, JavaScript and images, served under /static/.
var Static = mustSub(static, "static")

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
