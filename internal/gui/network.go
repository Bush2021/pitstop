package gui

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Bush2021/pitstop/internal/ghrelease"
	"github.com/Bush2021/pitstop/internal/netcfg"
	"github.com/Bush2021/pitstop/internal/pitstop"
	"github.com/Bush2021/pitstop/locales"
)

func (a *App) mirrorRow(c *ui.Context) {
	label := locales.NetworkMirrorAddress()
	settingRow(c, "network-mirror", func() {
		rowHead(c, label, locales.NetworkMirrorHelp(), func() {})
		ui.Row(c.Key("mirror-address")).Gap(8).AlignItems(ui.Center).Children(func() {
			v := a.netDraft.MirrorBase
			field := ui.TextInput(c.Key("field"), &v).Grow(1).MinWidth(0).Label(label).Placeholder(locales.NetworkMirrorPlaceholder()).Disabled(a.netSaving)
			if field.Changed() {
				a.netDraft.MirrorBase = v
				a.netErr = ""
			}
			if ui.PrimaryButton(c.Key("save"), a.saveLabel()).Disabled(a.netSaving).Clicked() {
				a.saveMirror()
			}
		})
		if a.netErr != "" {
			ui.Text(c, a.netErr).FontSize(12).TextColor(c.Theme().Danger)
		}
	})
}

func (a *App) saveLabel() string {
	if a.netSaving {
		return locales.NetworkSaving()
	}
	return locales.NetworkSave()
}

// saveMirror keeps the address only after the mirror's update.json passes
// its signature check, so a broken or hostile mirror is never saved.
func (a *App) saveMirror() {
	c := a.netDraft.Normalize()
	a.netErr = ""
	if c.MirrorBase == "" {
		a.applyNetwork(c)
		return
	}
	if _, err := netcfg.ParseMirror(c.MirrorBase); err != nil {
		a.netErr = locales.NetworkMirrorInvalid()
		return
	}
	a.netSaving = true
	go func() {
		err := verifyMirror(context.Background(), a.engine.HTTP, c.MirrorBase)
		a.Post(func() {
			a.netSaving = false
			if err != nil {
				a.netErr = verifyFailure(err)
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
		a.netErr = err.Error()
		return
	}
	if c.MirrorBase != a.network.MirrorBase {
		// An offer, and its retry, download from where the last check found
		// them.
		a.chromeUpdate, a.plusUpdate, a.checked = nil, nil, false
		a.opErr, a.retry = nil, nil
	}
	a.network, a.netDraft = c, c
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
