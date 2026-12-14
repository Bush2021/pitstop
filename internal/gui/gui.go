// Package gui is Pitstop's window: the install's status with its
// updates and rollbacks, and the settings of chrome++.ini, edited without
// losing a byte of the file.
package gui

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Bush2021/mygo-kit/desk"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/Bush2021/chrome_update/omaha"
	"github.com/Bush2021/pitstop/internal/defaultini"
	"github.com/Bush2021/pitstop/internal/ini"
	"github.com/Bush2021/pitstop/internal/install"
	"github.com/Bush2021/pitstop/internal/netcfg"
	"github.com/Bush2021/pitstop/internal/options"
	"github.com/Bush2021/pitstop/internal/pitstop"
	"github.com/Bush2021/pitstop/locales"
)

// Host is what the window needs from the app around it. The package can't
// import mygo's root package itself: its init ties a Tester's locale to the
// system's.
type Host struct {
	// Post runs a function where the view runs, then draws a frame: the
	// window's Update.
	Post func(func())
	// Language is the language the user chose, "" for the system's.
	Language    string
	SetLanguage func(string)
	// Theme is the look the user chose, ThemeLight, ThemeDark or "" for the
	// system's.
	Theme    string
	SetTheme func(string)
	// PickFolder and PickProgram ask for a path and block until the user
	// answers; "" means they canceled.
	PickFolder  func(title, start string) string
	PickProgram func(title, filter string) string
	OpenFolder  func(path string)
	// Updates shows where Pitstop's own update stands, with what the user
	// can do about it.
	Updates func()
	// Logs is the folder of Pitstop's logs.
	Logs string
	// Network is the saved mirror setting; SetNetwork saves and applies a
	// new one.
	Network    netcfg.Config
	SetNetwork func(netcfg.Config) error
}

const (
	ThemeLight = desk.ThemeLight
	ThemeDark  = desk.ThemeDark
)

type App struct {
	Host
	engine  *pitstop.Engine
	version string

	page  *ui.Signal[string]
	query *ui.Signal[string]

	// in is the install, nil while there is none; openErr says why.
	in      *ui.Signal[*install.Install]
	openErr *ui.Signal[error]

	busy      *ui.Signal[bool]
	cancel    context.CancelFunc
	step      *ui.Signal[pitstop.Step]
	stepStart time.Time
	stepFrom  int64
	speed     *ui.Signal[float64]
	opErr     *ui.Signal[error]
	// retry runs the last operation again after a recoverable error.
	retry func()
	// checking says the operation running is an update check; recheck,
	// that a new mirror canceled it and it runs again once it ends.
	checking, recheck bool
	toast             *ui.Signal[toast]

	// running says whether Chrome runs from the install, as of Watch's last
	// look.
	running *ui.Signal[bool]
	// elsewhere says whether another Pitstop, such as the background mode,
	// holds the install, as of Watch's last look.
	elsewhere   *ui.Signal[bool]
	restartOpen *ui.Signal[bool]
	clearOpen   *ui.Signal[bool]

	checked      *ui.Signal[bool]
	chromeUpdate *ui.Signal[*pitstop.ChromeUpdate]
	plusUpdate   *ui.Signal[*pitstop.PlusUpdate]

	// setupChannel indexes omaha.Channels, setupArch arches.
	setupChannel, setupArch *ui.Signal[int]
	setupPolicy             *ui.Signal[install.Policy]

	iniPath  string
	saved    *ui.Signal[*ini.File]
	draft    *ui.Signal[*ini.File]
	iniErr   *ui.Signal[error]
	fieldErr *ui.Signal[map[string]string]
	review   *ui.Signal[*editor.DiffState]
	raw      *ui.Signal[*editor.State]
	rawErr   *ui.Signal[error]

	switching   *ui.Signal[string] // "chrome" or "chromeplus"
	switchOpen  *ui.Signal[bool]
	deleting    *ui.Signal[string] // "chrome" or "chromeplus"
	deleteOpen  *ui.Signal[bool]
	kept        *ui.Signal[pitstop.KeptSizes]
	changedOpen *ui.Signal[bool]
	// move is the user data's way, while moveOpen asks about it.
	move     *ui.Signal[dataMove]
	moveOpen *ui.Signal[bool]

	// recording is the hotkey field listening for keys.
	recording  *ui.Signal[string]
	recordHint *ui.Signal[string]
	// adding is the list showing a new, empty row, focusLine the list whose
	// last row takes the focus as it is made.
	adding    *ui.Signal[string]
	focusLine string

	ref      *reference
	refOpen  *ui.Signal[bool]
	refQuery *ui.Signal[string]

	network   netcfg.Config
	netDraft  *ui.Signal[string] // the mirror address being edited
	netErr    *ui.Signal[string]
	netSaving *ui.Signal[bool]
}

