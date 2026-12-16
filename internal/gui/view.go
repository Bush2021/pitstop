package gui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Bush2021/mygo-kit"
	"github.com/Bush2021/mygo-kit/diag"
	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/Bush2021/chrome_update/omaha"
	"github.com/Bush2021/pitstop/assets"
	"github.com/Bush2021/pitstop/internal/ghrelease"
	"github.com/Bush2021/pitstop/internal/ini"
	"github.com/Bush2021/pitstop/internal/install"
	"github.com/Bush2021/pitstop/internal/options"
	"github.com/Bush2021/pitstop/internal/pitstop"
	"github.com/Bush2021/pitstop/locales"
)

type navItem struct {
	id    string
	icon  *ui.SVG
	label func() string
}

var (
	appIcon      = ui.MustParseSVG(assets.Icon)
	searchIcon   = kit.Icon(`<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>`)
	overviewItem = navItem{pageOverview, kit.Icon(`<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>`), locales.PageOverview}
	// plusItems edit chrome++.ini, which takes a save and a Chrome restart.
	plusItems = []navItem{
		{pageTabs, kit.Icon(`<path d="M3 20V7a2 2 0 0 1 2-2h6a2 2 0 0 1 2 2v3h6a2 2 0 0 1 2 2v8"/><path d="M2 20h20"/>`), locales.PageTabs},
		{pageKeyboard, kit.Icon(`<rect x="2" y="6" width="20" height="12" rx="2"/><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M7 14h10"/>`), locales.PageKeyboard},
		{pageStartup, kit.Icon(`<path d="M12 3v9"/><path d="M6.3 6.3a8 8 0 1 0 11.4 0"/>`), locales.PageStartup},
		{pageAdvanced, kit.Icon(`<path d="M4 7h10M18 7h2M4 17h2M10 17h10"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/>`), locales.PageAdvanced},
	}
	// ownItems are Pitstop's own, whose settings apply at once.
	ownItems = []navItem{
		{pageSettings, kit.Icon(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`), locales.PageSettings},
		{pageAbout, kit.Icon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>`), locales.PageAbout},
	}
)

var (
	rowText   = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	cardTitle = s.Of(s.FontSize(16), s.FontWeight(600))
	statusRow = s.Of(s.Gap(12), s.Align(s.Center), s.Margin(4, 0, 0))
	bold      = s.FontWeight(s.Bold)
	danger    = s.TextColor(s.Palette.Danger)
	success   = s.TextColor(s.Palette.Success)
	warning   = s.TextColor(s.Palette.Warning)
	// fieldError and fieldWarning say what is wrong with a field, below it.
	fieldError   = s.Of(s.FontSize(12), danger)
	fieldWarning = s.Of(s.FontSize(12), warning)
	// changedDot marks a setting the draft changes.
	changedDot = s.Of(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Accent))
)

func (a *App) View() {
	kit.Apply()
	c := ui.Current()
	seen := a.toast.Peek().n
	ui.Watch(a.toast.Get, func(t, _ toast) {
		if t.n != seen {
			seen = t.n
			c.Toast(t.text)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, func() {
		if !a.Recording() {
			a.saveKey()
		}
	})
	kit.Shell(a.sidebar, func() {
		ui.Show(func() bool { return a.raw.Get() != nil }, a.rawView, func() {
			ui.Show(func() bool { return a.review.Get() != nil }, a.reviewView, a.pages)
		})
	})
	a.dialogs()
	a.referenceDialog()
}

// pages shows the page chosen, or what a search finds.
func (a *App) pages() {
	ui.DynamicOn(a.page.Get, func(page string) {
		ui.Column().Style(s.Grow(1), s.MinHeight(0), kit.PageEnter).Children(func() {
			ui.DynamicOn(a.query.Get, func(query string) {
				kit.NarrowPage(func() { a.content(page, query) })
			})
		})
	})
	a.pendingBar()
}

func (a *App) sidebar() {
	kit.SidebarHeader(locales.AppTitle(), a.version)
	search := ui.SearchField(a.query).Label(locales.SearchPlaceholder()).Style(s.Margin(0, 10))
	// The text editor and the review find in what they show.
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if a.raw.Peek() == nil && a.review.Peek() == nil && !a.Recording() {
			search.Focus()
		}
	})
	nav := follow(a.page.Get)
	item := func(n navItem) { kit.NavItem(nav, n.id, n.icon, n.label(), nil) }
	ui.Sidebar(nav, func() {
		item(overviewItem)
		ui.SidebarSection("Chrome++ Next", nil, func() {
			for _, n := range plusItems {
				item(n)
			}
		})
		ui.SidebarSection(locales.AppTitle(), nil, func() {
			for _, n := range ownItems {
				item(n)
			}
		})
	}).Style(s.Grow(1), s.Background(s.Transparent)).Label(locales.AppTitle()).OnChange(func() {
		if a.raw.Peek() != nil && !a.applyRaw() {
			nav.Set(a.page.Peek())
			return
		}
		a.page.Set(nav.Peek())
		a.query.Set("")
		a.raw.Set(nil)
	})
}

// follow returns a signal holding what compute returns, for a widget that
// edits a value kept elsewhere: the widget sets the signal as the user
// edits, and the value sets it again as it changes.
func follow[T comparable](compute func() T) *ui.Signal[T] {
	return followFunc(compute, func(a, b T) bool { return a == b })
}

func followFunc[T any](compute func() T, equal func(a, b T) bool) *ui.Signal[T] {
	sig := ui.NewSignalFunc(ui.Untrack(compute), equal)
	ui.WatchFunc(compute, func(v, _ T) { sig.Set(v) }, equal)
	return sig
}

