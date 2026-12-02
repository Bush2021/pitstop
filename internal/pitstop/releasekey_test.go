package pitstop

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"

	"github.com/Bush2021/pitstop/internal/ghrelease"
	"github.com/Bush2021/pitstop/internal/pitstop/pitstoptest"
)

// The fake servers sign with a key of their own, which must not outlive
// them: TestLive checks real releases in the same process.
func TestServersRestoreTheReleaseKey(t *testing.T) {
	t.Run("fake servers", func(t *testing.T) { pitstoptest.NewServers(t) })
	real, _ := base64.StdEncoding.DecodeString("+UiYiNq0o0gzxR3GkYgOTAj6HMD0SwItOKzct0eMOfA=")
	if !ed25519.PublicKey(real).Equal(ghrelease.PublicKey) {
		t.Fatal("the fake servers left their key in place")
	}
}