// toast is a message for the window to show; n tells a message from the
// same one shown again.
type toast struct {
	n    int
	text string
}

type dataMove struct{ from, to string }

// mappingRow is the value of App.adding for a new key mapping.
const mappingRow = "keymapping"

const (
	pageOverview = "overview"
	pageTabs     = "tabs"
	pageKeyboard = "keyboard"
	pageStartup  = "startup"
	pageAdvanced = "advanced"
	pageSettings = "settings"
	pageAbout    = "about"
)

// arches are the architectures Chrome is set up for.
var arches = []string{"x64", "x86", "arm64"}

func New(engine *pitstop.Engine, version string, host Host) *App {
	network := host.Network.Normalize()
	a := &App{Host: host, engine: engine, version: version,
		page:         ui.NewSignal(pageOverview),
		query:        ui.NewSignal(""),
		in:           ui.NewSignal[*install.Install](nil),
		openErr:      ui.NewSignalFunc[error](nil, nil),
		busy:         ui.NewSignal(false),
		step:         ui.NewSignal(pitstop.Step{}),
		speed:        ui.NewSignal(0.0),
		opErr:        ui.NewSignalFunc[error](nil, nil),
		toast:        ui.NewSignal(toast{}),
		elsewhere:    ui.NewSignal(false),
		restartOpen:  ui.NewSignal(false),
		clearOpen:    ui.NewSignal(false),
		checked:      ui.NewSignal(false),
		chromeUpdate: ui.NewSignal[*pitstop.ChromeUpdate](nil),
		plusUpdate:   ui.NewSignal[*pitstop.PlusUpdate](nil),
		setupChannel: ui.NewSignal(max(slices.Index(omaha.Channels, omaha.Stable), 0)),
		setupArch:    ui.NewSignal(max(slices.Index(arches, nativeArch()), 0)),
		setupPolicy:  ui.NewSignal(install.Policy("")),
		saved:        ui.NewSignal[*ini.File](nil),
		draft:        ui.NewSignal[*ini.File](nil),
		iniErr:       ui.NewSignalFunc[error](nil, nil),
		fieldErr:     ui.NewSignalFunc(map[string]string{}, nil),
		review:       ui.NewSignal[*editor.DiffState](nil),
		raw:          ui.NewSignal[*editor.State](nil),
		rawErr:       ui.NewSignalFunc[error](nil, nil),
		switching:    ui.NewSignal(""),
		switchOpen:   ui.NewSignal(false),
		deleting:     ui.NewSignal(""),
		deleteOpen:   ui.NewSignal(false),
		kept:         ui.NewSignal(pitstop.KeptSizes{}),
		changedOpen:  ui.NewSignal(false),
		move:         ui.NewSignal(dataMove{}),
		moveOpen:     ui.NewSignal(false),
		recording:    ui.NewSignal(""),
		recordHint:   ui.NewSignal(""),
		adding:       ui.NewSignal(""),
		refOpen:      ui.NewSignal(false),
		refQuery:     ui.NewSignal(""),
		network:      network,
		netDraft:     ui.NewSignal(network.MirrorBase),
		netErr:       ui.NewSignal(""),
		netSaving:    ui.NewSignal(false),
	}
	// A busy install gets this at the window's next start.
	engine.SyncINI()
	a.reload()
	a.running = ui.NewSignal(engine.ChromeRunning())
	return a
}

func (a *App) notify(text string) {
	a.toast.Update(func(t toast) toast { return toast{t.n + 1, text} })
}

// state is the install's state, the zero one while there is none.
func (a *App) state() install.State {
	if in := a.in.Get(); in != nil {
		return in.State
	}
	return install.State{}
}