// indexes counts from 0 to n, for rows kept by their place.
func indexes(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// sections shows the items that keys names in panels, one for each run of
// items of a group, under the group's name if it has one. Rows stay while
// their keys do.
func sections(keys func() []string, group func(key string) string, row func(key string)) {
	shown := ui.NewMemoFunc(keys, slices.Equal)
	runs := ui.NewMemoFunc(func() []string {
		var names []string
		for _, k := range shown.Get() {
			if g := group(k); len(names) == 0 || names[len(names)-1] != g {
				names = append(names, g)
			}
		}
		return names
	}, slices.Equal)
	ui.For(runs, func(name string) string { return name }, func(name string) {
		if name != "" {
			kit.Heading(name)
		}
		kit.Panel(func() {
			ui.For(func() []string {
				var run []string
				for _, k := range shown.Get() {
					if group(k) == name {
						run = append(run, k)
					}
				}
				return run
			}, func(k string) string { return k }, row)
		})
	})
}

// groupName is what a heading says over o, "" for none.
func groupName(o options.Option, msgs locales.Messages) string {
	if o.Group == nil {
		return ""
	}
	return o.Group(msgs)
}

// settingRow is a setting as Windows' Settings show one: what it does on
// the left, its control on the right, anything long below them.
func settingRow(body func()) ui.Element {
	return ui.Column().Style(s.Gap(8), s.Padding(12, 16), kit.RowMotion).Children(body)
}

var (
	headRow  = s.Of(s.Wrap(true), s.Gap(16), s.Align(s.Center))
	headText = s.Of(s.Grow(1), s.Gap(2), s.MinWidth(0))
	// headTextHelp leaves the help this much: a control too wide for it
	// goes below it.
	headTextHelp = s.Of(headText, s.Basis(260))
)

func rowHead(label, help string, control func()) {
	ui.Row().Style(headRow).Children(func() {
		text := ui.Column().Style(headText)
		if help != "" {
			text.Style(headTextHelp)
		}
		text.Children(func() {
			ui.Text(label)
			if help != "" {
				kit.Muted(help)
			}
		})
		control()
	})
}

func (a *App) content(page, query string) {
	if strings.TrimSpace(query) != "" {
		a.searchResults(query)
		return
	}
	switch page {
	case pageOverview:
		a.overview()
	case pageTabs:
		a.settings(locales.PageTabs(), options.Tabs)
	case pageKeyboard:
		a.settings(locales.PageKeyboard(), options.Keyboard)
	case pageStartup:
		a.settings(locales.PageStartup(), options.Startup)
	case pageAdvanced:
		a.settings(locales.PageAdvanced(), options.Advanced)
	case pageSettings:
		a.ownSettingsPage()
	case pageAbout:
		a.about()
	}
}

func channelLabel(ch omaha.Channel) string {
	switch ch {
	case omaha.Beta:
		return locales.ChannelBeta()
	case omaha.Dev:
		return locales.ChannelDev()
	case omaha.Canary:
		return locales.ChannelCanary()
	}
	return locales.ChannelStable()
}

func policyLabel(p install.Policy) string {
	switch p {
	case install.Automatic:
		return locales.PolicyAutomatic()
	case install.Ask:
		return locales.PolicyAsk()
	}
	return locales.PolicyOff()
}

func installedToast(name, version string) string { return locales.DoneInstalled(name, version) }

// updatedToast says where an update of name to version ended up.
func updatedToast(name, version string, outcome pitstop.Outcome) string {
	switch outcome {
	case pitstop.Staged:
		return locales.DoneStaged(version)
	case pitstop.Pending:
		return locales.DonePending(name, version)
	}
	return installedToast(name, version)
}

func savedToast(running bool) string {
	if running {
		return locales.SavedToast()
	}
	return locales.SavedToastClosed()
}

func (a *App) overview() {
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		kit.Title(locales.PageOverview()).Style(s.Grow(1))
		ui.Show(func() bool {
			return a.in.Get() != nil && !a.busy.Get() && a.chromeUpdate.Get() == nil && a.plusUpdate.Get() == nil
		}, func() {
			ui.Show(a.checked, func() {
				ui.Button(locales.CheckButton()).OnClick(a.check)
			}, func() {
				ui.PrimaryButton(locales.CheckButton()).Key("check").OnClick(a.check)
			})
		})
	})
	a.operation()
	ui.Show(func() bool { return a.in.Get() == nil }, func() {
		ui.Show(func() bool {
			err := a.openErr.Get()
			return err != nil && !errors.Is(err, install.ErrNotInstalled)
		}, func() {
			kit.Card(func() {
				ui.Text(locales.ErrorTitle()).Style(bold)
				ui.Text(func() string { return errText(a.openErr.Get()) }).Selectable()
			})
		})
		a.setupCard()
	}, a.installed)
}

// errText is err's message, "" for none.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// installed shows the install: what it holds, what is kept and what
// happened to it.
func (a *App) installed() {
	kit.Card(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Column().Style(rowText).Children(func() {
				ui.Text(func() string { return locales.ChromeTitle(a.inst().Chrome) }).Style(cardTitle)
				kit.Muted(func() string {
					in := a.inst()
					return locales.ChromeDetail(channelLabel(in.State.Channel), in.Arch)
				})
			})
			a.startButton()
		})
		ui.Show(func() bool { return a.inst().Unsettled }, func() {
			ui.Text(locales.StatusUnsettled()).Style(warning, s.Margin(4, 0, 0))
		})
		ui.Dynamic(a.chromeStatus)
	})
	kit.Card(func() {
		ui.Dynamic(a.plusStatus)
	})
	kit.Panel(func() {
		settingRow(func() {
			rowHead(locales.InstallFolder(), a.engine.Root, func() {
				ui.Button(locales.OpenButton()).Key("open").OnClick(func() { a.OpenFolder(a.engine.Root) })
			})
		})
	})
	a.keptCard()
	a.activity()
}

// inst is the install shown, an empty one in the moment between the
// install going and the part showing it going too.
func (a *App) inst() *install.Install {
	if in := a.in.Get(); in != nil {
		return in
	}
	return &install.Install{}
}

// chromeStatus says what is up with Chrome's version: an update waiting,
// found, or none.
func (a *App) chromeStatus() {
	in, cu := a.inst(), a.chromeUpdate.Get()
	if in.Staged != "" && (cu == nil || cu.Version == in.Staged) {
		ui.Row().Key("staged").Style(statusRow).Children(func() {
			ui.Text(locales.StatusStaged(in.Staged)).Style(success, s.Grow(1))
			ui.Show(a.running, a.restartUpdateButton)
		})
		return
	}
	if v := in.State.Approved; v != "" && install.CompareVersions(v, in.Chrome) > 0 && (cu == nil || cu.Version == v) {
		ready, _ := a.engine.Downloaded(in)
		a.waiting(v, ready, a.installApproved)
		return
	}
	a.status(cu != nil, func() {
		ui.Text(locales.StatusAvailable(cu.Version, kit.Size(cu.DownloadSize()))).Style(s.Grow(1))
		ui.PrimaryButton(locales.UpdateButton(cu.Version)).Key("update-chrome").Disabled(a.busy).OnClick(a.updateChrome)
	})
}

func (a *App) plusStatus() {
	in, pu := a.inst(), a.plusUpdate.Get()
	ui.Column().Style(s.Gap(2)).Children(func() {
		if in.ChromePlus == "" {
			ui.Text(locales.PlusNotInstalled()).Style(cardTitle)
			return
		}
		ui.Text(locales.PlusTitle(in.ChromePlus)).Style(cardTitle)
		if in.Injection == install.SetDLL {
			kit.Muted(locales.PlusSetDLL(in.ChromePlusDLL))
		} else {
			kit.Muted(locales.PlusVersionDLL())
		}
	})
	if v := in.State.ApprovedPlus; v != "" && (pu == nil || pu.Release.Tag == v) {
		_, ready := a.engine.Downloaded(in)
		a.waiting(v, ready, a.installApprovedPlus)
		return
	}
	a.status(pu != nil, func() {
		ui.Text(locales.StatusAvailable(pu.Release.Tag, kit.Size(pu.Release.Archive.Size))).Style(s.Grow(1))
		label := locales.UpdateButton(pu.Release.Tag)
		if in.ChromePlus == "" {
			label = locales.InstallPlusButton(pu.Release.Tag)
		}
		ui.PrimaryButton(label).Key("update-plus").Disabled(a.busy).OnClick(a.updateChromePlus)
	})
}

func (a *App) startButton() {
	ui.Show(a.running, func() {
		ui.Button(locales.RestartButton()).Key("restart").Disabled(func() bool { return a.busy.Get() || a.elsewhere.Get() }).
			OnClick(func() { a.restartOpen.Set(true) })
	}, func() {
		ui.Button(locales.StartButton()).Key("start").Disabled(a.busy).OnClick(a.startChrome)
	})
}

// status shows an update found by the last check, or that there is none.
// It runs inside a Dynamic, which reads checked.
func (a *App) status(found bool, update func()) {
	if !a.checked.Get() {
		return
	}
	ui.Row().Style(statusRow).Children(func() {
		if found {
			update()
			return
		}
		ui.Text(locales.StatusUpToDate()).Style(success)
	})
}

