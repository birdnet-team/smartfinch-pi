package web

import (
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
	"testing"
)

// The webfonts ship in the binary (offline duty): every @font-face source
// must exist in the embedded styles, every embedded font file must be
// referenced, and each family's license travels with its files.
func TestWebfontsAreEmbeddedAndReferenced(t *testing.T) {
	css, err := fs.ReadFile(styleAssets, "static/styles/tokens/font-faces.css")
	if err != nil {
		t.Fatal(err)
	}
	referenced := map[string]bool{}
	for _, m := range regexp.MustCompile(`url\("([^"]+)"\)`).FindAllStringSubmatch(string(css), -1) {
		if strings.Contains(m[1], "://") {
			t.Errorf("font source %q is external; fonts must be embedded", m[1])
			continue
		}
		file := path.Join("static/styles/tokens", m[1])
		if _, err := fs.Stat(styleAssets, file); err != nil {
			t.Errorf("font source %q: %v", m[1], err)
		}
		referenced[file] = true
	}
	files, err := fs.Glob(styleAssets, "static/styles/fonts/*.woff2")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no embedded heading font files")
	}
	for _, f := range files {
		if !referenced[f] {
			t.Errorf("embedded font %s has no @font-face", f)
		}
	}
	for _, f := range files {
		family := strings.SplitN(path.Base(f), "-", 2)[0]
		if _, err := fs.Stat(styleAssets, "static/styles/fonts/OFL-"+family+".txt"); err != nil {
			t.Errorf("license for %s not embedded: %v", family, err)
		}
	}
}

// Go's mime table lacks .woff2 on some systems; the server sets the type and
// a cache lifetime itself.
func TestWebfontServedWithTypeAndCache(t *testing.T) {
	ts := newTestServer(t)
	resp, err := http.Get(ts.URL + "/styles/fonts/comfortaa-latin-wght-normal.woff2")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "font/woff2" {
		t.Errorf("Content-Type %q, want font/woff2", got)
	}
	if got := resp.Header.Get("Cache-Control"); !strings.Contains(got, "max-age=") {
		t.Errorf("Cache-Control %q, want a max-age", got)
	}
	magic := make([]byte, 4)
	if _, err := io.ReadFull(resp.Body, magic); err != nil || string(magic) != "wOF2" {
		t.Errorf("body does not start with the woff2 signature: %q, %v", magic, err)
	}

	css, err := http.Get(ts.URL + "/styles/main.css")
	if err != nil {
		t.Fatal(err)
	}
	defer css.Body.Close()
	if got := css.Header.Get("Cache-Control"); got != "" {
		t.Errorf("stylesheets must stay uncached, got Cache-Control %q", got)
	}
}

// F-82: the shell carries the font choice of this browser from the first
// frame; without a cookie, or with an unknown value, the defaults apply.
func TestShellFollowsFontCookies(t *testing.T) {
	ts := newTestServer(t)
	for _, tc := range []struct{ heading, body, want string }{
		{"", "", `data-heading-font="fraunces" data-body-font="lexend"`},
		{"comfortaa", "system", `data-heading-font="comfortaa" data-body-font="system"`},
		{"andika", "noto", `data-heading-font="fraunces" data-body-font="noto"`},
		{"comic-sans", "<script>", `data-heading-font="fraunces" data-body-font="lexend"`},
	} {
		req, err := http.NewRequest(http.MethodGet, ts.URL+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.heading != "" {
			req.AddCookie(&http.Cookie{Name: headingFontCookieName, Value: tc.heading})
		}
		if tc.body != "" {
			req.AddCookie(&http.Cookie{Name: bodyFontCookieName, Value: tc.body})
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		html := string(data)
		if !strings.Contains(html, `<html lang="de" `+tc.want+`>`) {
			t.Errorf("cookies %q/%q: shell lacks %s", tc.heading, tc.body, tc.want)
		}
		if strings.Contains(html, fontAttrsMarker) {
			t.Errorf("cookies %q/%q: font marker left in the shell", tc.heading, tc.body)
		}
	}
	for _, shell := range []string{appShellHTML, setupShellHTML} {
		if !strings.Contains(shellHTML(shell, appearance{headingFont: "comfortaa"}), `data-heading-font="comfortaa"`) {
			t.Error("a shell has no font attributes")
		}
	}
}

// fonts.js switches the same attributes and cookies live; its lists must
// match the server's, default first, and every choice needs a CSS rule.
func TestFontsJSMatchesServer(t *testing.T) {
	src, err := fs.ReadFile(appAssets, "static/app/fonts.js")
	if err != nil {
		t.Fatal(err)
	}
	css, err := fs.ReadFile(styleAssets, "static/styles/tokens/foundation.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		cookie, attr, dataset string
		options               []string
	}{
		{headingFontCookieName, "heading-font", "headingFont", headingFonts},
		{bodyFontCookieName, "body-font", "bodyFont", bodyFonts},
	} {
		quoted := make([]string, len(c.options))
		for i, o := range c.options {
			quoted[i] = `"` + o + `"`
		}
		want := `cookie: "` + c.cookie + `", attr: "` + c.dataset + `", options: [` + strings.Join(quoted, ", ") + `]`
		if !strings.Contains(string(src), want) {
			t.Errorf("fonts.js lacks %s", want)
		}
		for _, o := range c.options[1:] {
			if !strings.Contains(string(css), `:root[data-`+c.attr+`="`+o+`"]`) {
				t.Errorf("foundation.css has no rule for %s=%s", c.attr, o)
			}
		}
	}
}
