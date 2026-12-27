package assets

import (
	"embed"
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"sync"

	gcontext "github.com/hmmdlthf/golaravel/pkg/context"
	"github.com/hmmdlthf/golaravel/pkg/router"
)

//go:embed dist/*
var distFS embed.FS

// DistFS returns the embedded file system for GoFilament static assets.
func DistFS() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return distFS
	}
	return sub
}

var scriptWordRe = regexp.MustCompile(`\b(?:word|phrase)\('((?:[^'\\]|\\.)*)'`)

// toastWords are what the buttons and cells of the Go renderers say with
// Filament.notify.
var toastWords = []string{"Copied to clipboard", "Copied", "Link copied", "Updated", "Status saved"}

// ScriptWords are the English texts filament.js shows, for a panel to send
// their translation with a page.
var ScriptWords = sync.OnceValue(func() []string {
	js, _ := fs.ReadFile(DistFS(), "filament.js")
	seen := map[string]bool{}
	var out []string
	add := func(w string) {
		if w != "" && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	for _, m := range scriptWordRe.FindAllStringSubmatch(string(js), -1) {
		add(strings.ReplaceAll(m[1], `\'`, `'`))
	}
	for _, w := range toastWords {
		add(w)
	}
	return out
})

// RegisterRoutes registers the embedded asset routes under the panel asset prefix.
func RegisterRoutes(r *router.Router, prefix string) {
	sub := DistFS()
	fileServer := http.FileServer(http.FS(sub))

	cleanPrefix := strings.TrimRight(prefix, "/")
	pattern := cleanPrefix + "/*filepath"

	r.GET(pattern, func(c *gcontext.Context) error {
		// Strip prefix for file server
		if strings.HasSuffix(c.Request.URL.Path, ".woff2") {
			c.Response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.StripPrefix(cleanPrefix, fileServer).ServeHTTP(&c.Response, c.Request)
		return nil
	})
}