// operation shows the work going on, or how the last work failed.
func (a *App) operation() {
	ui.Dynamic(func() {
		f := a.failure()
		if f == nil {
			return
		}
		c := ui.Current()
		kit.Card(func() {
			ui.Row().Style(s.Gap(12)).Children(func() {
				ui.Text(locales.BackgroundFailed(f.What)).Style(bold, danger, s.Grow(1))
				kit.Muted(i18n.FormatDate(c.Locale(), f.Time.Local(), i18n.DateOptions{Date: i18n.MediumStyle, Time: i18n.ShortStyle}))
			})
			if body := troubleBody(pitstop.Trouble(f.Trouble), f.Host); body != "" {
				ui.Text(body)
				kit.Muted(f.Error).Selectable()
			} else {
				ui.Text(f.Error).Selectable()
			}
			ui.Row().Children(func() {
				ui.Button(locales.DismissButton()).Key("dismiss-failure").OnClick(a.dismissFailure)
			})
		})
	})
	ui.Dynamic(func() {
		err := a.opErr.Get()
		switch {
		case a.busy.Get():
			a.progressCard()
		case a.elsewhere.Get():
			kit.Card(func() {
				ui.Text(locales.BackgroundBusy()).Style(bold)
				ui.ProgressBar(-1.0).Label(locales.BackgroundBusy())
			})
		case errors.Is(err, pitstop.ErrChromeRunning):
			kit.Card(func() {
				ui.Text(locales.RunningTitle()).Style(bold)
				if r, ok := errors.AsType[*pitstop.RunningError](err); ok && r.Elevated {
					ui.Text(locales.RunningElevatedBody())
				} else {
					ui.Text(locales.RunningBody())
				}
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.PrimaryButton(locales.TryAgainButton()).OnClick(a.tryAgain)
					ui.Button(locales.DismissButton()).OnClick(a.dismissError)
				})
			})
		case explained(err):
			kit.Card(func() {
				trouble, host := pitstop.Explain(err)
				ui.Text(troubleTitle(trouble)).Style(bold, danger)
				ui.Text(troubleBody(trouble, host))
				kit.Muted(err.Error()).Selectable()
				ui.Row().Style(s.Gap(8)).Children(func() {
					if a.retry != nil {
						ui.PrimaryButton(locales.TryAgainButton()).OnClick(a.tryAgain)
					}
					ui.Button(locales.DismissButton()).OnClick(a.dismissError)
				})
			})
		case err != nil:
			kit.Card(func() {
				ui.Text(locales.ErrorTitle()).Style(bold, danger)
				msg := err.Error()
				switch {
				case errors.Is(err, pitstop.ErrBusy):
					msg = locales.BusyBody()
				case errors.Is(err, pitstop.ErrPatched):
					msg = locales.PatchedBody()
				}
				ui.Text(msg).Selectable()
				ui.Row().Children(func() {
					ui.Button(locales.DismissButton()).OnClick(a.dismissError)
				})
			})
		}
	})
}

func (a *App) progressCard() {
	kit.Card(func() {
		phase := func() string { return phaseLabel(a.step.Get().Phase) }
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text(phase).Style(bold, s.Grow(1))
			ui.Button(locales.CancelButton()).Disabled(func() bool { return a.step.Get().Phase == pitstop.Applying }).OnClick(func() {
				if a.cancel != nil {
					a.cancel()
				}
			})
		})
		ui.ProgressBar(func() float64 {
			if st := a.step.Get(); st.Total > 0 {
				return float64(st.Done) / float64(st.Total)
			}
			return -1
		}).Label(phase)
		ui.Show(func() bool { return a.step.Get().Total > 0 }, func() {
			kit.Muted(func() string {
				st := a.step.Get()
				if speed := a.speed.Get(); speed > 0 {
					return locales.ProgressSpeed(kit.Size(st.Done), kit.Size(st.Total), kit.Rate(speed))
				}
				return locales.ProgressBytes(kit.Size(st.Done), kit.Size(st.Total))
			})
		})
	})
}

func (a *App) tryAgain() {
	if a.retry != nil {
		a.retry()
	}
}

func (a *App) dismissError() {
	a.retry = nil
	a.opErr.Set(nil)
}

// explained reports whether err is one the user is told about in plain
// words, which retrying may mend.
func explained(err error) bool {
	t, _ := pitstop.Explain(err)
	return t != ""
}

func troubleTitle(t pitstop.Trouble) string {
	if t == pitstop.ServerTrouble {
		return locales.ServerTitle()
	}
	return locales.NetworkTitle()
}

// troubleBody is what to tell the user instead of the error, or "" when
// the error says it best.
func troubleBody(t pitstop.Trouble, host string) string {
	switch {
	case t == pitstop.NetworkTrouble && host != "":
		return locales.NetworkBody(host)
	case t == pitstop.NetworkTrouble:
		return locales.NetworkBodyNoHost()
	case t == pitstop.ServerTrouble && host != "":
		return locales.ServerBody(host)
	case t == pitstop.ServerTrouble:
		return locales.ServerBodyNoHost()
	}
	return ""
}

func (a *App) failure() *install.Failure {
	in := a.in.Get()
	if in == nil || a.busy.Get() {
		return nil
	}
	return in.State.Failure
}

func phaseLabel(p pitstop.Phase) string {
	switch p {
	case pitstop.Downloading:
		return locales.PhaseDownload()
	case pitstop.Decoding:
		return locales.PhaseDecode()
	case pitstop.Unpacking:
		return locales.PhaseUnpack()
	case pitstop.Verifying:
		return locales.PhaseVerify()
	case pitstop.Diffing:
		return locales.PhaseDiff()
	case pitstop.Applying:
		return locales.PhaseApply()
	case pitstop.Closing:
		return locales.PhaseClose()
	case pitstop.Moving:
		return locales.PhaseMove()
	case pitstop.Deleting:
		return locales.PhaseDelete()
	}
	return locales.PhaseCheck()
}

// restartUpdateButton restarts Chrome, which installs what waits for that.
func (a *App) restartUpdateButton() {
	ui.PrimaryButton(locales.RestartUpdateButton()).Key("restart-update").Disabled(func() bool { return a.busy.Get() || a.elsewhere.Get() }).
		OnClick(func() { a.restartOpen.Set(true) })
}

// waiting shows an update that goes in once Chrome closes, which a restart
// brings about when its download is there. With Chrome closed, whoever was
// to install it is done or failed, so the user can.
func (a *App) waiting(version string, downloaded bool, apply func()) {
	ui.Row().Key(version).Style(statusRow).Children(func() {
		ui.Show(a.running, func() {
			ui.Text(locales.StatusWaiting(version)).Style(s.Grow(1))
			if downloaded {
				a.restartUpdateButton()
			}
		}, func() {
			ui.Text(locales.StatusNotApplied(version)).Style(s.Grow(1))
			ui.PrimaryButton(locales.UpdateNowButton()).Key("install").Disabled(func() bool { return a.busy.Get() || a.elsewhere.Get() }).OnClick(apply)
		})
		ui.Button(locales.SkipVersionButton()).Key("skip").Disabled(a.busy).OnClick(func() {
			a.setState(func(s *install.State) { s.Skip(version) })
		})
	})
}

func (a *App) setupCard() {
	kit.Card(func() {
		ui.Text(locales.SetupTitle()).Style(s.FontSize(16), bold)
		kit.Muted(locales.SetupBody(a.engine.Root)).Selectable()
		channels := make([]string, len(omaha.Channels))
		for i, ch := range omaha.Channels {
			channels[i] = channelLabel(ch)
		}
		rowHead(locales.SetupChannel(), "", func() {
			kit.Segmented("setup-channel", a.setupChannel, channels...).Label(locales.SetupChannel())
		})
		rowHead(locales.SetupArch(), "", func() {
			kit.Segmented("setup-arch", a.setupArch, arches...).Label(locales.SetupArch())
		})
		rowHead(locales.UpdatesPolicy(), locales.UpdatesPolicyHelp(), func() {})
		policyRadios(a.setupPolicy, false, nil)
		ui.Row().Children(func() {
			ui.PrimaryButton(locales.SetupButton()).Key("setup").Disabled(a.busy).OnClick(a.setup)
		})
	})
}

