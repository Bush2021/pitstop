package gui

import (
	"context"
	"errors"
	"net/http"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/Bush2021/pitstop/internal/ghrelease"
	"github.com/Bush2021/pitstop/internal/netcfg"
	"github.com/Bush2021/pitstop/internal/pitstop"
	"github.com/Bush2021/pitstop/locales"
)

func (a *App) mirrorRow() {
	label := locales.NetworkMirrorAddress()
	settingRow(func() {
		rowHead(label, locales.NetworkMirrorHelp(), func() {})
		ui.Row().Key("mirror-address").Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(a.netDraft).Keyboard(ui.KeyboardURL).Placeholder(locales.NetworkMirrorPlaceholder()).Key("field").Style(s.Grow(1), s.MinWidth(0)).
				Label(label).Disabled(a.netSaving).OnChange(func() { a.netErr.Set("") })
			ui.PrimaryButton(func() string {
				if a.netSaving.Get() {
					return locales.NetworkSaving()
				}
				return locales.NetworkSave()
			}).Key("save").Disabled(a.netSaving).OnClick(a.saveMirror)
		})
		ui.Show(func() bool { return a.netErr.Get() != "" }, func() {
			ui.Text(a.netErr).Style(fieldError)
		})
	})
}

// saveMirror keeps the address only after the mirror's update.json passes
// its signature check, so a broken or hostile mirror is never saved.
func (a *App) saveMirror() {
	c := a.network
	c.MirrorBase = a.netDraft.Peek()
	c = c.Normalize()
	a.netErr.Set("")
	if c.MirrorBase == "" {
		a.applyNetwork(c)
		return
	}
	if _, err := netcfg.ParseMirror(c.MirrorBase); err != nil {
		a.netErr.Set(locales.NetworkMirrorInvalid())
		return
	}
	a.netSaving.Set(true)
	go func() {
		err := verifyMirror(context.Background(), a.engine.HTTP, c.MirrorBase)
		a.Post(func() {
			a.netSaving.Set(false)
			if err != nil {
				a.netErr.Set(verifyFailure(err))
				return
			}
			a.applyNetwork(c)
		})
	}()
}

// verifyMirror reads Chrome++'s update.json through the mirror and checks its
// signature, which is also what every update check does.
func verifyMirror(ctx context.Context, client *http.Client, base string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	_, err := (&ghrelease.Client{HTTP: client, Base: base}).Latest(ctx)
	return err
}

func (a *App) applyNetwork(c netcfg.Config) {
	if err := a.SetNetwork(c); err != nil {
		a.netErr.Set(err.Error())
		return
	}
	if c.MirrorBase != a.network.MirrorBase {
		// An offer, and its retry, download from where the last check found
		// them.
		a.forgetUpdates()
		a.dismissError()
		if a.checking {
			a.recheck = true
			a.cancel()
		}
	}
	a.network = c
	a.netDraft.Set(c.MirrorBase)
}

// verifyFailure says why the mirror's manifest could not be used.
func verifyFailure(err error) string {
	if sig, ok := errors.AsType[*ghrelease.SignatureError](err); ok {
		if sig.Missing {
			return locales.NetworkMirrorSignatureMissing()
		}
		return locales.NetworkMirrorSignatureInvalid()
	}
	if body := troubleBody(pitstop.Explain(err)); body != "" {
		return locales.NetworkVerifyFailed() + " " + body
	}
	return locales.NetworkVerifyFailed() + " " + err.Error()
}
