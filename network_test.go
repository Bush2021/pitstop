package main

import (
	"net/http"
	"testing"

	"github.com/Bush2021/pitstop/internal/netcfg"
	"github.com/Bush2021/pitstop/internal/pitstop"
)

func TestApplyNetwork(t *testing.T) {
	engine, err := pitstop.New(t.TempDir(), http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}

	if err := applyNetwork(engine, netcfg.Default()); err != nil {
		t.Fatal(err)
	}
	if engine.GitHub.Base != "" {
		t.Fatalf("default: base %q", engine.GitHub.Base)
	}

	mirror := netcfg.Config{MirrorBase: "https://mirror.example.com/github"}
	if err := applyNetwork(engine, mirror); err != nil {
		t.Fatal(err)
	}
	if engine.GitHub.Base != "https://mirror.example.com/github" {
		t.Fatalf("mirror: base %q", engine.GitHub.Base)
	}

	bad := netcfg.Config{MirrorBase: "http://mirror.example.com"}
	if err := applyNetwork(engine, bad); err == nil {
		t.Fatal("an invalid configuration was applied")
	}
	if engine.GitHub.Base != "https://mirror.example.com/github" {
		t.Fatalf("a failed change left base %q", engine.GitHub.Base)
	}
}