func (a *App) keptCard() {
	kit.Heading(locales.RollbackTitle())
	kit.Card(func() {
		ui.Dynamic(func() {
			a.in.Get() // what is kept changes as the install does
			chrome, okChrome := a.engine.ChromeRollback()
			plus, okPlus := a.engine.ChromePlusRollback()
			if !okChrome && !okPlus {
				if a.inst().State.DiscardReplaced {
					kit.Muted(locales.RollbackOff())
				} else {
					kit.Muted(locales.RollbackNone())
				}
				return
			}
			row := func(label, version, what string, size func() int64) {
				ui.Row().Key(what).Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Text(label).Style(s.Grow(1))
					ui.Show(func() bool { return size() > 0 }, func() {
						kit.Muted(func() string { return kit.Size(size()) })
					})
					ui.Button(locales.SwitchButton(version)).Disabled(a.busy).OnClick(func() {
						a.switching.Set(what)
						a.switchOpen.Set(true)
					})
					ui.Button(locales.DeleteButton()).Disabled(a.busy).OnClick(func() {
						a.deleting.Set(what)
						a.deleteOpen.Set(true)
					})
				})
			}
			if okChrome {
				row(locales.RollbackChrome(chrome), chrome, "chrome", func() int64 { return a.kept.Get().Chrome })
			}
			if okPlus {
				row(locales.RollbackPlus(plus), plus, "chromeplus", func() int64 { return a.kept.Get().Plus })
			}
		})
	})
}

func (a *App) activity() {
	history := func() []install.Event { return a.inst().State.History }
	ui.Row().Style(s.Gap(12), s.Align(s.End)).Children(func() {
		kit.Heading(locales.ActivityTitle()).Style(s.Grow(1))
		ui.Show(func() bool { return len(history()) > 0 }, func() {
			ui.Button(locales.ActivityClear()).Key("clear-activity").Disabled(a.busy).OnClick(func() { a.clearOpen.Set(true) })
		})
	})
	kit.Card(func() {
		ui.Dynamic(func() {
			events := history()
			if len(events) == 0 {
				kit.Muted(locales.ActivityNone())
				return
			}
			locale := ui.Current().Locale()
			for i, e := range events[:min(len(events), 8)] {
				ui.Row().Key(i).Style(s.Gap(12)).Children(func() {
					ui.Text(describe(e)).Style(s.Grow(1))
					kit.Muted(i18n.FormatDate(locale, e.Time.Local(), i18n.DateOptions{Date: i18n.MediumStyle, Time: i18n.ShortStyle}))
				})
			}
		})
	})
}

func describe(e install.Event) string {
	switch e.Kind {
	case install.Installed:
		return locales.EventInstalled(e.To)
	case install.ChromeUpdated:
		return locales.EventChromeUpdated(e.From, e.To)
	case install.ChromeRolledBack:
		return locales.EventChromeSwitched(e.From, e.To)
	case install.PlusUpdated:
		if e.From == "" {
			return locales.EventPlusInstalled(e.To)
		}
		return locales.EventPlusUpdated(e.From, e.To)
	case install.PlusRolledBack:
		return locales.EventPlusSwitched(e.From, e.To)
	case install.KeptDeleted:
		return locales.EventKeptDeleted(e.To)
	case install.SettingsSaved:
		return locales.EventSettingsSaved()
	case install.Recovered:
		return locales.EventRecovered(e.From)
	}
	return string(e.Kind)
}

func (a *App) dialogs() {
	ui.AlertDialog(a.switchOpen, func() string {
		version, _ := a.switchVersions()
		return locales.SwitchTitle(version)
	}, func() string {
		version, current := a.switchVersions()
		if a.switching.Get() == "chrome" && pitstop.Milestone(version) < pitstop.Milestone(current) {
			return locales.SwitchMilestoneBody(version, current)
		}
		return locales.SwitchBody(current)
	}, ui.AlertButton{Label: locales.CancelButton()},
		ui.AlertButton{Label: locales.SwitchConfirm(), OnClick: func() { a.switchTo(a.switching.Peek()) }})
	ui.AlertDialog(a.deleteOpen, func() string {
		if a.deleting.Get() == "chrome" {
			version, _ := a.engine.ChromeRollback()
			return locales.DeleteTitle("Chrome", version)
		}
		version, _ := a.engine.ChromePlusRollback()
		return locales.DeleteTitle("Chrome++ Next", version)
	}, locales.DeleteBody(), ui.AlertButton{Label: locales.CancelButton()},
		ui.AlertButton{Label: locales.DeleteButton(), OnClick: func() { a.deleteKept(a.deleting.Peek()) }})
	ui.AlertDialog(a.restartOpen, locales.RestartTitle(), locales.RestartBody(), ui.AlertButton{Label: locales.CancelButton()},
		ui.AlertButton{Label: locales.RestartConfirm(), OnClick: a.restartChrome})
	ui.AlertDialog(a.clearOpen, locales.ActivityClearTitle(), locales.ActivityClearBody(), ui.AlertButton{Label: locales.CancelButton()},
		ui.AlertButton{Label: locales.ActivityClearConfirm(), OnClick: a.clearActivity})
	ui.AlertDialog(a.moveOpen, locales.MoveTitle(), func() string {
		m := a.move.Get()
		if a.running.Get() {
			return locales.MoveBodyRunning(m.from, m.to)
		}
		return locales.MoveBody(m.from, m.to)
	}, ui.AlertButton{Label: locales.MoveSkip(), OnClick: a.write}, ui.AlertButton{Label: locales.MoveConfirm(), OnClick: a.moveData})
	ui.AlertDialog(a.changedOpen, locales.ChangedOnDiskTitle(), locales.ChangedOnDiskBody(),
		ui.AlertButton{Label: locales.ReloadButton(), OnClick: func() {
			a.loadINI()
			a.raw.Set(nil)
			a.review.Set(nil)
		}},
		ui.AlertButton{Label: locales.OverwriteButton(), OnClick: func() { a.save(true) }})
}

// switchVersions are the version a switch goes to and the one it leaves.
func (a *App) switchVersions() (version, current string) {
	in := a.inst()
	if a.switching.Get() == "chrome" {
		version, _ = a.engine.ChromeRollback()
		return version, in.Chrome
	}
	version, _ = a.engine.ChromePlusRollback()
	return version, in.ChromePlus
}

type readiness int

const (
	editable readiness = iota
	noInstall
	iniError
	iniMissing
)

func (a *App) readiness() readiness {
	switch {
	case a.in.Get() == nil:
		return noInstall
	case a.iniErr.Get() != nil:
		return iniError
	case a.draft.Get() == nil:
		return iniMissing
	}
	return editable
}

// whenEditable shows content while chrome++.ini can be edited, and why it
// can't otherwise.
func (a *App) whenEditable(content func()) {
	ui.DynamicOn(a.readiness, func(r readiness) {
		switch r {
		case noInstall:
			kit.Card(func() { ui.Text(locales.NoInstallBody()) })
		case iniError:
			kit.Card(func() { ui.Text(func() string { return errText(a.iniErr.Get()) }).Selectable() })
		case iniMissing:
			kit.Card(func() {
				ui.Text(locales.IniMissingTitle()).Style(bold)
				ui.Row().Children(func() {
					ui.PrimaryButton(locales.IniCreateButton()).OnClick(a.createINI)
				})
			})
		default:
			content()
		}
	})
}

