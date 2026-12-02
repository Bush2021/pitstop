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
	src := &selfSource{cfg: netcfg.Config{MirrorBase: srv.URL + "/https://github.com"}, client: srv.Client()}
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

func TestSelfSourceOpen(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		io.WriteString(w, "body")
	}))
	defer srv.Close()
	src := &selfSource{cfg: netcfg.Config{MirrorBase: srv.URL + "/https://github.com"}, client: srv.Client()}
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