// reopen shows the install as it is on disk now.
func (a *App) reopen() {
	in, err := a.engine.Open()
	a.in.Set(in)
	a.openErr.Set(err)
}

func (a *App) fail(err error) {
	a.retry = nil
	a.opErr.Set(err)
}

// Watch keeps the window current: nothing tells when Chrome starts or stops,
// or when the background mode changes the install. Every such change ends by
// saving the state. A build Chrome swapped out may stay in use after Chrome
// restarts, so opening the install retries settling it until that succeeds.
// Settling can wait seconds for a file, so the install opens off the UI
// thread.
func (a *App) Watch() {
	running, elsewhere := a.running.Peek(), false
	state := install.StateTime(a.engine.Root)
	go func() {
		kept := a.engine.KeptSizes()
		a.Post(func() { a.kept.Set(kept) })
		for range time.Tick(2 * time.Second) {
			if now := a.engine.ChromeRunning(); now != running {
				running = now
				a.Post(func() { a.setRunning(now) })
			}
			if now := a.engine.Busy(); now != elsewhere {
				elsewhere = now
				a.Post(func() { a.elsewhere.Set(now) })
			}
			if now := install.StateTime(a.engine.Root); !now.Equal(state) {
				state = now
				if in, err := a.engine.Open(); err == nil {
					kept := a.engine.KeptSizes()
					a.Post(func() { a.refresh(in, kept) })
				}
			} else if install.Unsettled(a.engine.Root) {
				if in, err := a.engine.Open(); err == nil {
					a.Post(func() { a.refresh(in, a.kept.Peek()) })
				}
			}
		}
	}()
}

// refresh shows what the background mode did. It leaves chrome++.ini and its
// unsaved edits alone, as the background mode doesn't change the file, and
// work of this window reloads when it ends.
func (a *App) refresh(in *install.Install, kept pitstop.KeptSizes) {
	if a.busy.Peek() || a.in.Peek() == nil {
		return
	}
	a.in.Set(in)
	a.kept.Set(kept)
	if u := a.chromeUpdate.Peek(); u != nil && install.CompareVersions(u.Version, in.Chrome) <= 0 {
		a.chromeUpdate.Set(nil)
	}
	if u := a.plusUpdate.Peek(); u != nil && u.Release.Tag == in.ChromePlus {
		a.plusUpdate.Set(nil)
	}
}

func (a *App) setRunning(now bool) {
	closed := a.running.Peek() && !now
	a.running.Set(now)
	if closed {
		a.installWaiting()
	}
}

// installWaiting installs what waited for Chrome to close, as the background
// mode does when it runs. Whichever of the two finds the install busy leaves
// the work to the other, and a Chrome that started again keeps it waiting.
func (a *App) installWaiting() {
	in := a.in.Peek()
	if a.busy.Peek() || in == nil || in.Staged == "" && in.State.Approved == "" && in.State.ApprovedPlus == "" {
		return
	}
	var done []string
	a.run(func(ctx context.Context) error {
		for _, p := range []struct {
			name    string
			install func(context.Context) (string, error)
		}{{"Google Chrome", a.engine.InstallApproved}, {"Chrome++ Next", a.engine.InstallApprovedPlus}} {
			v, err := p.install(ctx)
			if errors.Is(err, pitstop.ErrBusy) || errors.Is(err, pitstop.ErrChromeRunning) {
				return nil
			}
			if err != nil {
				return err
			}
			if v != "" {
				done = append(done, p.name+" "+v)
			}
		}
		return nil
	}, func() {
		if len(done) > 0 {
			a.notify(locales.InstalledTitle(strings.Join(done, ", ")))
		}
	})
}

func (a *App) startChrome() {
	if err := a.engine.StartChrome(); err != nil {
		a.fail(err)
		return
	}
	a.running.Set(true)
}

func (a *App) restartChrome() {
	a.run(a.engine.RestartChrome, nil)
}

// nativeArch names Pitstop's own architecture, which Chrome is set up
// for unless the user picks another.
func nativeArch() string {
	switch runtime.GOARCH {
	case "386":
		return "x86"
	case "arm64":
		return "arm64"
	}
	return "x64"
}

