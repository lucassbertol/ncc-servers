package web

import (
	"bytes"
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestStaticFiles(t *testing.T) {
	p := newPanel(t)
	for path, ctype := range map[string]string{
		"/":                         "text/html",
		"/style.css":                "text/css",
		"/icon.svg":                 "image/svg+xml",
		"/app.js":                   "text/javascript",
		"/api.js":                   "text/javascript",
		"/dom.js":                   "text/javascript",
		"/age.js":                   "text/javascript",
		"/settings.js":              "text/javascript",
		"/alerts.js":                "text/javascript",
		"/contact.js":               "text/javascript",
		"/mode.js":                  "text/javascript",
		"/list.js":                  "text/javascript",
		"/add.js":                   "text/javascript",
		"/wall.js":                  "text/javascript",
		"/detail.js":                "text/javascript",
		"/charts.js":                "text/javascript",
		"/login.js":                 "text/javascript",
		"/format.js":                "text/javascript",
		"/layout.js":                "text/javascript",
		"/vendor/uPlot.iife.min.js": "text/javascript",
		"/vendor/uPlot.min.css":     "text/css",
		"/vendor/LICENSE":           "text/plain",
	} {
		w := p.expect(request{method: "GET", path: path}, 200)
		if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, ctype) {
			t.Errorf("%s: %s", path, got)
		}
		if w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s may be cached across upgrades", path)
		}
	}
	for _, path := range []string{"/vendor/", "/vendor", "/nothing.js", "/api/nothing", "/static/app.js"} {
		p.expect(request{method: "GET", path: path}, 404)
	}
}

// The icon in the page head must be one of the files, as the content security
// policy blocks data addresses.
func TestNoDataAddresses(t *testing.T) {
	page, err := fs.ReadFile(staticFiles, "static/index.html")
	if err != nil || bytes.Contains(page, []byte(`"data:`)) {
		t.Fatal("data address in the page", err)
	}
}

// The pages work without internet and never build HTML from text.
func TestStaticRules(t *testing.T) {
	forbidden := regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\(|https?://`)
	files := 0
	err := fs.WalkDir(staticFiles, "static", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(path, "static/vendor/") {
			return err
		}
		files++
		data, err := fs.ReadFile(staticFiles, path)
		// The SVG namespace is a name, not a request.
		data = bytes.ReplaceAll(data, []byte("http://www.w3.org/2000/svg"), nil)
		if found := forbidden.Find(data); found != nil {
			t.Errorf("%s contains %q", path, found)
		}
		return err
	})
	if err != nil || files == 0 {
		t.Fatal(files, err)
	}
}

// Without contact with the panel, neither the cards nor the totals in the
// header may look current.
func TestUnreachableDimsOldNumbers(t *testing.T) {
	css, err := fs.ReadFile(staticFiles, "static/style.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := regexp.MustCompile(`(?m)^([^{}\n]*)\{ opacity: \.45; \}`).FindSubmatch(css)
	if rule == nil {
		t.Fatal("dimming rule not found")
	}
	for _, target := range []string{".unreachable main", ".unreachable .counts"} {
		if !bytes.Contains(rule[1], []byte(target)) {
			t.Errorf("%s is not dimmed", target)
		}
	}
}

// The panel is always dark, whatever the theme of the computer.
func TestAlwaysDark(t *testing.T) {
	read := func(name string) string {
		data, err := fs.ReadFile(staticFiles, "static/"+name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if !strings.Contains(read("index.html"), `<meta name="color-scheme" content="dark">`) {
		t.Error("the page must ask for dark controls before the styles load")
	}
	if !strings.Contains(read("style.css"), "color-scheme: dark;") {
		t.Error("style must declare the dark scheme")
	}
	for _, name := range []string{"style.css", "charts.js", "app.js"} {
		if strings.Contains(read(name), "prefers-color-scheme") {
			t.Errorf("%s still follows the system theme", name)
		}
	}
}