// optionKey names o among the options.
func optionKey(o options.Option) string { return o.Section + "/" + o.Key }

func (a *App) settings(name string, page options.Page) {
	kit.Title(name)
	a.whenEditable(func() {
		msgs := locales.In(ui.Current().Locale())
		byKey := map[string]options.Option{}
		all := options.OnPage(page)
		for _, o := range all {
			byKey[optionKey(o)] = o
		}
		sections(func() []string {
			var keys []string
			for _, o := range all {
				if a.applies(o) {
					keys = append(keys, optionKey(o))
				}
			}
			return keys
		}, func(k string) string { return groupName(byKey[k], msgs) }, func(k string) { a.optionRow(byKey[k]) })
		switch page {
		case options.Keyboard:
			a.keymapping()
		case options.Advanced:
			ui.Row().Style(s.Margin(8, 0, 0), kit.Flow).Children(func() {
				ui.Button(locales.RawEditButton()).OnClick(a.startRaw)
			})
		}
	})
}

func (a *App) applies(o options.Option) bool {
	return o.Applies == nil || o.Applies(func(key string) string {
		for _, p := range options.All {
			if p.Key == key {
				raw, present := a.draftRaw(p.Section, key)
				return p.Effective(raw, present)
			}
		}
		return ""
	})
}

func (a *App) optionRow(o options.Option) {
	msgs := locales.In(ui.Current().Locale())
	label := o.Label(msgs)
	id := optionKey(o)
	raw := ui.NewMemo(func() string {
		v, _ := a.draftRaw(o.Section, o.Key)
		return v
	})
	value := ui.NewMemo(func() string { return o.Effective(a.draftRaw(o.Section, o.Key)) })
	errText := ui.NewMemo(func() string {
		if o.Kind == options.Hotkey && !options.ValidHotkey(ini.Unquote(raw.Get())) {
			return locales.InvalidHotkey()
		}
		return a.fieldErr.Get()[id]
	})
	row := settingRow(func() {
		// A click on the label works the control, as in a ui.Field.
		var labelClick func()
		ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool {
						before, _ := a.savedRaw(o.Section, o.Key)
						return raw.Get() != before
					}, func() { ui.Box().Style(changedDot) })
					ui.Text(label).Key("label").OnClick(func() {
						if labelClick != nil {
							labelClick()
						}
					})
				})
				if o.Help != nil {
					kit.Muted(o.Help(msgs))
				}
				ui.Show(func() bool { return errText.Get() != "" }, func() {
					ui.Text(errText).Style(fieldError)
				}, func() {
					if o.Kind == options.Hotkey {
						a.hotkeyNote("option/"+o.Key, func() string { return ini.Unquote(raw.Get()) })
					}
				})
			})
			labelClick = a.optionControl(o, label, raw, value)
		})
		if click := a.optionBody(o, label, raw, value); click != nil {
			labelClick = click
		}
	})
	if o.Applies != nil {
		row.Style(s.Padding(12, 16, 12, 40))
	}
}

// optionControl builds what sits at the right of an option's row, and
// returns what a click on the option's label does, if anything.
func (a *App) optionControl(o options.Option, label string, raw, value *ui.Memo[string]) func() {
	msgs := locales.In(ui.Current().Locale())
	var ctrl ui.Element
	switch o.Kind {
	case options.Switch:
		on := follow(func() bool { return value.Get() == "1" })
		set := func() { a.set(o.Section, o.Key, map[bool]string{true: "1", false: "0"}[on.Peek()]) }
		ui.Switch(on, "").Key("control").Label(label).OnChange(set)
		return func() {
			on.Set(!on.Peek())
			set()
		}
	case options.Select:
		labels := make([]string, len(o.Choices))
		for i, ch := range o.Choices {
			labels[i] = ch.Label(msgs)
		}
		chosen := follow(func() int {
			for i, ch := range o.Choices {
				if ch.Value == value.Get() {
					return i
				}
			}
			return 0
		})
		ctrl = kit.Segmented(o.Key, chosen, labels...).Label(label).OnChange(func() {
			a.set(o.Section, o.Key, o.Choices[chosen.Peek()].Value)
		})
	case options.Number:
		v := follow(func() float64 {
			n, _ := strconv.Atoi(value.Get())
			return float64(n)
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ctrl = ui.NumberInput(v, float64(o.Min), float64(o.Max), 50).Key("control").Style(s.Width(140)).Label(label).OnChange(func() {
				a.set(o.Section, o.Key, strconv.Itoa(int(v.Peek())))
			})
			kit.Muted(locales.Milliseconds())
		})
	case options.Hotkey:
		id := "option/" + o.Key
		v := func() string { return ini.Unquote(raw.Get()) }
		var field ui.Element
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return v() != "" }, func() {
				kit.IconButton("clear", closeIcon, locales.HotkeyClear(), "").OnClick(func() { a.set(o.Section, o.Key, "") })
			})
			field = a.hotkeyField(id, label, v, false, func(s string) { a.set(o.Section, o.Key, s) })
		})
		return func() {
			field.Focus(ui.FocusOptions{NoRing: true})
			a.startRecording(id)
		}
	case options.Folder:
		mode := follow(func() int { return folderMode(o, value.Get()) })
		ctrl = kit.Segmented(o.Key, mode, locales.FolderPortable(), locales.FolderChrome(), locales.FolderCustom()).Label(label).OnChange(func() {
			switch mode.Peek() {
			case folderPortable:
				a.set(o.Section, o.Key, o.Default)
			case folderChrome:
				a.set(o.Section, o.Key, "none")
			case folderCustom:
				a.browseFolder(o)
			}
			// The folder picked, if any, comes later.
			mode.Set(folderMode(o, value.Peek()))
		})
	case options.SwitchList:
		ctrl = ui.Button(locales.AddSwitch()).Key("control").OnClick(func() {
			a.switchReference(func(v string) {
				raw, _ := a.draftRaw(o.Section, o.Key)
				if strings.Contains(v, "=") {
					a.focusLine = o.Key
				}
				a.set(o.Section, o.Key, options.JoinSwitches(append(options.SplitSwitches(raw), v)))
			})
		})
	case options.CommandList:
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(locales.AddProgram()).Key("program").OnClick(func() {
				a.browse(func() string { return a.PickProgram(locales.ProgramPick(), locales.ProgramFilter()) }, func(path string) {
					a.addCommand(o, `"`+options.InstallPath(a.in.Peek().App(), path)+`"`)
				})
			})
			ctrl = ui.Button(locales.AddCommand()).Key("control").OnClick(func() {
				a.focusLine = o.Key
				a.adding.Set(o.Key)
			})
		})
	default:
		return nil
	}
	return func() { ctrl.Focus(ui.FocusOptions{NoRing: true}) }
}