func (a *App) reload() {
	a.reopen()
	if a.in.Peek() == nil {
		a.saved.Set(nil)
		a.draft.Set(nil)
		a.iniPath = ""
		return
	}
	saved, draft := a.saved.Peek(), a.draft.Peek()
	// Work that leaves the file alone leaves the user's edits to it too.
	if disk, err := os.ReadFile(a.iniPath); saved != nil && err == nil && bytes.Equal(disk, saved.Bytes()) {
		return
	}
	// Unsaved edits stay, and saving them over the changed file asks first.
	if saved != nil && draft != nil && !bytes.Equal(draft.Bytes(), saved.Bytes()) {
		return
	}
	a.loadINI()
}

func (a *App) loadINI() {
	a.iniPath = filepath.Join(a.in.Peek().App(), "chrome++.ini")
	saved, err := ini.Load(a.iniPath)
	if errors.Is(err, os.ErrNotExist) {
		saved, err = nil, nil
	}
	var draft *ini.File
	if saved != nil {
		draft = ini.Parse(saved.Bytes())
	}
	a.saved.Set(saved)
	a.draft.Set(draft)
	a.iniErr.Set(err)
	a.fieldErr.Set(map[string]string{})
}

func (a *App) createINI() {
	if err := os.WriteFile(a.iniPath, defaultini.Bytes, 0o644); err != nil {
		a.fail(err)
		return
	}
	a.loadINI()
}

func (a *App) run(op func(ctx context.Context) error, done func()) {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel, a.retry = cancel, nil
	a.busy.Set(true)
	a.opErr.Set(nil)
	a.step.Set(pitstop.Step{})
	a.speed.Set(0)
	var lastPost time.Time
	var lastPhase pitstop.Phase
	a.engine.Progress = func(s pitstop.Step) {
		// Called from the work's goroutine, often: pass on a few a second.
		now := time.Now()
		if s.Phase == lastPhase && now.Sub(lastPost) < 100*time.Millisecond && (s.Total == 0 || s.Done < s.Total) {
			return
		}
		lastPost, lastPhase = now, s.Phase
		a.Post(func() { a.progress(s, now) })
	}
	go func() {
		err := op(ctx)
		kept := a.engine.KeptSizes()
		a.Post(func() {
			a.cancel = nil
			a.busy.Set(false)
			a.kept.Set(kept)
			a.reload()
			wasChecking := a.checking
			a.checking = false
			if a.recheck {
				// Whatever it found or failed came from the mirror the
				// user left.
				a.recheck = false
				a.check()
				return
			}
			switch {
			case errors.Is(err, context.Canceled):
			case errors.Is(err, pitstop.ErrChromeRunning), explained(err):
				if wasChecking {
					a.retry = a.check
				} else {
					a.retry = func() { a.run(op, done) }
				}
				a.opErr.Set(err)
			case err != nil:
				a.fail(err)
			case done != nil:
				done()
			}
		})
	}()
}

func (a *App) progress(s pitstop.Step, at time.Time) {
	if s.Phase != a.step.Peek().Phase {
		a.stepStart, a.stepFrom = at, s.Done
		a.speed.Set(0)
	} else if el := at.Sub(a.stepStart).Seconds(); el > 0.5 {
		a.speed.Set(float64(s.Done-a.stepFrom) / el)
	}
	a.step.Set(s)
}

func (a *App) check() {
	in := a.in.Peek()
	var cu *pitstop.ChromeUpdate
	var pu *pitstop.PlusUpdate
	a.run(func(ctx context.Context) error {
		var err error
		if cu, err = a.engine.CheckChrome(ctx, in); err != nil {
			return err
		}
		pu, err = a.engine.CheckChromePlus(ctx, in)
		return err
	}, func() {
		a.checked.Set(true)
		a.chromeUpdate.Set(cu)
		a.plusUpdate.Set(pu)
	})
	a.checking = true
}

func (a *App) updateChrome() {
	u := a.chromeUpdate.Peek()
	var outcome pitstop.Outcome
	a.run(func(ctx context.Context) (err error) {
		outcome, err = a.engine.UpdateChrome(ctx, u)
		return err
	}, func() {
		a.chromeUpdate.Set(nil)
		a.notify(updatedToast("Google Chrome", u.Version, outcome))
	})
}

