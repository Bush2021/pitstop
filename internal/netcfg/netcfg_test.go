package netcfg

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(dir)
	if err != nil || !c.IsDefault() {
		t.Fatalf("Load without a file = %+v, %v", c, err)
	}
	want := Config{MirrorBase: "https://mirror.example.com/github/"}
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.MirrorBase != "https://mirror.example.com/github" || got.IsDefault() {
		t.Fatalf("Load = %+v", got)
	}
}

func TestLoadFallsBack(t *testing.T) {
	for name, body := range map[string]string{
		"broken JSON": `{`,
		"plain HTTP":  `{"mirrorBase":"http://mirror.example.com"}`,
		"query":       `{"mirrorBase":"https://mirror.example.com?x=1"}`,
		"no host":     `{"mirrorBase":"https://"}`,
		"not a URL":   `{"mirrorBase":"mirror.example.com"}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, FileName), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			c, err := Load(dir)
			if err == nil {
				t.Fatalf("Load = %+v, no error", c)
			}
			if !c.IsDefault() {
				t.Fatalf("Load = %+v, want the defaults", c)
			}
		})
	}
}

// A file from before the mirror-only settings keeps loading: its unknown
// proxy and source fields are ignored, leaving GitHub itself.
func TestLoadIgnoresOldFields(t *testing.T) {
	dir := t.TempDir()
	body := `{"proxy":"manual","proxyURL":"127.0.0.1:7890","source":"mirror"}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(dir)
	if err != nil || !c.IsDefault() {
		t.Fatalf("Load = %+v, %v", c, err)
	}
}

func TestParseMirror(t *testing.T) {
	for _, tc := range []struct {
		in, scheme, host, path string
		ok                     bool
	}{
		{"https://mirror.example.com", "https", "mirror.example.com", "", true},
		{"https://mirror.example.com/github/", "https", "mirror.example.com", "/github", true},
		{"http://127.0.0.1:8080/github", "http", "127.0.0.1:8080", "/github", true},
		{"http://localhost:8080", "http", "localhost:8080", "", true},
		{"", "", "", "", false},
		{"mirror.example.com", "", "", "", false},
		{"http://mirror.example.com", "", "", "", false},
		{"ftp://mirror.example.com", "", "", "", false},
		{"https://mirror.example.com?x=1", "", "", "", false},
		{"https://mirror.example.com/#f", "", "", "", false},
	} {
		u, err := ParseMirror(tc.in)
		if (err == nil) != tc.ok {
			t.Errorf("ParseMirror(%q) error = %v, want ok %v", tc.in, err, tc.ok)
			continue
		}
		if tc.ok && (u.Scheme != tc.scheme || u.Host != tc.host || u.Path != tc.path) {
			t.Errorf("ParseMirror(%q) = %+v", tc.in, u)
		}
	}
}

func TestGitHubBase(t *testing.T) {
	for _, tc := range []struct {
		cfg  Config
		want string
	}{
		{Config{}, ""},
		{Config{MirrorBase: "https://gh-proxy.org"}, "https://gh-proxy.org/https://github.com"},
		{Config{MirrorBase: "https://gh-proxy.org/"}, "https://gh-proxy.org/https://github.com"},
		{Config{MirrorBase: "https://mirror.example.com/github/"}, "https://mirror.example.com/github"},
	} {
		if got := tc.cfg.GitHubBase(); got != tc.want {
			t.Errorf("GitHubBase(%+v) = %q, want %q", tc.cfg, got, tc.want)
		}
	}
}

func TestRewriteGitHub(t *testing.T) {
	official := Config{}
	u := "https://github.com/Bush2021/chrome_plus/releases/download/1.20.2/Chrome++_v1.20.2.7z"
	if got := official.RewriteGitHub(u); got != u {
		t.Fatalf("official rewrite = %q", got)
	}
	proxy := Config{MirrorBase: "https://gh-proxy.org"}
	if got, want := proxy.RewriteGitHub(u), "https://gh-proxy.org/https://github.com/Bush2021/chrome_plus/releases/download/1.20.2/Chrome++_v1.20.2.7z"; got != want {
		t.Fatalf("GitHub proxy rewrite = %q, want %q", got, want)
	}
	mirror := Config{MirrorBase: "https://mirror.example.com/github"}
	for _, tc := range []struct{ in, want string }{
		{u, "https://mirror.example.com/github/Bush2021/chrome_plus/releases/download/1.20.2/Chrome++_v1.20.2.7z"},
		{"https://github.com/Bush2021/pitstop/releases/latest/download/update-windows-amd64.json?raw=1",
			"https://mirror.example.com/github/Bush2021/pitstop/releases/latest/download/update-windows-amd64.json?raw=1"},
		{"https://github.com/Bush2021/pitstop/a%20b", "https://mirror.example.com/github/Bush2021/pitstop/a%20b"},
		{"https://api.github.com/repos/Bush2021/pitstop/releases", "https://api.github.com/repos/Bush2021/pitstop/releases"},
		{"https://example.com/Bush2021/pitstop", "https://example.com/Bush2021/pitstop"},
		{"http://github.com/Bush2021/pitstop", "http://github.com/Bush2021/pitstop"},
	} {
		if got := mirror.RewriteGitHub(tc.in); got != tc.want {
			t.Errorf("RewriteGitHub(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMirrorHostname(t *testing.T) {
	if got := (Config{}).MirrorHostname(); got != "" {
		t.Errorf("no mirror gives hostname %q", got)
	}
	if got := (Config{MirrorBase: "https://mirror.example.com:8443/github"}).MirrorHostname(); got != "mirror.example.com" {
		t.Errorf("hostname = %q", got)
	}
}