// optionBody builds what an option shows below its label, and returns what
// a click on the option's label does, if it takes the click.
func (a *App) optionBody(o options.Option, label string, raw, value *ui.Memo[string]) func() {
	switch o.Kind {
	case options.Folder:
		mode := func() int { return folderMode(o, value.Get()) }
		ui.Show(func() bool { return mode() == folderCustom }, func() {
			ui.Row().Key("path").Style(s.Gap(8), s.Align(s.Center), kit.RowMotion).Children(func() {
				v := follow(raw.Get)
				ui.TextInput(v).Key("field").Style(s.Grow(1), s.MinWidth(0)).Label(label).OnChange(func() {
					a.set(o.Section, o.Key, v.Peek())
				})
				ui.Button(locales.FolderBrowse()).Key("browse").OnClick(func() { a.browseFolder(o) })
			})
		})
		if o.Key == "data_dir" {
			ui.Show(func() bool { return mode() != folderPortable }, func() {
				ui.Text(locales.OptDataDirNote()).Key("note").Style(fieldWarning, kit.RowMotion)
			})
		}
	case options.NameList:
		names := followFunc(func() []string { return options.SplitNames(raw.Get()) }, slices.Equal)
		field := ui.TokenField(names, []string(nil)).Label(label).Placeholder(locales.AddTitle())
		field.Key("names").OnChange(func() { a.set(o.Section, o.Key, options.JoinNames(names.Peek())) })
		return field.Focus
	case options.SwitchList:
		a.lines(o.Key, label, "", func() []string { return options.SplitSwitches(raw.Get()) }, func(list []string) {
			a.set(o.Section, o.Key, options.JoinSwitches(list))
		})
	case options.CommandList:
		a.lines(o.Key, label, locales.CommandPlaceholder(), func() []string {
			shown, _ := a.commands(raw.Get())
			return shown
		}, func(list []string) {
			_, hidden := a.commands(raw.Peek())
			a.set(o.Section, o.Key, options.JoinCommands(append(list, hidden...)))
		})
	}
	return nil
}

// commands splits a launch_on_* value into the user's commands and
// Pitstop's own, which the update policy adds and takes out.
func (a *App) commands(raw string) (shown, hidden []string) {
	for _, cmd := range options.SplitCommands(raw) {
		if a.engine.IsBackground(strings.TrimSpace(cmd)) {
			hidden = append(hidden, cmd)
		} else {
			shown = append(shown, cmd)
		}
	}
	return shown, hidden
}

func (a *App) addCommand(o options.Option, cmd string) {
	raw, _ := a.draftRaw(o.Section, o.Key)
	shown, hidden := a.commands(raw)
	a.set(o.Section, o.Key, options.JoinCommands(append(append(shown, cmd), hidden...)))
}

const (
	folderPortable = iota
	folderChrome
	folderCustom
)

func folderMode(o options.Option, value string) int {
	value = ini.Unquote(value)
	switch {
	case value == "none":
		return folderChrome
	case strings.EqualFold(value, o.Default):
		return folderPortable
	}
	return folderCustom
}

func (a *App) browseFolder(o options.Option) {
	a.browse(func() string { return a.PickFolder(locales.FolderPick(), a.engine.Root) }, func(path string) {
		a.set(o.Section, o.Key, options.InstallPath(a.in.Peek().App(), path))
	})
}

func (a *App) keymapping() {
	kit.Heading(locales.KeymapTitle())
	kvs := ui.NewMemoFunc(func() []ini.KeyValue {
		f := a.draft.Get()
		if f == nil {
			return nil
		}
		kvs := f.Keys("keymapping")
		if a.adding.Get() == mappingRow {
			kvs = append(kvs, ini.KeyValue{})
		}
		return kvs
	}, slices.Equal)
	kit.Card(func() {
		ui.Show(func() bool { return len(kvs.Get()) == 0 }, func() { kit.Muted(locales.KeymapNone()) })
		ui.For(func() []int { return indexes(len(kvs.Get())) }, func(i int) int { return i }, func(i int) {
			a.mapping(i, func() ini.KeyValue {
				if kvs := kvs.Get(); i < len(kvs) {
					return kvs[i]
				}
				return ini.KeyValue{}
			})
		})
		ui.Show(func() bool { return a.fieldErr.Get()["keymapping"] != "" }, func() {
			ui.Text(func() string { return a.fieldErr.Get()["keymapping"] }).Style(fieldError)
		})
		ui.Row().Key("add-row").Style(kit.Flow).Children(func() {
			ui.Button(locales.KeymapAdd()).Key("add").Disabled(func() bool { return a.adding.Get() == mappingRow }).OnClick(func() {
				saved := len(a.draft.Peek().Keys("keymapping"))
				a.adding.Set(mappingRow)
				a.startRecording(sourceField(saved))
			})
		})
	})
}

func sourceField(i int) string { return fmt.Sprintf("keymapping/%d/source", i) }

func targetField(i int) string { return fmt.Sprintf("keymapping/%d/target", i) }

func (a *App) writeMappings(kvs []ini.KeyValue) {
	a.setFieldErr("keymapping", editError(a.draft.Peek().SetKeys("keymapping", kvs)))
	a.draft.Notify()
}

// mapping is a row of [keymapping]. A new row, not in the draft yet, is
// only its source field, and pressing a shortcut there adds it.
func (a *App) mapping(i int, kv func() ini.KeyValue) {
	msgs := locales.In(ui.Current().Locale())
	setSource := func(v string) {
		kvs := a.draft.Peek().Keys("keymapping")
		if i == len(kvs) {
			a.writeMappings(append(kvs, ini.KeyValue{Key: v}))
			a.startRecording(targetField(i))
			return
		}
		kvs[i].Key = v
		a.writeMappings(kvs)
	}
	setTarget := func(v string) {
		kvs := a.draft.Peek().Keys("keymapping")
		kvs[i].Value = v
		a.writeMappings(kvs)
	}
	chooseCommand := func() {
		a.commandReference(func(id string) { setTarget("command:" + id) })
	}
	ui.Column().Style(s.Gap(4), kit.RowMotion).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
			a.hotkeyField(sourceField(i), locales.KeymapSource(), func() string { return kv().Key }, false, setSource)
			ui.Show(func() bool { return kv() != (ini.KeyValue{}) }, func() {
				ui.Text("→").Style(s.TextColor(s.Palette.TextMuted))
				command := func() bool { return strings.HasPrefix(kv().Value, "command:") }
				kind := follow(func() int {
					if command() {
						return 1
					}
					return 0
				})
				kit.Segmented(fmt.Sprintf("keymapping/%d/kind", i), kind, locales.KeymapKindShortcut(), locales.KeymapKindCommand()).
					Label(locales.KeymapTarget()).OnChange(func() {
					if kind.Peek() == 1 {
						setTarget("command:")
						chooseCommand()
					} else {
						setTarget("")
						a.startRecording(targetField(i))
					}
				})
				ui.Show(command, func() {
					ui.Button(func() string { return commandLabel(kv().Value, msgs) }).Key("command").
						Tooltip(func() string { return kv().Value }).OnClick(chooseCommand)
				}, func() {
					a.hotkeyField(targetField(i), locales.KeymapTarget(), func() string { return kv().Value }, true, setTarget)
				})
				ui.Box().Style(s.Grow(1))
				kit.IconButton("remove", trashIcon, locales.ListRemove(), "").OnClick(func() {
					a.writeMappings(slices.Delete(a.draft.Peek().Keys("keymapping"), i, i+1))
				})
			})
		})
		ui.Dynamic(func() {
			kv := kv()
			switch {
			case kv == (ini.KeyValue{}):
			case !validSource(kv.Key):
				ui.Text(locales.InvalidHotkey()).Style(fieldError)
			case kv.Value == "" || kv.Value == "command:":
				kit.Muted(locales.InvalidTarget())
			case !options.ValidTarget(kv.Value):
				ui.Text(locales.InvalidTarget()).Style(fieldError)
			default:
				a.hotkeyNote(sourceField(i), func() string { return kv.Key })
			}
		})
	})
}

