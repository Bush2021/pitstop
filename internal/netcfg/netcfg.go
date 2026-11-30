// Package netcfg describes where GitHub-hosted updates come from: the mirror,
// or GitHub itself when no mirror is set. Update traffic otherwise follows the
// system's proxy, TUN and HTTPS_PROXY, as it always has.
package netcfg

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// FileName is the settings file in Pitstop's prefs folder.
const FileName = "network.json"

// Config is what network.json keeps. An empty MirrorBase means GitHub itself.
type Config struct {
	// MirrorBase is where GitHub's paths are, such as
	// https://ghproxy.net/https://github.com.
	MirrorBase string `json:"mirrorBase,omitempty"`
}

// Problem tells what is wrong with an address, for callers that word the
// error themselves.
type Problem string

const (
	ProblemEmpty  Problem = "empty"
	ProblemURL    Problem = "url"
	ProblemScheme Problem = "scheme"
	ProblemHost   Problem = "host"
	ProblemQuery  Problem = "query"
	ProblemHTTPS  Problem = "https"
)

// ValidationError is an address that cannot be used.
type ValidationError struct {
	Problem Problem
	Detail  string
}

func (e *ValidationError) Error() string { return e.Detail }

func invalid(p Problem, format string, args ...any) error {
	return &ValidationError{Problem: p, Detail: fmt.Sprintf(format, args...)}
}

// Default is the network Pitstop uses without a settings file: GitHub itself.
func Default() Config { return Config{} }

// Normalize trims the mirror address, drops its trailing slash and tidies it
// into a canonical URL when it is one.
func (c Config) Normalize() Config {
	c.MirrorBase = strings.TrimSpace(c.MirrorBase)
	c.MirrorBase = strings.TrimRight(c.MirrorBase, "/")
	if c.MirrorBase != "" {
		if u, err := ParseMirror(c.MirrorBase); err == nil {
			c.MirrorBase = u.String()
		}
	}
	return c
}

// IsDefault reports whether c leaves updates reading GitHub itself, which is
// what Default gives.
func (c Config) IsDefault() bool {
	return c.Normalize().MirrorBase == ""
}

// Validate reports whether c can be used: an empty mirror is fine, and a set
// one must be well formed.
func (c Config) Validate() error {
	c = c.Normalize()
	if c.MirrorBase == "" {
		return nil
	}
	_, err := ParseMirror(c.MirrorBase)
	return err
}

// ParseMirror reads a mirror's base URL. It must be HTTPS, except on the
// loopback, where a local mirror may be plain HTTP for testing.
func ParseMirror(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, invalid(ProblemEmpty, "the mirror address is empty")
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, invalid(ProblemURL, "the mirror address is not a URL: %v", err)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	switch u.Scheme {
	case "https":
	case "http":
		if !isLoopback(u.Hostname()) {
			return nil, invalid(ProblemHTTPS, "the mirror address must use HTTPS")
		}
	default:
		return nil, invalid(ProblemScheme, "the mirror address uses %q, which is not HTTP or HTTPS", u.Scheme)
	}
	if u.Hostname() == "" {
		return nil, invalid(ProblemHost, "the mirror address names no host")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, invalid(ProblemQuery, "the mirror address has a query or fragment, which a mirror address does not take")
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

// GitHubBase is where GitHub's update paths are: "" for github.com, or the
// mirror's base. A mirror address without a path is a GitHub proxy, so the
// full GitHub URL follows it; a mirror address with a path is a prefix the
// paths follow directly.
func (c Config) GitHubBase() string {
	c = c.Normalize()
	if c.MirrorBase == "" {
		return ""
	}
	u, err := ParseMirror(c.MirrorBase)
	if err != nil {
		return c.MirrorBase
	}
	base := c.MirrorBase
	if u.Path == "" {
		return base + "/https://github.com"
	}
	return base
}

// MirrorHost is the mirror's host and port, "" without a mirror.
func (c Config) MirrorHost() string {
	u := c.mirrorURL()
	if u == nil {
		return ""
	}
	return u.Host
}

// MirrorHostname is the mirror's host without its port, which is how
// errors name a server.
func (c Config) MirrorHostname() string {
	u := c.mirrorURL()
	if u == nil {
		return ""
	}
	return u.Hostname()
}

func (c Config) mirrorURL() *url.URL {
	c = c.Normalize()
	if c.MirrorBase == "" {
		return nil
	}
	u, err := ParseMirror(c.MirrorBase)
	if err != nil {
		return nil
	}
	return u
}

// RewriteGitHub sends a github.com URL through the mirror, when one is in
// use. Other URLs, including api.github.com, stay as they are.
func (c Config) RewriteGitHub(u string) string {
	base := c.GitHubBase()
	if base == "" {
		return u
	}
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" || !strings.EqualFold(p.Hostname(), "github.com") {
		return u
	}
	out := strings.TrimSuffix(base, "/") + p.EscapedPath()
	if p.RawQuery != "" {
		out += "?" + p.RawQuery
	}
	return out
}

// Load reads the settings in dir, Pitstop's prefs folder. No file means the
// defaults; a file that cannot be read or used means the defaults and an
// error that says why.
func Load(dir string) (Config, error) {
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Default(), fmt.Errorf("%s: %w", FileName, err)
	}
	c = c.Normalize()
	if err := c.Validate(); err != nil {
		return Default(), fmt.Errorf("%s: %w", FileName, err)
	}
	return c, nil
}

// Save writes c to dir, creating the folder, through a temporary file that
// replaces the old one at once.
func Save(dir string, c Config) error {
	c = c.Normalize()
	if err := c.Validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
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