// installApproved installs the approved Chrome, which normally goes in when
// Chrome is seen to exit. A download that failed is fetched again.
func (a *App) installApproved() {
	var got string
	var outcome pitstop.Outcome
	a.run(func(ctx context.Context) error {
		v, err := a.engine.InstallApproved(ctx)
		if err != nil || v != "" {
			got = v
			return err
		}
		in, err := a.engine.Open()
		if err != nil {
			return err
		}
		u, err := a.engine.CheckChrome(ctx, in)
		if err != nil || u == nil || u.Version != in.State.Approved {
			return err
		}
		got = u.Version
		outcome, err = a.engine.UpdateChrome(ctx, u)
		return err
	}, func() {
		if got != "" {
			a.notify(updatedToast("Google Chrome", got, outcome))
		}
	})
}

// installApprovedPlus is installApproved for Chrome++, except that a release
// newer than the approved one goes in instead of it.
func (a *App) installApprovedPlus() {
	var got string
	var outcome pitstop.Outcome
	a.run(func(ctx context.Context) error {
		v, err := a.engine.InstallApprovedPlus(ctx)
		if err != nil || v != "" {
			got = v
			return err
		}
		in, err := a.engine.Open()
		if err != nil {
			return err
		}
		u, err := a.engine.CheckChromePlus(ctx, in)
		if err != nil || u == nil {
			return err
		}
		got = u.Release.Tag
		outcome, err = a.engine.UpdateChromePlus(ctx, u)
		return err
	}, func() {
		if got != "" {
			a.notify(updatedToast("Chrome++ Next", got, outcome))
		}
	})
}

func (a *App) dismissFailure() {
	if err := a.engine.UpdateState(func(s *install.State) { s.Failure = nil }); err != nil {
		a.fail(err)
		return
	}
	a.in.Peek().State.Failure = nil
	a.in.Notify()
}

func (a *App) updateChromePlus() {
	u := a.plusUpdate.Peek()
	var outcome pitstop.Outcome
	a.run(func(ctx context.Context) (err error) {
		outcome, err = a.engine.UpdateChromePlus(ctx, u)
		return err
	}, func() {
		a.plusUpdate.Set(nil)
		a.notify(updatedToast("Chrome++ Next", u.Release.Tag, outcome))
	})
}

func (a *App) setup() {
	o := pitstop.SetupOptions{Channel: omaha.Channels[a.setupChannel.Peek()], Arch: arches[a.setupArch.Peek()], Policy: a.setupPolicy.Peek()}
	a.run(func(ctx context.Context) error { return a.engine.Setup(ctx, o) }, func() {
		if in := a.in.Peek(); in != nil {
			a.checked.Set(true)
			a.notify(installedToast("Google Chrome", in.Chrome))
		}
	})
}

// switchTo swaps the kept version of Chrome or Chrome++ in. The user has
// confirmed it, milestone and all.
func (a *App) switchTo(what string) {
	a.forgetUpdates()
	a.run(func(ctx context.Context) error {
		if what == "chrome" {
			return a.engine.RollbackChrome(ctx, true)
		}
		return a.engine.RollbackChromePlus(ctx)
	}, nil)
}

func (a *App) deleteKept(what string) {
	a.run(func(context.Context) error {
		if what == "chrome" {
			return a.engine.DeleteChromeRollback()
		}
		return a.engine.DeleteChromePlusRollback()
	}, func() { a.notify(describe(a.in.Peek().State.History[0])) })
}

// setKeep leaves the updates found so far on offer: they don't depend on it.
func (a *App) setKeep(on bool) {
	if err := a.engine.UpdateState(func(s *install.State) { s.DiscardReplaced = !on }); err != nil {
		a.fail(err)
	}
	a.reopen()
}

func (a *App) clearActivity() {
	if err := a.engine.UpdateState(func(s *install.State) { s.History = nil }); err != nil {
		a.fail(err)
	}
	a.reopen()
}

func (a *App) setCheckHours(hours int) {
	if err := a.engine.UpdateState(func(s *install.State) { s.CheckHours = hours }); err != nil {
		a.fail(err)
	}
	a.reopen()
}

// setState leaves chrome++.ini and its unsaved edits alone.
func (a *App) setState(change func(*install.State)) {
	if err := a.engine.UpdateState(change); err != nil {
		a.fail(err)
	}
	a.forgetUpdates()
	a.reopen()
}

