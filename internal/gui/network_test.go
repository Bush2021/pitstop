package gui

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Bush2021/pitstop/internal/ghrelease"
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
	h.focusMirror()
	h.tt.Type("http://mirror.example.com")
	h.frame()
	h.click(locales.NetworkSave())
	h.want(locales.NetworkMirrorInvalid())
	if cfg, err := netcfg.Load(h.prefs); err != nil || cfg.MirrorBase != "" {
		t.Fatalf("an invalid mirror was saved: %+v, %v", cfg, err)
	}

	// The fake server's mirror serves a signed update.json, so saving it
	// verifies and keeps it.
	h.focusMirror()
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
	h.a.netDraft.Set("")
	h.frame()
	h.click(locales.NetworkSave())
	cfg, err = netcfg.Load(h.prefs)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MirrorBase != "" || h.engine.GitHub.Base != h.s.URL {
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
	h.focusMirror()
	h.tt.Type(srv.URL)
	h.frame()
	h.click(locales.NetworkSave())
	h.answer()
	h.want(locales.NetworkMirrorSignatureInvalid())
	h.shot("settings-mirror-signature")
	if cfg, err := netcfg.Load(h.prefs); err != nil || cfg.MirrorBase != "" {
		t.Fatalf("a mirror that failed its check was saved: %+v, %v", cfg, err)
	}
}

// A check held up by the mirror the user then leaves shows nothing it got
// from there, and checks again through the new one.
func TestMirrorChangedDuringCheck(t *testing.T) {
	t.Run("initial", func(t *testing.T) { changeMirrorDuringCheck(t, false) })
	t.Run("retry", func(t *testing.T) { changeMirrorDuringCheck(t, true) })
}

func changeMirrorDuringCheck(t *testing.T, retry bool) {
	t.Helper()
	h := newHarness(t, "156.0.8078.74")
	h.setUp()
	arrived := make(chan struct{}, 1)
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case arrived <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-time.After(300 * time.Millisecond):
		}
		http.Error(w, "down", http.StatusBadGateway)
	}))
	t.Cleanup(down.Close)
	h.a.applyNetwork(netcfg.Config{MirrorBase: down.URL})
	h.frame()
	waitForRequest := func() {
		t.Helper()
		select {
		case <-arrived:
		case <-time.After(5 * time.Second):
			t.Fatal("the check did not reach the mirror")
		}
	}
	h.click("Check for updates")
	waitForRequest()
	if retry {
		h.settle()
		h.click(locales.TryAgainButton())
		waitForRequest()
	}
	h.a.applyNetwork(netcfg.Config{})
	h.settle()
	if err := h.a.opErr.Peek(); err != nil || !h.a.checked.Peek() {
		t.Errorf("error %v, checked %v", err, h.a.checked.Peek())
	}
}

// focusMirror clicks the mirror field, whose label the row's title repeats.
func (h *harness) focusMirror() {
	h.t.Helper()
	f, ok := h.tt.AccessByRole(ui.RoleTextField, locales.NetworkMirrorAddress())
	if !ok || f.Bounds.W == 0 {
		h.t.Fatalf("no mirror field shows: %+v", f)
	}
	h.tt.ClickAt(ui.Point{X: f.Bounds.X + f.Bounds.W/2, Y: f.Bounds.Y + f.Bounds.H/2})
	h.frame()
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
	h.a.opErr.Set(&ghrelease.StatusError{URL: "https://github.com/Bush2021/chrome_plus/update.json", Status: "404 Not Found"})
	h.frame()
	h.want(locales.ServerTitle(), locales.ServerBody("github.com"))

	// A non-network failure uses the plain error card, never a "download"
	// one.
	h.a.opErr.Set(errors.New("installing failed"))
	h.frame()
	h.want(locales.ErrorTitle(), "installing failed")
}

// An offer found through one source is not downloaded through another.
func TestMirrorChangeDropsOffers(t *testing.T) {
	h := newHarness(t, "156.0.8078.74")
	h.setUp()
	h.a.plusUpdate.Set(&pitstop.PlusUpdate{Release: &ghrelease.Release{Tag: "1.18.4"}})
	h.a.retry = func() {}
	h.a.netDraft.Set(h.s.URL + "/mirror")
	h.a.saveMirror()
	h.answer()
	if h.a.plusUpdate.Peek() != nil || h.a.retry != nil || h.a.network.MirrorBase != h.s.URL+"/mirror" {
		t.Fatalf("offer %v, retry set %v, mirror %q", h.a.plusUpdate.Peek(), h.a.retry != nil, h.a.network.MirrorBase)
	}
}