func commandLabel(target string, msgs locales.Messages) string {
	id := strings.TrimPrefix(target, "command:")
	if id == "" {
		return locales.KeymapChoose()
	}
	if label, ok := options.CommandLabel(id, msgs); ok {
		return label
	}
	return locales.KeymapCustomCommand(id)
}

// ownSetting is a setting of Pitstop itself, not of chrome++.ini. Its Option
// holds what a search and a heading read.
type ownSetting struct {
	options.Option
	// shows reports whether the setting applies to the install, nil while
	// there is none; nil means it always does.
	shows func(in *install.Install) bool
	row   func()
}

func (a *App) ownSettings() []ownSetting {
	updates := locales.Messages.GroupUpdates
	installed := func(in *install.Install) bool { return in != nil }
	return []ownSetting{
		{options.Option{Key: "language", Label: locales.Messages.LanguageLabel}, nil, a.languageRow},
		{options.Option{Key: "theme", Label: locales.Messages.ThemeLabel}, nil, a.themeRow},
		{options.Option{Key: "channel", Group: updates, Label: locales.Messages.UpdatesChannel, Help: locales.Messages.UpdatesChannelHelp}, installed, a.channelRow},
		{options.Option{Key: "policy", Group: updates, Label: locales.Messages.UpdatesPolicy, Help: locales.Messages.UpdatesPolicyHelp}, installed, a.policyRow},
		{options.Option{Key: "interval", Group: updates, Label: locales.Messages.UpdatesInterval}, func(in *install.Install) bool {
			return in != nil && in.State.Policy != install.Off
		}, a.intervalRow},
		{options.Option{Key: "keep", Group: updates, Label: locales.Messages.UpdatesKeep, Help: locales.Messages.UpdatesKeepHelp}, installed, a.keepRow},
		{options.Option{Key: "diff", Group: updates, Label: locales.Messages.UpdatesDiff, Help: locales.Messages.UpdatesDiffHelp}, installed, a.diffRow},
		{options.Option{Key: "host", Group: updates, Label: locales.Messages.UpdatesHost}, installed, a.hostRow},
		{options.Option{Key: "network-mirror", Group: updates, Label: locales.Messages.NetworkMirrorAddress, Help: locales.Messages.NetworkMirrorHelp}, nil, a.mirrorRow},
	}
}

// ownKeys names the settings in list that apply to the install.
func (a *App) ownKeys(list []ownSetting) []string {
	in := a.in.Get()
	var keys []string
	for _, s := range list {
		if s.shows == nil || s.shows(in) {
			keys = append(keys, s.Key)
		}
	}
	return keys
}

func ownByKey(list []ownSetting) map[string]ownSetting {
	m := map[string]ownSetting{}
	for _, s := range list {
		m[s.Key] = s
	}
	return m
}

func (a *App) ownSettingsPage() {
	kit.Title(locales.PageSettings())
	msgs := locales.In(ui.Current().Locale())
	list := a.ownSettings()
	byKey := ownByKey(list)
	sections(func() []string { return a.ownKeys(list) }, func(k string) string { return groupName(byKey[k].Option, msgs) },
		func(k string) { byKey[k].row() })
}

func (a *App) languageRow() {
	tags := append([]string{""}, locales.Catalog.Languages()...)
	labels := make([]string, len(tags))
	for i, tag := range tags {
		labels[i] = locales.LanguageSystem()
		if tag != "" {
			labels[i] = i18n.Autonym(tag)
		}
	}
	chosen := ui.NewSignal(max(slices.Index(tags, a.Language), 0))
	label := locales.LanguageLabel()
	settingRow(func() {
		rowHead(label, "", func() {
			kit.Segmented("language", chosen, labels...).Label(label).OnChange(func() {
				a.Language = tags[chosen.Peek()]
				a.SetLanguage(a.Language)
			})
		})
	})
}

func (a *App) themeRow() {
	names := []string{"", ThemeLight, ThemeDark}
	chosen := ui.NewSignal(max(slices.Index(names, a.Theme), 0))
	label := locales.ThemeLabel()
	settingRow(func() {
		rowHead(label, "", func() {
			kit.Segmented("theme", chosen, locales.ThemeSystem(), locales.ThemeLight(), locales.ThemeDark()).Label(label).OnChange(func() {
				a.Theme = names[chosen.Peek()]
				a.SetTheme(a.Theme)
			})
		})
	})
}

func (a *App) keepRow() {
	label := locales.UpdatesKeep()
	settingRow(func() {
		rowHead(label, locales.UpdatesKeepHelp(), func() {
			on := follow(func() bool { return !a.state().DiscardReplaced })
			ui.Switch(on, "").Key("control").Label(label).Disabled(a.busy).OnChange(func() { a.setKeep(on.Peek()) })
		})
	})
}

// diffRow drops the updates found so far: a check with the kept package
// can offer a differential update instead.
func (a *App) diffRow() {
	label := locales.UpdatesDiff()
	settingRow(func() {
		rowHead(label, locales.UpdatesDiffHelp(), func() {
			on := follow(func() bool { return a.state().DiffUpdates })
			ui.Switch(on, "").Key("control").Label(label).Disabled(a.busy).OnChange(func() {
				v := on.Peek()
				a.setState(func(s *install.State) { s.DiffUpdates = v })
			})
		})
	})
}

func (a *App) hostRow() {
	hosts := append([]string{""}, install.DownloadHosts...)
	labels := append([]string{locales.HostAutomatic()}, install.DownloadHosts...)
	chosen := follow(func() int { return max(slices.Index(hosts, a.state().DownloadHost), 0) })
	label := locales.UpdatesHost()
	settingRow(func() {
		rowHead(label, "", func() {
			kit.Segmented("host", chosen, labels...).Label(label).OnChange(func() {
				host := hosts[chosen.Peek()]
				a.setState(func(s *install.State) { s.DownloadHost = host })
			})
		})
	})
}

func (a *App) channelRow() {
	labels := make([]string, len(omaha.Channels))
	for i, ch := range omaha.Channels {
		labels[i] = channelLabel(ch)
	}
	chosen := follow(func() int { return max(slices.Index(omaha.Channels, a.state().Channel), 0) })
	label := locales.UpdatesChannel()
	settingRow(func() {
		rowHead(label, locales.UpdatesChannelHelp(), func() {
			kit.Segmented("channel", chosen, labels...).Label(label).OnChange(func() {
				ch := omaha.Channels[chosen.Peek()]
				a.setState(func(s *install.State) {
					s.Channel = ch
					s.Approved = ""
				})
			})
		})
	})
}

func (a *App) policyRow() {
	label := locales.UpdatesPolicy()
	managed := func() bool { return a.inst().ManagesUpdates }
	settingRow(func() {
		rowHead(label, locales.UpdatesPolicyHelp(), func() {})
		ui.Show(func() bool { return !managed() }, func() {
			ui.Text(locales.UpdatesPolicyNeedsPlus()).Style(warning)
		})
		chosen := follow(func() install.Policy { return a.state().Policy })
		policyRadios(chosen, func() bool { return !managed() }, func(p install.Policy) {
			a.setPolicy(p)
			// A policy that failed to apply shows the one in force.
			chosen.Set(a.state().Policy)
		})
	})
}

