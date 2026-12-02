// Package netcfg keeps the mirror GitHub-hosted updates come from. Update
// traffic otherwise follows the system's proxy, TUN and HTTPS_PROXY.
package netcfg

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// FileName is the settings file in Pitstop's prefs folder.
const FileName = "network.json"

// Config is what network.json keeps.
type Config struct {
	// MirrorBase takes the place of https://github.com in update URLs, such
	// as https://gh-proxy.org/https://github.com. Empty means GitHub itself.
	MirrorBase string `json:"mirrorBase,omitempty"`
}

// Normalize trims the mirror address and drops its trailing slash.
func (c Config) Normalize() Config {
	c.MirrorBase = strings.TrimRight(strings.TrimSpace(c.MirrorBase), "/")
	if c.MirrorBase != "" {
		if u, err := ParseMirror(c.MirrorBase); err == nil {
			c.MirrorBase = u.String()
		}
	}
	return c
}

// Validate accepts an empty mirror or a well-formed one.
func (c Config) Validate() error {
	c = c.Normalize()
	if c.MirrorBase == "" {
		return nil
	}
	_, err := ParseMirror(c.MirrorBase)
	return err
}

// ParseMirror reads a mirror address. It must be HTTPS, except on the
// loopback, where a local mirror may be plain HTTP for testing.
func ParseMirror(s string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("the mirror address is not a URL: %w", err)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	switch {
	case u.Hostname() == "":
		return nil, errors.New("the mirror address names no host")
	case u.User != nil:
		// Errors and logs show request URLs whole.
		return nil, errors.New("the mirror address has a user name or password")
	case u.Scheme != "https" && (u.Scheme != "http" || !isLoopback(u.Hostname())):
		return nil, errors.New("the mirror address must use HTTPS")
	case u.RawQuery != "" || u.Fragment != "":
		return nil, errors.New("the mirror address has a query or fragment")
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	return u, nil
}

func isLoopback(host string) bool {
	host = strings.ToLower(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// RewriteGitHub sends a github.com URL through the mirror, when one is in
// use. Other URLs, including api.github.com, stay as they are.
func (c Config) RewriteGitHub(u string) string {
	base := c.Normalize().MirrorBase
	if base == "" {
		return u
	}
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" || !strings.EqualFold(p.Hostname(), "github.com") {
		return u
	}
	out := base + p.EscapedPath()
	if p.RawQuery != "" {
		out += "?" + p.RawQuery
	}
	return out
}

// Transport sends requests for github.com through the mirror, and the rest
// through next. A redirect the mirror answers with stays on the mirror:
// its Location is made absolute against the mirror's URL, not github.com's.
func (c Config) Transport(next http.RoundTripper) http.RoundTripper {
	return &mirrorTransport{cfg: c.Normalize(), next: next}
}

type mirrorTransport struct {
	cfg  Config
	next http.RoundTripper
}

func (t *mirrorTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	u := t.cfg.RewriteGitHub(req.URL.String())
	if u == req.URL.String() {
		return t.next.RoundTrip(req)
	}
	mirrored, err := url.Parse(u)
	if err != nil {
		return nil, err
	}
	r := req.Clone(req.Context())
	r.URL, r.Host = mirrored, ""
	resp, err := t.next.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	if loc, err := resp.Location(); err == nil {
		resp.Header.Set("Location", loc.String())
	}
	return resp, nil
}

// Load reads the settings in dir, Pitstop's prefs folder. No file means no
// mirror; a file that cannot be used means no mirror and an error.
func Load(dir string) (Config, error) {
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", FileName, err)
	}
	if err := c.Validate(); err != nil {
		return Config{}, fmt.Errorf("%s: %w", FileName, err)
	}
	return c.Normalize(), nil
}

// Save writes c to dir, creating the folder, through a temporary file that
// replaces the old one at once.
func Save(dir string, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c.Normalize(), "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+FileName+".*")
	if err != nil {
		return err
	}
	name := f.Name()
	_, err = f.Write(append(b, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(name, filepath.Join(dir, FileName))
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}
