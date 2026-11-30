package gui

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Bush2021/mygo-kit"
	"github.com/egoist/mygo/ui"

	"github.com/Bush2021/pitstop/internal/ghrelease"
	"github.com/Bush2021/pitstop/internal/netcfg"
	"github.com/Bush2021/pitstop/internal/pitstop"
	"github.com/Bush2021/pitstop/locales"
)

// mirrorRow is the single mirror address: empty means GitHub itself.
func (a *App) mirrorRow(c *ui.Context) {
	label := locales.NetworkMirrorAddress()
	settingRow(c, "network-mirror", func() {
		ui.Row(c.Key("mirror-address")).Wrap().Gap(8).AlignItems(ui.Center).Transition(kit.RowMotion).Children(func() {
			v := a.netDraft.MirrorBase
			field := ui.TextInput(c.Key("field"), &v).Grow(1).MinWidth(0).Label(label).Placeholder(locales.NetworkMirrorPlaceholder())
			if field.Changed() {
				a.netDraft.MirrorBase = v
				delete(a.netErr, "mirror")
			}
			if ui.PrimaryButton(c.Key("save"), a.saveLabel()).Disabled(a.netSaving).Clicked() {
				a.saveMirror()
			}
		})
		kit.Muted(c, locales.NetworkMirrorHelp())
		a.networkProblem(c, "mirror")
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
	if c.MirrorBase != "" {
		if _, err := netcfg.ParseMirror(c.MirrorBase); err != nil {
			a.netErr["mirror"] = a.problemText(err)
			return
		}
	}
	delete(a.netErr, "mirror")
	if c.MirrorBase == "" {
		if err := a.applyNetwork(c); err != nil {
			a.netErr["mirror"] = err.Error()
		}
		return
	}
	a.netSaving = true
	base := c.GitHubBase()
	go func() {
		err := verifyMirror(context.Background(), a.engine.HTTP, base)
		a.Post(func() {
			a.netSaving = false
			if err != nil {
				a.netErr["mirror"] = a.verifyFailure(err)
				return
			}
			if err := a.applyNetwork(c); err != nil {
				a.netErr["mirror"] = err.Error()
			}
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

func (a *App) applyNetwork(c netcfg.Config) error {
	c = c.Normalize()
	if err := a.SetNetwork(c); err != nil {
		return err
	}
	a.network, a.netDraft = c, c
	a.netLoadErr = nil
	return nil
}

func (a *App) networkProblem(c *ui.Context, field string) {
	if e := a.netErr[field]; e != "" {
		ui.Text(c, e).FontSize(12).TextColor(c.Theme().Danger)
	}
}

// verifyFailure words why the mirror's manifest could not be used, naming
// the mirror's host rather than its full address.
func (a *App) verifyFailure(err error) string {
	if sig, ok := errors.AsType[*ghrelease.SignatureError](err); ok {
		if sig.Missing {
			return locales.NetworkMirrorSignatureMissing()
		}
		return locales.NetworkMirrorSignatureInvalid()
	}
	trouble, host := pitstop.Explain(err)
	var body string
	switch {
	case trouble == pitstop.ServerTrouble && host != "":
		body = locales.ServerBody(host)
	case trouble == pitstop.NetworkTrouble && host != "":
		body = locales.NetworkBody(host)
	case trouble == pitstop.NetworkTrouble:
		body = locales.NetworkBodyNoHost()
	}
	if body != "" {
		return locales.NetworkVerifyFailed() + " " + body
	}
	return locales.NetworkVerifyFailed() + " " + err.Error()
}

func (a *App) problemText(err error) string {
	if problem, ok := errors.AsType[*netcfg.ValidationError](err); ok {
		switch problem.Problem {
		case netcfg.ProblemEmpty:
			return locales.NetworkMirrorEmpty()
		case netcfg.ProblemScheme, netcfg.ProblemURL:
			return locales.NetworkMirrorScheme()
		case netcfg.ProblemHost:
			return locales.NetworkMirrorHost()
		case netcfg.ProblemHTTPS:
			return locales.NetworkMirrorHTTPS()
		case netcfg.ProblemQuery:
			return locales.NetworkMirrorQuery()
		}
	}
	return locales.NetworkMirrorInvalid()
}