// forgetUpdates drops the updates found so far, which the change makes
// stale.
func (a *App) forgetUpdates() {
	a.checked.Set(false)
	a.chromeUpdate.Set(nil)
	a.plusUpdate.Set(nil)
}

// setPolicy sets the update policy, which writes the opt-in to
// chrome++.ini. A draft with unsaved changes gets the same
// change, so that saving it later doesn't undo it, and so does the file it
// started from, so that saving it over a change made elsewhere still asks.
func (a *App) setPolicy(p install.Policy) {
	saved, draft := a.saved.Peek(), a.draft.Peek()
	if err := a.engine.SetPolicy(p); err != nil {
		a.fail(err)
		return
	}
	a.reload()
	if draft == nil || a.draft.Peek() == nil || bytes.Equal(saved.Bytes(), draft.Bytes()) {
		return
	}
	on := p != install.Off
	if a.engine.SetOptIn(saved, on) == nil && a.engine.SetOptIn(draft, on) == nil {
		a.saved.Set(saved)
		a.draft.Set(draft)
		a.saved.Notify()
		a.draft.Notify()
	}
}

// pending counts the keys whose values differ between the file and the
// draft; a draft that differs only in comments or layout counts as one.
func (a *App) pending() int {
	saved, draft := a.saved.Get(), a.draft.Get()
	if saved == nil || draft == nil || bytes.Equal(saved.Bytes(), draft.Bytes()) {
		return 0
	}
	n := 0
	seen := map[string]bool{}
	for _, f := range []*ini.File{saved, draft} {
		for _, sec := range f.Sections() {
			if seen[strings.ToLower(sec)] {
				continue
			}
			seen[strings.ToLower(sec)] = true
			before, after := saved.Keys(sec), draft.Keys(sec)
			if strings.EqualFold(sec, "keymapping") {
				if !equalKeys(before, after) {
					n++
				}
				continue
			}
			for _, k := range union(before, after) {
				b, bok := saved.Raw(sec, k)
				d, dok := draft.Raw(sec, k)
				if b != d || bok != dok {
					n++
				}
			}
		}
	}
	return max(n, 1)
}

func equalKeys(a, b []ini.KeyValue) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func union(lists ...[]ini.KeyValue) []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range lists {
		for _, kv := range l {
			if k := strings.ToLower(kv.Key); !seen[k] {
				seen[k] = true
				out = append(out, kv.Key)
			}
		}
	}
	return out
}

// invalid reports whether the draft holds a value Chrome++ would not read
// as meant, which keeps it from being saved.
func (a *App) invalid() bool {
	draft := a.draft.Get()
	if draft == nil {
		return false
	}
	for _, o := range options.All {
		if o.Kind == options.Hotkey {
			if v, _ := draft.Get(o.Section, o.Key); !options.ValidHotkey(v) {
				return true
			}
		}
	}
	for _, kv := range draft.Keys("keymapping") {
		if !validMapping(kv) {
			return true
		}
	}
	return false
}

func validMapping(kv ini.KeyValue) bool {
	return validSource(kv.Key) && options.ValidTarget(kv.Value)
}

// validSource also refuses "=", as Chrome++ cuts a line of [keymapping] at
// the first one.
func validSource(key string) bool {
	return strings.TrimSpace(key) != "" && !strings.Contains(key, "=") && options.ValidHotkey(key)
}

func (a *App) set(sec, key, value string) {
	a.setFieldErr(sec+"/"+key, editError(a.draft.Peek().Set(sec, key, value)))
	a.draft.Notify()
}

func (a *App) setFieldErr(id, text string) {
	a.fieldErr.Peek()[id] = text
	a.fieldErr.Notify()
}

// draftRaw reads the draft as ini.File's Raw does; there is none to read
// while there is no draft.
func (a *App) draftRaw(sec, key string) (string, bool) {
	if f := a.draft.Get(); f != nil {
		return f.Raw(sec, key)
	}
	return "", false
}

func (a *App) savedRaw(sec, key string) (string, bool) {
	if f := a.saved.Get(); f != nil {
		return f.Raw(sec, key)
	}
	return "", false
}

func editError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ini.ErrNonASCII):
		return locales.NonASCII()
	}
	return err.Error()
}

