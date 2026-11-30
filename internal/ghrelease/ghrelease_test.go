package ghrelease

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const sum = "bfcca14dd07fc9823a639f4a46b7c53ce11fc86ef1da19eab818c800cf49a159"

// testKey signs this package's fake manifests, and PublicKey is set to its
// public half for the tests.
var testKey ed25519.PrivateKey

func TestMain(m *testing.M) {
	seed := sha256.Sum256([]byte("ghrelease test update.json signing key"))
	testKey = ed25519.NewKeyFromSeed(seed[:])
	PublicKey = testKey.Public().(ed25519.PublicKey)
	os.Exit(m.Run())
}

func sign(manifest []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(testKey, manifest)))
}

// server serves a manifest and its signature the way a release does: under
// latest/download, redirecting to the versioned path.
func server(t *testing.T, manifest string) *httptest.Server {
	return serverWith(t, []byte(manifest), sign([]byte(manifest)))
}

func serverWith(t *testing.T, manifest, sig []byte) *httptest.Server {
	t.Helper()
	const base = "/Bush2021/chrome_plus/releases"
	mux := http.NewServeMux()
	redirect := func(from, to string) {
		mux.HandleFunc("GET "+base+"/latest/download/"+from, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, base+"/download/1.18.3/"+to, http.StatusFound)
		})
	}
	redirect("update.json", "update.json")
	redirect("update.json.sig", "update.json.sig")
	mux.HandleFunc("GET "+base+"/download/1.18.3/update.json", func(w http.ResponseWriter, r *http.Request) {
		w.Write(manifest)
	})
	mux.HandleFunc("GET "+base+"/download/1.18.3/update.json.sig", func(w http.ResponseWriter, r *http.Request) {
		if sig == nil {
			http.NotFound(w, r)
			return
		}
		w.Write(sig)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestLatest(t *testing.T) {
	srv := server(t, `{"version": "1.18.3", "size": 181011, "sha256": "`+strings.ToUpper(sum)+`"}`)
	r, err := (&Client{Base: srv.URL}).Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := Asset{
		Name:   "Chrome++_v1.18.3_x86_x64_arm64.7z",
		Size:   181011,
		SHA256: sum,
		URL:    srv.URL + "/Bush2021/chrome_plus/releases/download/1.18.3/Chrome++_v1.18.3_x86_x64_arm64.7z",
	}
	if r.Tag != "1.18.3" || r.Archive != want {
		t.Errorf("%+v", r)
	}
}

func TestLatestRefuses(t *testing.T) {
	for name, manifest := range map[string]string{
		"no hash":    `{"version": "1.18.3", "size": 181011}`,
		"short hash": `{"version": "1.18.3", "size": 181011, "sha256": "bfcca14d"}`,
		"no size":    `{"version": "1.18.3", "sha256": "` + sum + `"}`,
		"a path":     `{"version": "../1.18.3", "size": 181011, "sha256": "` + sum + `"}`,
	} {
		srv := server(t, manifest)
		if r, err := (&Client{Base: srv.URL}).Latest(context.Background()); err == nil {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// A release without a manifest, such as one published before Pitstop read
// manifests, says so instead of offering nothing.
func TestLatestWithoutAManifest(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	_, err := (&Client{Base: srv.URL}).Latest(context.Background())
	if err == nil || !strings.Contains(err.Error(), "update.json") {
		t.Errorf("Latest = %v", err)
	}
	if s, ok := errors.AsType[*StatusError](err); !ok || !strings.HasPrefix(s.Status, "404") {
		t.Errorf("StatusError = %+v", s)
	}
}

func TestSignature(t *testing.T) {
	good := `{"version": "1.18.3", "size": 181011, "sha256": "` + sum + `"}`
	tampered := `{"version": "1.18.4", "size": 181011, "sha256": "` + sum + `"}`

	t.Run("valid", func(t *testing.T) {
		srv := serverWith(t, []byte(good), sign([]byte(good)))
		if _, err := (&Client{Base: srv.URL}).Latest(context.Background()); err != nil {
			t.Fatalf("a signed manifest was refused: %v", err)
		}
	})
	t.Run("content changed", func(t *testing.T) {
		srv := serverWith(t, []byte(good), sign([]byte(tampered)))
		_, err := (&Client{Base: srv.URL}).Latest(context.Background())
		if s, ok := errors.AsType[*SignatureError](err); !ok || s.Missing {
			t.Fatalf("Latest = %v, want a signature mismatch", err)
		}
	})
	t.Run("signature missing", func(t *testing.T) {
		srv := serverWith(t, []byte(good), nil)
		_, err := (&Client{Base: srv.URL}).Latest(context.Background())
		if s, ok := errors.AsType[*SignatureError](err); !ok || !s.Missing {
			t.Fatalf("Latest = %v, want a missing signature", err)
		}
	})
}

func TestCompare(t *testing.T) {
	ordered := []string{"1.9.9", "1.16.0-alpha.1", "1.16.0-alpha.2", "1.16.0-alpha.10", "1.16.0", "v1.16.1", "1.18.3", "1.18.4", "2.0.0"}
	for i := range ordered {
		for j := range ordered {
			got := Compare(ordered[i], ordered[j])
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
}
