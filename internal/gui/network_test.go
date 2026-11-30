package gui

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Bush2021/pitstop/internal/ghrelease"
	"github.com/Bush2021/pitstop/internal/install"
	"github.com/Bush2021/pitstop/internal/netcfg"
	"github.com/Bush2021/pitstop/internal/pitstop"
	"github.com/Bush2021/pitstop/internal/pitstop/pitstoptest"
	"github.com/Bush2021/pitstop/locales"
)

// Without an install the Updates group still shows, with the mirror alone.
func TestMirrorShowsWithoutAnInstall(t *testing.T) {
	h := newHarness(t)
	h.click("Settings")
	h.want(locales.GroupUpdates(), locales.NetworkMirrorAddress())
	h.shot("settings-mirror")
}

func TestNetworkSettings(t *testing.T) {
	h := newHarness(t, "156.0.8078.74")
	h.setUp()
	h.click("Settings")
	h.want(locales.NetworkMirrorAddress(), locales.NetworkSave())

	// A plain-HTTP mirror off the loopback is refused without saving.
	h.click(locales.NetworkMirrorAddress())
	h.tt.Type("http://mirror.example.com")
	h.frame()
	h.click(locales.NetworkSave())
	h.want(locales.NetworkMirrorHTTPS())
	if cfg, err := netcfg.Load(h.prefs); err != nil || !cfg.IsDefault() {
		t.Fatalf("an invalid mirror was saved: %+v, %v", cfg, err)
	}

	// The fake server's mirror serves a signed update.json, so saving it
	// verifies and keeps it.
	h.click(locales.NetworkMirrorAddress())
	h.tt.Key(ui.Ctrl, ui.KeyA)
	h.tt.Type(h.s.URL + "/mirror")
	h.frame()
	h.click(locales.NetworkSave())
	h.answer()
	cfg, err := netcfg.Load(h.prefs)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MirrorBase != h.s.URL+"/mirror" || h.engine.GitHub.Base != h.s.URL+"/mirror" {
		t.Fatalf("saved %+v, base %q", cfg, h.engine.GitHub.Base)
	}

	// An empty mirror saves at once and means GitHub itself.
	h.a.netDraft.MirrorBase = ""
	h.frame()
	h.click(locales.NetworkSave())
	cfg, err = netcfg.Load(h.prefs)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.IsDefault() || h.engine.GitHub.Base != h.s.URL {
		t.Fatalf("after clearing the mirror: %+v, base %q", cfg, h.engine.GitHub.Base)
	}
}

// A mirror whose manifest does not verify is not saved.
func TestSaveVerifiesTheMirror(t *testing.T) {
	h := newHarness(t, "156.0.8078.74")
	h.setUp()
	manifest := []byte(`{"version": "1.18.3", "size": 1, "sha256": "bfcca14dd07fc9823a639f4a46b7c53ce11fc86ef1da19eab818c800cf49a159"}`)
	// Signed over different bytes, so the manifest's signature does not match.
	srv := mirrorServer(t, manifest, pitstoptest.Sign([]byte("something else")))

	h.click("Settings")
	h.click(locales.NetworkMirrorAddress())
	h.tt.Type(srv.URL)
	h.frame()
	h.click(locales.NetworkSave())
	h.answer()
	h.want(locales.NetworkMirrorSignatureInvalid())
	h.shot("settings-mirror-signature")
	if cfg, err := netcfg.Load(h.prefs); err != nil || !cfg.IsDefault() {
		t.Fatalf("a mirror that failed its check was saved: %+v, %v", cfg, err)
	}
}

func mirrorServer(t *testing.T, manifest, sig []byte) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/update.json.sig"):
			w.Write(sig)
		case strings.HasSuffix(r.URL.Path, "/update.json"):
			w.Write(manifest)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestErrorCards(t *testing.T) {
	h := newHarness(t, "156.0.8078.74")
	h.setUp()

	// A missing manifest from the official source is a server error with a
	// non-empty body that names its host.
	h.a.opErr = &ghrelease.StatusError{URL: "https://github.com/Bush2021/chrome_plus/update.json", Status: "404 Not Found"}
	h.frame()
	h.want(locales.ServerTitle(), locales.ServerBody("github.com"))

	// A non-network failure uses the plain error card, never a "download"
	// one.
	h.a.opErr = errors.New("installing failed")
	h.frame()
	h.want(locales.ErrorTitle(), "installing failed")
}

func TestMirrorFailureOffersOfficialSource(t *testing.T) {
	h := newHarness(t, "156.0.8078.74")
	h.setUp()
	mirror := netcfg.Config{MirrorBase: "https://mirror.example.com/github"}
	if err := h.a.applyNetwork(mirror); err != nil {
		t.Fatal(err)
	}
	h.a.opErr = &ghrelease.StatusError{URL: "https://mirror.example.com/github/Bush2021/chrome_plus/update.json", Status: "404 Not Found"}
	h.frame()
	h.want(locales.MirrorTroubleTitle(), locales.MirrorTroubleBody("mirror.example.com"), locales.UseOfficialSource())

	h.click(locales.UseOfficialSource())
	h.settle()
	cfg, err := netcfg.Load(h.prefs)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.IsDefault() || h.engine.GitHub.Base != h.s.URL || h.a.opErr != nil {
		t.Fatalf("mirror %+v, base %q, error %v", cfg, h.engine.GitHub.Base, h.a.opErr)
	}
}

func TestBackgroundMirrorFailureOffersOfficialSource(t *testing.T) {
	h := newHarness(t, "156.0.8078.74")
	h.setUp()
	mirror := netcfg.Config{MirrorBase: "https://mirror.example.com/github"}
	if err := h.a.applyNetwork(mirror); err != nil {
		t.Fatal(err)
	}
	h.a.in.State.Failure = &install.Failure{
		What: "Chrome++ Next 1.20.2", Error: "mirror answered 404",
		Trouble: string(pitstop.ServerTrouble), Host: "mirror.example.com",
	}
	h.frame()
	h.want(locales.BackgroundFailed("Chrome++ Next 1.20.2"), locales.MirrorTroubleBody("mirror.example.com"), locales.UseOfficialSource())

	h.click(locales.UseOfficialSource())
	h.settle()
	cfg, err := netcfg.Load(h.prefs)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.IsDefault() || h.a.in.State.Failure != nil {
		t.Fatalf("mirror %+v, failure %+v", cfg, h.a.in.State.Failure)
	}
}

func TestNetworkSettingsWarnWhenTheyCannotBeRead(t *testing.T) {
	h := newHarness(t, "156.0.8078.74")
	h.a.netLoadErr = errors.New("network.json: unexpected end of JSON input")
	h.click("Settings")
	h.want(locales.NetworkLoadFailed(), "unexpected end of JSON input")
}
