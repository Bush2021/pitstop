package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"testing"

	"github.com/Bush2021/pitstop/internal/netcfg"
)

func manifestName() string { return "update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json" }

func TestSelfSourceManifestFromMirror(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		io.WriteString(w, `{"version":"1.5.0"}`)
	}))
	defer srv.Close()
	src := &selfSource{cfg: netcfg.Config{MirrorBase: srv.URL}, client: srv.Client()}
	body, err := src.Manifest(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	b, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	want := "/https://github.com/Bush2021/pitstop/releases/latest/download/" + manifestName()
	if path != want || string(b) != `{"version":"1.5.0"}` {
		t.Fatalf("requested %q, body %q", path, b)
	}
}

func TestSelfSourcePrerelease(t *testing.T) {
	var pages, path []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/https://github.com/Bush2021/pitstop/releases/download/v1.6.0-beta.1/"+manifestName() {
			path = append(path, r.URL.Path)
			io.WriteString(w, `{"version":"1.6.0-beta.1"}`)
			return
		}
		pages = append(pages, r.URL.Query().Get("page"))
		if r.URL.Query().Get("page") == "2" {
			json.NewEncoder(w).Encode([]map[string]any{{"tag_name": "v1.6.0-beta.1"}})
			return
		}
		releases := make([]map[string]any, 0, releasesPerPage)
		releases = append(releases,
			map[string]any{"tag_name": "v9.0.0", "draft": true},
			map[string]any{"tag_name": "release-8.0.0"},
			map[string]any{"tag_name": "v1.5.0"},
		)
		for len(releases) < releasesPerPage {
			releases = append(releases, map[string]any{"tag_name": "v0.0.1"})
		}
		json.NewEncoder(w).Encode(releases)
	}))
	defer srv.Close()
	src := &selfSource{
		cfg:    netcfg.Config{MirrorBase: srv.URL},
		api:    srv.URL,
		client: srv.Client(),
	}
	body, err := src.Manifest(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	if got, _ := io.ReadAll(body); string(got) != `{"version":"1.6.0-beta.1"}` {
		t.Fatalf("manifest = %q", got)
	}
	if len(pages) != 2 || pages[0] != "1" || pages[1] != "2" {
		t.Fatalf("API pages = %v", pages)
	}
	if len(path) != 1 || path[0] != "/https://github.com/Bush2021/pitstop/releases/download/v1.6.0-beta.1/"+manifestName() {
		t.Fatalf("manifest requests = %v", path)
	}
}

func TestSelfSourceOpen(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		io.WriteString(w, "body")
	}))
	defer srv.Close()
	src := &selfSource{cfg: netcfg.Config{MirrorBase: srv.URL}, client: srv.Client()}
	for _, u := range []string{
		"https://github.com/Bush2021/pitstop/releases/download/v1.0.0/pitstop-1.0.0-windows-amd64.tar.gz",
		srv.URL + "/plain",
	} {
		body, err := src.Open(context.Background(), u)
		if err != nil {
			t.Fatal(err)
		}
		body.Close()
	}
	if len(paths) != 2 ||
		paths[0] != "/https://github.com/Bush2021/pitstop/releases/download/v1.0.0/pitstop-1.0.0-windows-amd64.tar.gz" ||
		paths[1] != "/plain" {
		t.Fatalf("requests = %v", paths)
	}
}

// The repository selfSource reads is the one mygo.json publishes to.
func TestSelfUpdateRepoMatchesMygoConfig(t *testing.T) {
	b, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Updates struct {
			GitHub string `json:"github"`
		} `json:"updates"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Updates.GitHub != pitstopRepo {
		t.Fatalf("mygo.json publishes to %q, selfSource reads %q", cfg.Updates.GitHub, pitstopRepo)
	}
}