// policyRadios chooses an update policy into chosen; changed, unless nil,
// runs as the user chooses one.
func policyRadios[V ui.BoolValue](chosen *ui.Signal[install.Policy], disabled V, changed func(install.Policy)) {
	ui.RadioGroup(func() {
		for _, p := range install.Policies {
			r := ui.Radio(chosen, p, policyLabel(p)).Disabled(disabled)
			if changed != nil {
				r.OnChange(func() { changed(p) })
			}
		}
	}).Key("control").Style(s.Gap(6)).Label(locales.UpdatesPolicy())
}

func (a *App) intervalRow() {
	labels := []string{locales.IntervalHourly(), locales.IntervalThreeHours(), locales.IntervalDaily()}
	chosen := follow(func() int {
		return max(slices.Index(install.CheckHours, cmp.Or(a.state().CheckHours, install.DefaultCheckHours)), 0)
	})
	label := locales.UpdatesInterval()
	settingRow(func() {
		rowHead(label, "", func() {
			kit.Segmented("interval", chosen, labels...).Label(label).OnChange(func() {
				a.setCheckHours(install.CheckHours[chosen.Peek()])
			})
		})
	})
}

// searchLangs are the languages a search matches in: all of Pitstop's, so a
// setting can be found by its name in any of them.
func searchLangs() []locales.Messages {
	var langs []locales.Messages
	for _, tag := range locales.Catalog.Languages() {
		langs = append(langs, locales.In(tag))
	}
	return langs
}

func (a *App) searchResults(query string) {
	kit.Title(locales.SearchResults(query))
	langs := searchLangs()
	list := a.ownSettings()
	var matching []ownSetting
	for _, s := range list {
		if s.Matches(query, langs...) {
			matching = append(matching, s)
		}
	}
	byKey := ownByKey(matching)
	own := ui.NewMemoFunc(func() []string { return a.ownKeys(matching) }, slices.Equal)
	var found []options.Option
	for _, o := range options.All {
		if o.Matches(query, langs...) {
			found = append(found, o)
		}
	}
	ui.Show(func() bool { return len(own.Get()) > 0 }, func() {
		kit.Panel(func() {
			ui.For(own, func(k string) string { return k }, func(k string) { byKey[k].row() })
		})
	})
	if len(found) == 0 {
		ui.Show(func() bool { return len(own.Get()) == 0 }, func() {
			kit.Empty(searchIcon, locales.SearchNone(query), "", func() {
				ui.Button(locales.SearchClear()).OnClick(func() { a.query.Set("") })
			})
		})
		return
	}
	a.whenEditable(func() {
		kit.Panel(func() {
			for _, o := range found {
				a.optionRow(o)
			}
		})
	})
}

func (a *App) pendingBar() {
	n := ui.NewMemo(a.pending)
	ui.Show(func() bool { return n.Get() > 0 }, func() {
		ui.Column().Key("pending").Style(s.Background(s.Palette.Surface), kit.RowMotion).Children(func() {
			ui.Divider()
			ui.Column().Style(s.Padding(12, kit.PageSide), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Width(s.Fill), s.MaxWidth(kit.ContentWidth)).Children(func() {
					ui.Column().Style(rowText).Children(func() {
						ui.Text(func() string { return locales.PendingCount(n.Get()) }).Style(s.FontWeight(600))
						kit.Muted(locales.PendingHint())
					})
					ui.Button(locales.ReviewButton()).OnClick(a.startReview)
					ui.Button(locales.DiscardButton()).Disabled(a.busy).OnClick(a.discard)
					ui.PrimaryButton(locales.SaveButton()).Key("save").Tooltip("Ctrl+S").
						Disabled(func() bool { return a.invalid() || a.busy.Get() }).OnClick(func() { a.save(false) })
				})
			})
		})
	})
}

func (a *App) reviewView() {
	ui.Shortcut(0, ui.KeyEscape, func() { a.review.Set(nil) })
	ui.Column().Style(kit.TopPadding(kit.PageSide, 8, kit.PageSide), s.Gap(4)).Children(func() {
		kit.Title(locales.ReviewTitle())
		kit.Muted(locales.ReviewDetail(a.iniPath, a.draft.Peek().Encoding().String())).Selectable()
	})
	editor.DiffView(a.review.Peek()).Style(s.Grow(1), s.Width(s.Fill))
	ui.Row().Style(s.Gap(12), s.Padding(12, 32), s.Justify(s.End)).Children(func() {
		ui.Button(locales.BackButton()).OnClick(func() { a.review.Set(nil) })
		ui.PrimaryButton(locales.SaveButton()).Key("save").Tooltip("Ctrl+S").Disabled(a.invalid).OnClick(func() { a.save(false) })
	})
}

func (a *App) rawView() {
	ui.Shortcut(0, ui.KeyEscape, a.endRaw)
	ui.Row().Style(kit.TopPadding(kit.PageSide, 8, kit.PageSide), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1)).Children(func() {
			kit.Title(locales.RawTitle())
			kit.Muted(a.iniPath).Selectable()
		})
		ui.PrimaryButton(locales.DoneButton()).Key("done").OnClick(a.endRaw)
	})
	ui.Show(func() bool { return a.rawErr.Get() != nil }, func() {
		ui.Text(func() string { return errText(a.rawErr.Get()) }).Style(danger, s.Padding(0, 32))
	})
	editor.View(a.raw.Peek()).Style(s.Grow(1), s.Width(s.Fill))
}

// diagnostics describes Pitstop and the install for a bug report, without
// the folder it is in.
func (a *App) diagnostics() string {
	fields := []diag.Field{{Name: "Language", Value: cmp.Or(a.Language, "system")}}
	if in := a.in.Peek(); in != nil {
		fields = append(fields,
			diag.Field{Name: "Chrome", Value: in.Chrome + " " + in.Arch},
			diag.Field{Name: "Chrome++", Value: cmp.Or(strings.TrimSpace(in.ChromePlus+" "+string(in.Injection)), "none")},
			diag.Field{Name: "Updates", Value: fmt.Sprintf("channel %q, policy %q", in.State.Channel, in.State.Policy)},
		)
	} else {
		fields = append(fields, diag.Field{Name: "Chrome", Value: "not installed"})
	}
	fields = append(fields, diag.Field{Name: "Mirror", Value: strconv.FormatBool(a.network.MirrorBase != "")})
	return diag.Report("Pitstop", a.version, true, fields...)
}

func (a *App) about() {
	kit.Title(locales.PageAbout())
	ui.Row().Style(s.Gap(16), s.Align(s.Center), s.Padding(8, 0, 12)).Children(func() {
		ui.Image(appIcon).Style(s.Width(64), s.Height(64), s.NoShrink(true))
		ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
			ui.Text(locales.AppTitle()).Style(s.FontSize(20), s.FontWeight(600))
			ui.Text(locales.AboutBody())
			kit.Muted(locales.AboutVersion(a.version)).Selectable()
			a.Updates()
		})
	})
	kit.Panel(func() {
		settingRow(func() {
			rowHead(locales.AboutDiagnostics(), locales.AboutDiagnosticsHelp(), func() {
				ui.Button(locales.AboutCopy()).Key("copy-diagnostics").OnClick(func() {
					c := ui.Current()
					c.WriteClipboard(a.diagnostics())
					c.Toast(locales.AboutDiagnosticsCopied())
				})
				ui.Button(locales.AboutOpenLogs()).OnClick(func() { a.OpenFolder(a.Logs) })
			})
		})
	})
	kit.Panel(func() {
		project := func(name, url string) {
			settingRow(func() {
				rowHead(name, "", func() { kit.Link("GitHub", url) })
			})
		}
		project(locales.AppTitle(), "https://github.com/Bush2021/pitstop")
		project("Chrome++ Next", "https://github.com/"+ghrelease.Repo)
	})
}
