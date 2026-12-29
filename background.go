package main

import (
	"context"
	_ "embed"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Bush2021/mygo-kit/diag"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/gofrs/flock"

	"github.com/Bush2021/pitstop/internal/background"
	"github.com/Bush2021/pitstop/internal/chromeproc"
	"github.com/Bush2021/pitstop/internal/install"
	"github.com/Bush2021/pitstop/internal/netcfg"
	"github.com/Bush2021/pitstop/internal/pitstop"
	"github.com/Bush2021/pitstop/locales"
)

//go:embed assets/tray.png
var trayIcon []byte

const logLimit = 1 << 20

// logTo sends the log to path, which starts over past logLimit. The log
// leaves out the user's profile folder: a log shared in a bug report names
// nobody.
func logTo(path string) (close func()) {
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if st, err := os.Stat(path); err == nil && st.Size() > logLimit {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		return func() {}
	}
	log.SetOutput(diag.Scrub(f))
	return func() { f.Close() }
}

// runBackground runs the background mode until Chrome exits. Chrome++
// starts it with every chrome.exe it loads in, including the ones that only
// hand a link to the running browser, so all but the first quit at once.
func runBackground(engine *pitstop.Engine) {
	meta := install.Meta(engine.Root)
	if err := os.MkdirAll(meta, 0o755); err != nil {
		return
	}
	l := flock.New(filepath.Join(meta, "background.lock"))
	if ok, err := l.TryLock(); err != nil || !ok {
		return
	}
	defer l.Unlock()
	defer logTo(filepath.Join(meta, "background.log"))()
	log.Printf("started for %s", engine.Root)

	// The flyout is a window: closing it must not quit the app.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		n := newNotifier(engine.Root)
		self := &selfUpdater{}
		n.r = &background.Runner{
			Engine:     engine,
			UI:         n,
			UpdateSelf: self.install,
			Reload: func() {
				cfg, err := netcfg.Load(filepath.Join(install.Meta(engine.Root), "prefs"))
				if err != nil {
					log.Printf("network settings: %v", err)
				}
				applyNetwork(engine, cfg)
			},
			Conditions: func() pitstop.Conditions {
				return pitstop.Conditions{Now: time.Now(), Metered: mygo.Network.Status().Metered}
			},
			Wait:     chromeproc.Wait,
			Linger:   time.Minute,
			Postpone: background.Postpone,
		}
		// No window shows here to confirm a new version's first start.
		time.AfterFunc(time.Minute, mygo.Updater.ConfirmStart)
		go func() {
			if err := n.r.Run(context.Background()); err != nil {
				log.Print(err)
			}
			log.Print("done")
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Print(err)
	}
}

// notifier shows what the background mode has to say: a notification, and
// an icon in the notification area while it waits for an answer, whose
// flyout holds the buttons. Its fields belong to the main thread.
type notifier struct {
	root   string
	r      *background.Runner
	tray   *mygo.Tray
	flyout *mygo.Window
	asked  *ui.Signal[*background.Offer]
	status *ui.Signal[string]
	// start offers to start Chrome, which an install found closed.
	start *ui.Signal[bool]
}

func newNotifier(root string) *notifier {
	return &notifier{root: root, asked: ui.NewSignal[*background.Offer](nil), status: ui.NewSignal(""), start: ui.NewSignal(false)}
}

// post runs fn on the main thread.
func (n *notifier) post(fn func()) {
	mygo.App.WhenReady(fn)
}

// show sets what the flyout shows.
func (n *notifier) show(asked *background.Offer, status string, start bool) {
	n.asked.Set(asked)
	n.status.Set(status)
	n.start.Set(start)
}

func (n *notifier) Ask(o background.Offer) {
	n.post(func() {
		n.show(&o, "", false)
		n.notify(locales.AskTitle(o.Name, o.Version), locales.AskBody(), n.openFlyout)
	})
}

func (n *notifier) Installed(what string) {
	n.post(func() {
		n.show(nil, locales.InstalledTitle(what), true)
		n.notify(n.status.Peek(), locales.InstalledBody(), n.openFlyout)
	})
}

func (n *notifier) Failed(what string, err error) {
	n.post(func() {
		n.show(nil, err.Error(), false)
		n.notify(locales.BackgroundFailed(what), err.Error(), n.openFlyout)
	})
}