func (a *App) discard() {
	a.draft.Set(ini.Parse(a.saved.Peek().Bytes()))
	a.review.Set(nil)
	a.fieldErr.Set(map[string]string{})
}

// save writes the draft, unless the file changed on disk since it was
// read and the user has not said to replace it.
func (a *App) save(force bool) {
	disk, err := os.ReadFile(a.iniPath)
	if err == nil && !bytes.Equal(disk, a.saved.Peek().Bytes()) && !force {
		a.changedOpen.Set(true)
		return
	}
	from, okFrom := a.dataFolder(a.saved.Peek())
	to, okTo := a.dataFolder(a.draft.Peek())
	if okFrom && okTo && pitstop.MovableData(from, to) {
		a.move.Set(dataMove{from, to})
		a.moveOpen.Set(true)
		return
	}
	a.write()
}

func (a *App) dataFolder(f *ini.File) (string, bool) {
	raw, _ := f.Raw("general", "data_dir")
	return a.engine.DataFolder(ini.Unquote(raw))
}

func (a *App) write() {
	if err := a.draft.Peek().Save(a.iniPath); err != nil {
		a.fail(err)
		return
	}
	a.loadINI()
	a.savedSettings()
	a.notify(savedToast(a.engine.ChromeRunning()))
}

func (a *App) savedSettings() {
	a.review.Set(nil)
	if err := a.engine.UpdateState(func(s *install.State) { s.Record(install.Event{Kind: install.SettingsSaved}) }); err != nil {
		a.fail(err)
	}
	a.reopen()
}

// moveData moves the user data, then saves the draft that points to it, so
// that chrome++.ini and the folder never disagree. The Overview shows how
// it goes.
func (a *App) moveData() {
	m, draft, path := a.move.Peek(), ini.Parse(a.draft.Peek().Bytes()), a.iniPath
	from, to := m.from, m.to
	a.page.Set(pageOverview)
	a.raw.Set(nil)
	a.review.Set(nil)
	a.run(func(ctx context.Context) error {
		if a.engine.ChromeRunning() {
			if err := a.engine.CloseChrome(ctx); err != nil {
				return err
			}
		}
		if err := a.engine.MoveData(ctx, from, to); err != nil {
			return err
		}
		if err := draft.Save(path); err != nil {
			// chrome++.ini still names from, where Chrome would start empty.
			return errors.Join(err, a.engine.MoveData(ctx, to, from))
		}
		return nil
	}, func() {
		a.loadINI()
		a.savedSettings()
		a.notify(locales.DoneMoved(to))
	})
}

func (a *App) startReview() {
	old, cur := editor.NewBuffer(a.saved.Peek().Text()), editor.NewBuffer(a.draft.Peek().Text())
	lang := editor.LanguageFor("chrome++.ini")
	old.SetLanguage(lang)
	cur.SetLanguage(lang)
	a.review.Set(&editor.DiffState{Old: old, New: cur, Layout: editor.DiffUnified, Wrap: true})
}

func (a *App) startRaw() {
	buf := editor.NewBuffer(a.draft.Peek().Text())
	buf.SetLanguage(editor.LanguageFor("chrome++.ini"))
	a.rawErr.Set(nil)
	a.raw.Set(&editor.State{Buffer: buf, SoftWrap: true})
}

func (a *App) endRaw() {
	if a.applyRaw() {
		a.raw.Set(nil)
	}
}

func (a *App) applyRaw() bool {
	f, err := a.draft.Peek().FromText(a.raw.Peek().Buffer.String())
	if err != nil {
		a.rawErr.Set(err)
		return false
	}
	a.draft.Set(f)
	a.rawErr.Set(nil)
	return true
}

// saveKey is Ctrl+S. In the text editor it saves the text and stays there, as
// any editor does.
func (a *App) saveKey() {
	if a.busy.Peek() || a.saved.Peek() == nil || a.draft.Peek() == nil || a.raw.Peek() != nil && !a.applyRaw() {
		return
	}
	switch {
	case !a.invalid():
		if !bytes.Equal(a.saved.Peek().Bytes(), a.draft.Peek().Bytes()) {
			a.save(false)
		}
	case a.raw.Peek() != nil:
		a.rawErr.Set(errors.New(locales.RawInvalid()))
	}
}
