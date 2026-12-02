package pitstop

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Bush2021/pitstop/internal/pitstop/pitstoptest"
)

func TestSetMirrorBase(t *testing.T) {
	s := pitstoptest.NewServers(t, "156.0.8078.48")
	engine := newEngine(t, s)
	engine.SetMirrorBase("https://mirror.example.com/github")
	if engine.GitHub.Base != "https://mirror.example.com/github" {
		t.Fatalf("GitHub.Base = %q", engine.GitHub.Base)
	}
	engine.SetMirrorBase(s.URL)
	if engine.GitHub.Base != s.URL {
		t.Fatalf("GitHub.Base after restoring = %q", engine.GitHub.Base)
	}
}

type recordingTransport struct {
	base  http.RoundTripper
	mu    sync.Mutex
	paths []string
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.paths = append(r.paths, req.URL.Path)
	r.mu.Unlock()
	return r.base.RoundTrip(req)
}

// The network settings reach both sides of an update: the update server's
// answer and the files it names.
func TestNetworkClientCarriesChecksAndDownloads(t *testing.T) {
	s := pitstoptest.NewServers(t, "156.0.8078.48", "156.0.8078.74")
	engine := newEngine(t, s)
	in := setup(t, engine, "156.0.8078.48")
	rec := &recordingTransport{base: s.Client().Transport}
	client := &http.Client{Transport: rec}
	engine.HTTP = client
	engine.Omaha.HTTP = client
	engine.GitHub.HTTP = client

	u, err := engine.CheckChrome(context.Background(), in)
	if err != nil || u == nil {
		t.Fatalf("CheckChrome = %+v, %v", u, err)
	}
	if _, err := engine.UpdateChrome(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	rec.mu.Lock()
	paths := append([]string(nil), rec.paths...)
	rec.mu.Unlock()
	checked, downloaded := false, false
	for _, p := range paths {
		checked = checked || p == "/update"
		downloaded = downloaded || strings.HasPrefix(p, "/dl/")
	}
	if !checked || !downloaded {
		t.Fatalf("requests = %v", paths)
	}
}

// Chrome++ reads both its manifest and its archive from the mirror, so a
// check that succeeds cannot fail at the download for a different source.
func TestMirrorCarriesChromePlusCheckAndDownload(t *testing.T) {
	s := pitstoptest.NewServers(t, "156.0.8078.48")
	engine := newEngine(t, s)
	in := setup(t, engine, "")
	pitstoptest.WriteChromePlus(t, filepath.Join(in.App(), "version.dll"), "1.18.2")
	in, err := engine.Open()
	if err != nil {
		t.Fatal(err)
	}
	rec := &recordingTransport{base: s.Client().Transport}
	client := &http.Client{Transport: rec}
	engine.HTTP = client
	engine.Omaha.HTTP = client
	engine.GitHub.HTTP = client
	engine.SetMirrorBase(s.URL + "/mirror")

	u, err := engine.CheckChromePlus(context.Background(), in)
	if err != nil || u == nil {
		t.Fatalf("CheckChromePlus = %+v, %v", u, err)
	}
	if !strings.HasPrefix(u.Release.Archive.URL, s.URL+"/mirror/") {
		t.Fatalf("archive URL = %q", u.Release.Archive.URL)
	}
	if _, err := engine.UpdateChromePlus(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	rec.mu.Lock()
	paths := append([]string(nil), rec.paths...)
	rec.mu.Unlock()
	checked, downloaded := false, false
	for _, p := range paths {
		checked = checked || p == "/mirror/Bush2021/chrome_plus/releases/latest/download/update.json"
		downloaded = downloaded || strings.HasPrefix(p, "/mirror/Bush2021/chrome_plus/releases/download/1.18.3/")
	}
	if !checked || !downloaded {
		t.Fatalf("requests = %v", paths)
	}
}
