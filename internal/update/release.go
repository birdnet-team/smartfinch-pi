package update

import (
	"bufio"
	"context"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// The release server is GitHub: the release workflow (F-71) publishes the
// binaries and SHA256SUMS per tag. The API tells the newest stable release
// (releases/latest skips pre-releases and drafts); the files come from the
// same download URLs install.sh uses. Requests carry nothing about the
// device: no version, no ID, a fixed User-Agent (privacy.md P-1).

const (
	// DefaultRepo is the repository of the official releases.
	DefaultRepo = "birdnet-team/smartfinch-pi"
	// GitHubAPI and GitHubDownloads are the production endpoints.
	GitHubAPI       = "https://api.github.com"
	GitHubDownloads = "https://github.com"

	sumsAsset = "SHA256SUMS"
	userAgent = "smartfinch-pi"

	maxAPIResponse = 1 << 20 // releases/latest is a few KB
	maxSumsSize    = 64 << 10
	// maxBinarySize bounds the download (the binary is about 15 MB).
	maxBinarySize = 200 << 20
)

// Error codes: stable values the UI translates (architecture.md §9.2).
const (
	CodeOffline     = "offline"      // no connection to the release server
	CodeClock       = "clock"        // TLS refused: the Pi's clock is off
	CodeNoRelease   = "no_release"   // no stable release published
	CodeNoBinary    = "no_binary"    // release lacks this architecture or SHA256SUMS
	CodeUnavailable = "unavailable"  // release server answered with an error
	CodeChecksum    = "checksum"     // download differs from SHA256SUMS
	CodeStartFailed = "start_failed" // update unit could not be started
	CodeFailed      = "failed"       // anything else (disk full, …)
)

// Error carries one of the codes above.
type Error struct {
	Code string
	Err  error
}

func (e *Error) Error() string { return e.Code + ": " + e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

func codeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return CodeFailed
}

var repoRe = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

// validRepo accepts GitHub's owner/name form; "." and ".." would walk out of
// the API path.
func validRepo(repo string) bool {
	if !repoRe.MatchString(repo) {
		return false
	}
	for _, part := range strings.Split(repo, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return true
}

// AssetName is the release binary for a platform (see package.sh):
// smartfinch-linux-arm64, smartfinch-linux-armv7 (only GOARM=7 is built).
func AssetName(goos, goarch string) string {
	if goarch == "arm" {
		goarch = "armv7"
	}
	return "smartfinch-" + goos + "-" + goarch
}

// Release is a published release with the download of this architecture.
type Release struct {
	Version     string
	PublishedAt time.Time
	NotesURL    string
	BinaryURL   string // empty: no binary for this architecture
	BinarySize  int64
	SumsURL     string // empty: no SHA256SUMS
}

type releaseClient struct {
	http      *http.Client
	api       string
	downloads string
	repo      string
	asset     string
}

// latest asks for the newest stable release.
func (c *releaseClient) latest(ctx context.Context) (Release, error) {
	var payload struct {
		TagName     string    `json:"tag_name"`
		HTMLURL     string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
		Draft       bool      `json:"draft"`
		Prerelease  bool      `json:"prerelease"`
		Assets      []struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	resp, err := c.get(ctx, c.api+"/repos/"+c.repo+"/releases/latest", "application/vnd.github+json")
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAPIResponse)).Decode(&payload); err != nil {
		return Release{}, &Error{CodeUnavailable, fmt.Errorf("release info: %w", err)}
	}
	// releases/latest never returns these; checked so a changed API cannot
	// slip a pre-release onto stable devices.
	if payload.Draft || payload.Prerelease || !isStable(payload.TagName) {
		return Release{}, &Error{CodeUnavailable, fmt.Errorf("unexpected release %q", payload.TagName)}
	}
	rel := Release{Version: payload.TagName, PublishedAt: payload.PublishedAt}
	if strings.HasPrefix(payload.HTMLURL, "https://") {
		rel.NotesURL = payload.HTMLURL
	}
	base := c.downloads + "/" + c.repo + "/releases/download/" + url.PathEscape(payload.TagName) + "/"
	for _, a := range payload.Assets {
		switch a.Name {
		case c.asset:
			rel.BinaryURL = base + a.Name
			rel.BinarySize = a.Size
		case sumsAsset:
			rel.SumsURL = base + a.Name
		}
	}
	return rel, nil
}

// checksum reads the SHA-256 of asset from the release's SHA256SUMS.
func (c *releaseClient) checksum(ctx context.Context, rel Release) ([]byte, error) {
	resp, err := c.get(ctx, rel.SumsURL, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	sum, err := parseSums(io.LimitReader(resp.Body, maxSumsSize), c.asset)
	if err != nil {
		return nil, &Error{CodeChecksum, err}
	}
	return sum, nil
}

// parseSums finds name in sha256sum output ("<hex>  name" or "<hex> *name").
func parseSums(r io.Reader, name string) ([]byte, error) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != name {
			continue
		}
		sum, err := hex.DecodeString(fields[0])
		if err != nil || len(sum) != 32 {
			return nil, fmt.Errorf("malformed checksum for %s", name)
		}
		return sum, nil
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("%s is not listed in %s", name, sumsAsset)
}

// get performs one request and turns failures into coded errors.
func (c *releaseClient) get(ctx context.Context, rawURL, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, &Error{CodeFailed, err}
	}
	req.Header.Set("User-Agent", userAgent)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &Error{transportCode(err), err}
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound && strings.HasPrefix(rawURL, c.api) {
		return nil, &Error{CodeNoRelease, errors.New("no release published")}
	}
	return nil, &Error{CodeUnavailable, fmt.Errorf("release server answered %s", resp.Status)}
}

// transportCode: a certificate that is "expired or not yet valid" on a Pi
// without RTC usually means its clock is wrong; any other transport failure
// (DNS, no route, timeout, a WLAN login page intercepting TLS) means no usable
// internet connection.
func transportCode(err error) string {
	var certErr x509.CertificateInvalidError
	if errors.As(err, &certErr) && certErr.Reason == x509.Expired {
		return CodeClock
	}
	return CodeOffline
}
