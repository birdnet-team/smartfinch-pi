package web

import (
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

// F-57: the shell comes in the scheme this browser chose (sf_theme cookie),
// so the first frame already has the right colors; without a choice, or with
// an unknown value, both schemes stay tied to the device setting.
func TestShellFollowsThemeCookie(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	if _, err := store.Save(func(cfg *config.Config) error {
		cfg.SetupCompleted = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	ts := httptest.NewServer(NewServer(store, adapter, log.New(io.Discard, "", 0)).Handler())
	defer ts.Close()

	for _, tc := range []struct{ cookie, scheme, light, dark string }{
		{"", "light dark", "(prefers-color-scheme: light)", "(prefers-color-scheme: dark)"},
		{"light", "light", "all", "not all"},
		{"dark", "dark", "not all", "all"},
		{"purple", "light dark", "(prefers-color-scheme: light)", "(prefers-color-scheme: dark)"},
	} {
		req, err := http.NewRequest(http.MethodGet, ts.URL+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.cookie != "" {
			req.AddCookie(&http.Cookie{Name: themeCookieName, Value: tc.cookie})
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		html := string(data)

		if !strings.Contains(html, `class="app-body"`) {
			t.Fatalf("cookie %q: expected the app shell", tc.cookie)
		}
		if strings.Contains(html, themeHeadMarker) {
			t.Errorf("cookie %q: theme marker left in the shell", tc.cookie)
		}
		for _, want := range []string{
			`<meta name="color-scheme" content="` + tc.scheme + `">`,
			`<meta name="theme-color" media="` + tc.light + `" content="` + colorThemeBar + `" data-theme-scheme="light">`,
			`<meta name="theme-color" media="` + tc.dark + `" content="` + colorThemeBarDark + `" data-theme-scheme="dark">`,
			`<link rel="stylesheet" href="/styles/themes/theme-dark.css" media="` + tc.dark + `" data-theme-scheme="dark">`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("cookie %q: shell is missing %s", tc.cookie, want)
			}
		}
	}
}

// theme.js switches the same attributes when the choice changes; if its table
// drifted from themeHead, a live switch would look different from a reload.
func TestThemeJSMatchesThemeHead(t *testing.T) {
	src, err := fs.ReadFile(appAssets, "static/app/theme.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `"`+themeCookieName+`"`) {
		t.Errorf("theme.js does not use the cookie %s", themeCookieName)
	}
	row := regexp.MustCompile(`(\w+): \{ light: "([^"]+)", dark: "([^"]+)", colorScheme: "([^"]+)" \}`)
	rows := row.FindAllStringSubmatch(string(src), -1)
	if len(rows) != 3 {
		t.Fatalf("theme.js MEDIA table: found %d rows, want system/light/dark", len(rows))
	}
	for _, m := range rows {
		theme, light, dark, scheme := m[1], m[2], m[3], m[4]
		head := themeHead(theme)
		for _, want := range []string{
			`<meta name="color-scheme" content="` + scheme + `">`,
			`media="` + light + `" content="` + colorThemeBar + `"`,
			`media="` + dark + `" content="` + colorThemeBarDark + `"`,
			`theme-dark.css" media="` + dark + `"`,
		} {
			if !strings.Contains(head, want) {
				t.Errorf("%s: theme.js has %s, themeHead does not", theme, want)
			}
		}
	}
}