func (n *notifier) notify(title, body string, click func()) {
	if n.tray == nil {
		t, err := mygo.NewTray(mygo.TrayOptions{ID: "background", Icon: trayIcon, ToolTip: locales.AppTitle()})
		if err != nil {
			log.Print(err)
			return
		}
		t.OnClick(n.openFlyout)
		n.tray = t
	}
	// One ID, so that a new notification replaces the last.
	note := mygo.NewNotification(mygo.NotificationOptions{ID: "pitstop-background", Title: title, Body: body})
	note.OnClick(click)
	if err := note.Show(); err != nil {
		log.Print(err)
	}
}

func (n *notifier) openFlyout() {
	if n.tray == nil {
		return
	}
	if n.flyout != nil {
		n.flyout.Focus()
		return
	}
	n.flyout = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:      n.tray,
		Placement: mygo.PlacementTop,
		Width:     420,
		Height:    160,
		Focusable: true,
		Shadow:    true,
		Content:   ui.View(n.view),
	})
	n.flyout.OnClosed(func() { n.flyout = nil })
}

var flyoutPage = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(10), s.Background(s.Palette.Background))

func (n *notifier) view() {
	ui.Column().Style(flyoutPage).Children(func() {
		ui.DynamicOn(n.asked.Get, func(o *background.Offer) {
			if o != nil {
				ui.Text(locales.AskTitle(o.Name, o.Version)).Style(s.FontWeight(s.Bold))
				ui.Text(locales.AskDetail())
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.PrimaryButton(locales.RestartUpdateButton()).OnClick(func() { n.answer(*o, restartNow) })
					ui.Button(locales.LaterButton()).OnClick(func() { n.answer(*o, later) })
					ui.Button(locales.SkipVersionButton()).OnClick(func() { n.answer(*o, skip) })
				})
				return
			}
			// An error naming a path runs longer than the flyout is high.
			ui.ScrollView().Style(s.Grow(1)).Children(func() {
				ui.Text(n.status).Selectable()
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Show(n.start, func() {
					ui.PrimaryButton(locales.StartButton()).OnClick(n.startChrome)
				})
				ui.Button(locales.OpenPitstopButton()).OnClick(n.openWindow)
			})
		})
	})
}

func (n *notifier) startChrome() {
	if err := n.r.Engine.StartChrome(); err != nil {
		log.Print(err)
	}
	n.hide()
}

type choice int

const (
	restartNow choice = iota
	later
	skip
)

// answer carries out the user's choice, and then the icon goes: there is
// nothing to say until the install.
func (n *notifier) answer(o background.Offer, c choice) {
	n.asked.Set(nil)
	if c != skip {
		n.status.Set(locales.BackgroundBusy())
	}
	go func() {
		var err error
		switch c {
		case restartNow:
			err = n.r.Restart(context.Background(), o)
		case later:
			err = n.r.Approve(context.Background(), o)
		case skip:
			err = n.r.Skip(context.Background(), o)
		}
		if err != nil {
			log.Printf("answer %d for %s %s: %v", c, o.Name, o.Version, err)
			n.Failed(o.Name+" "+o.Version, err)
			return
		}
		log.Printf("answer %d for %s %s", c, o.Name, o.Version)
		n.post(func() {
			n.hide()
			if c == later {
				// Without the icon, Windows shows it beside the app's own.
				note := mygo.NewNotification(mygo.NotificationOptions{ID: "pitstop-background", Title: locales.AppTitle(), Body: locales.ApprovedBody(o.Name, o.Version)})
				if err := note.Show(); err != nil {
					log.Print(err)
				}
			}
		})
	}()
}

func (n *notifier) hide() {
	if n.flyout != nil {
		n.flyout.Close()
	}
	if n.tray != nil {
		n.tray.Destroy()
		n.tray = nil
	}
}

// openWindow starts Pitstop's window, where the user can switch back.
func (n *notifier) openWindow() {
	exe, err := os.Executable()
	if err == nil {
		err = exec.Command(exe, "-root", n.root).Start()
	}
	if err != nil {
		log.Print(err)
	}
	n.hide()
}
