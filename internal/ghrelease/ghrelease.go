// Package ghrelease finds Chrome++ releases on GitHub, checking each
// update.json against the Ed25519 signature published beside it.
package ghrelease

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const Repo = "Bush2021/chrome_plus"

// Manifest is the asset of every release that describes its archive. It is
// read from github.com, not GitHub's API: unauthenticated API calls share
// 60 an hour per IP, which users behind a shared proxy or NAT run out of.
const Manifest = "update.json"

// Signature is the base64 Ed25519 signature of update.json's raw bytes,
// published beside it. Without it a mirror could swap the manifest and the
// archive together and inject code into Chrome.
const Signature = "update.json.sig"

// PublicKey is the key Chrome++ signs update.json with. Pitstop ships it; a
// test may replace it to sign the manifests its servers serve.
var PublicKey = mustPublicKey("+UiYiNq0o0gzxR3GkYgOTAj6HMD0SwItOKzct0eMOfA=")

func mustPublicKey(s string) ed25519.PublicKey {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize {
		panic(fmt.Sprintf("ghrelease: built-in public key %q is not an Ed25519 key", s))
	}
	return ed25519.PublicKey(b)
}

// SignatureError is a manifest that could not be verified.
type SignatureError struct {
	URL string
	// Missing says the source offered no update.json.sig at all.
	Missing bool
}

func (e *SignatureError) Error() string {
	if e.Missing {
		return "no " + Signature + " for " + e.URL
	}
	return "the signature does not match " + e.URL
}

type Release struct {
	Tag     string
	Archive Asset
}

type Asset struct {
	Name   string
	Size   int64
	SHA256 string
	URL    string
}

// StatusError is GitHub's answer other than 200 OK.
type StatusError struct {
	URL    string
	Status string
}

func (e *StatusError) Error() string { return "GitHub answered " + e.Status + " for " + e.URL }

type Client struct {
	HTTP *http.Client
	// Base is where the repository is, https://github.com unless a test
	// replaces it.
	Base string
}

type manifest struct {
	Version string `json:"version"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
}

func (c *Client) Latest(ctx context.Context) (*Release, error) {
	releases := cmp.Or(c.Base, "https://github.com") + "/" + Repo + "/releases"
	raw, err := c.getBytes(ctx, releases+"/latest/download/"+Manifest)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m.Version == "" || strings.ContainsAny(m.Version, "/\\") || m.Size <= 0 {
		return nil, fmt.Errorf("Chrome++ %s is malformed: %+v", Manifest, m)
	}
	// The signature comes from the release the manifest names. Asking
	// latest/download again can reach another release while one is being
	// published or while a mirror's cache is out of date.
	sigURL := releases + "/download/" + url.PathEscape(m.Version) + "/" + Signature
	sig, err := c.getBytes(ctx, sigURL)
	if err != nil {
		if s, ok := errors.AsType[*StatusError](err); ok && (strings.HasPrefix(s.Status, "404") || strings.HasPrefix(s.Status, "410")) {
			return nil, &SignatureError{URL: sigURL, Missing: true}
		}
		return nil, err
	}
	if err := verify(raw, sig, sigURL); err != nil {
		return nil, err
	}
	if b, err := hex.DecodeString(m.SHA256); err != nil || len(b) != 32 {
		return nil, fmt.Errorf("Chrome++ %s gives no SHA-256 for %s, so it cannot be checked", m.Version, Manifest)
	}
	name := "Chrome++_v" + m.Version + "_x86_x64_arm64.7z"
	return &Release{Tag: m.Version, Archive: Asset{
		Name:   name,
		Size:   m.Size,
		SHA256: strings.ToLower(m.SHA256),
		URL:    releases + "/download/" + url.PathEscape(m.Version) + "/" + url.PathEscape(name),
	}}, nil
}

// verify checks the base64 Ed25519 signature of update.json's raw bytes.
func verify(raw, sig []byte, sigURL string) error {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || len(decoded) != ed25519.SignatureSize || !ed25519.Verify(PublicKey, raw, decoded) {
		return &SignatureError{URL: sigURL}
	}
	return nil
}

// requestTimeout bounds each small request, so that a server or mirror that
// stops answering cannot hold an update check.
var requestTimeout = 30 * time.Second

func (c *Client) getBytes(ctx context.Context, u string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{URL: u, Status: resp.Status}
	}
	return body, nil
}

// Compare orders Chrome++ versions such as "1.18.3" and "1.16.0-alpha.1":
// numbers compare as numbers, and a prerelease sorts before its release.
// A leading "v" is ignored.
func Compare(a, b string) int {
	a, b = strings.TrimPrefix(a, "v"), strings.TrimPrefix(b, "v")
	ac, apre, _ := strings.Cut(a, "-")
	bc, bpre, _ := strings.Cut(b, "-")
	if c := compareDotted(ac, bc); c != 0 {
		return c
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	}
	return compareDotted(apre, bpre)
}

func compareDotted(a, b string) int {
	ap, bp := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(ap), len(bp)) {
		var x, y string
		if i < len(ap) {
			x = ap[i]
		}
		if i < len(bp) {
			y = bp[i]
		}
		xn, xerr := strconv.Atoi(x)
		yn, yerr := strconv.Atoi(y)
		switch {
		case xerr == nil && yerr == nil:
			if xn != yn {
				return cmpInt(xn, yn)
			}
		case x != y:
			return strings.Compare(x, y)
		}
	}
	return 0
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	return 1
}
