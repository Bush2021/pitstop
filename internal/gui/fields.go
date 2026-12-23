package gui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Bush2021/mygo-kit"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/Bush2021/pitstop/internal/ini"
	"github.com/Bush2021/pitstop/internal/options"
	"github.com/Bush2021/pitstop/locales"
)

var (
	closeIcon = kit.Icon(`<path d="M18 6 6 18M6 6l12 12"/>`)
	trashIcon = kit.Icon(`<path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6M10 11v5M14 11v5"/>`)
)

// keyNames are the keys a shortcut can use, as chrome++.ini writes them. A
// key that isn't here can't be recorded.
var keyNames = func() map[ui.Key]string {
	names := map[ui.Key]string{
		ui.KeyEnter: "Enter", ui.KeyEscape: "Esc", ui.KeyBackspace: "Backspace", ui.KeyTab: "Tab", ui.KeySpace: "Space",
		ui.KeyDelete: "Delete", ui.KeyInsert: "Insert", ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp",
		ui.KeyPageDown: "PageDown", ui.KeyLeft: "Left", ui.KeyRight: "Right", ui.KeyUp: "Up", ui.KeyDown: "Down",
		ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/", ui.KeySemicolon: ";",
		ui.KeyQuote: "'", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]", ui.KeyBackslash: `\`, ui.KeyBackquote: "`",
	}
	for i := range ui.Key(12) {
		names[ui.KeyF1+i] = fmt.Sprintf("F%d", i+1)
	}
	for i := range ui.Key(10) {
		names[ui.Key0+i] = string('0' + rune(i))
	}
	for i := range ui.Key(26) {
		names[ui.KeyA+i] = string('A' + rune(i))
	}
	return names
}()

// heldKeys names the modifiers in mods.
func heldKeys(mods ui.Modifiers) []string {
	var parts []string
	for _, m := range []struct {
		mod  ui.Modifiers
		name string
	}{{ui.Ctrl, "Ctrl"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}, {ui.Super, "Win"}} {
		if mods&m.mod != 0 {
			parts = append(parts, m.name)
		}
	}
	return parts
}

// typesText reports whether the chord would type or edit text, and so
// would take the key away from every app or page.
func typesText(mods ui.Modifiers, key ui.Key) bool {
	if mods&(ui.Ctrl|ui.Alt|ui.Super) != 0 {
		return false
	}
	switch key {
	case ui.KeyInsert, ui.KeyDelete, ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown:
		return false
	}
	return key < ui.KeyF1 || key > ui.KeyF12
}

// Recording reports whether a hotkey field is taking keys, which Windows
// must then leave alone.
func (a *App) Recording() bool { return a.recording.Peek() != "" }

func (a *App) startRecording(id string) {
	a.recordHint.Set("")
	a.recording.Set(id)
}

func (a *App) stopRecording() {
	a.recording.Set("")
	a.recordHint.Set("")
	if a.adding.Peek() == mappingRow {
		a.adding.Set("")
	}
}

var (
	hotkeyBox = s.Of(s.Width(190), s.Height(32), s.Gap(4), s.Justify(s.Start), s.Padding(0, 8), s.Background(s.Palette.Background),
		s.BorderWidth(1))
	keycap = s.Of(s.FontSize(12), s.SingleLine(true), s.Padding(1, 6), s.Radius(4), s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border))
)

// hotkeyField records a shortcut as Chrome's page of extension shortcuts
// does: click it and press the keys. plain lets it take a key that types.
func (a *App) hotkeyField(id, label string, value func() string, plain bool, set func(string)) ui.Element {
	c := ui.Current()
	recording := func() bool { return a.recording.Get() == id }
	box := ui.ButtonBase().Key(id).Style(hotkeyBox, s.Radius(func() float32 { return c.Theme().Radius }), s.BorderColor(func() s.Color {
		if recording() {
			return s.Palette.Accent
		}
		return s.Palette.Border
	})).Label(label).Value(value)
	box.OnKey(func(ev ui.KeyEvent) bool {
		if a.recording.Peek() != id {
			return false
		}
		key := ev.Key
		if key == ui.KeyUnknown {
			key = ev.Physical
		}
		switch {
		case ev.Mods == 0 && key == ui.KeyEscape:
			a.stopRecording()
		case ev.Repeat || keyNames[key] == "":
		case !plain && typesText(ev.Mods, key):
			a.recordHint.Set(locales.HotkeyNeedsModifier())
		default:
			a.stopRecording()
			set(strings.Join(append(heldKeys(ev.Mods), keyNames[key]), "+"))
		}
		return true
	})
	box.OnClick(func() { a.startRecording(id) })
	box.OnFocusLeave(func() {
		if a.recording.Peek() == id {
			a.stopRecording()
		}
	})
	ui.Watch(recording, func(on, _ bool) {
		// A click has given it the focus already, which shows no ring.
		if on && !box.Focused() {
			box.Focus()
		}
	})
	return box.Children(func() {
		ui.Dynamic(func() {
			switch {
			case recording() && a.recordHint.Get() != "":
				ui.Text(a.recordHint.Peek()).Style(fieldWarning, s.SingleLine(true))
			case recording():
				if held := heldKeys(c.Modifiers()); len(held) > 0 {
					keycaps(held)
				} else {
					kit.Muted(locales.HotkeyPress()).Style(s.SingleLine(true))
				}
			case value() == "":
				kit.Muted(locales.HotkeyNone()).Style(s.SingleLine(true))
			default:
				keycaps(strings.Split(value(), "+"))
			}
		})
	})
}

// hotkeyNote says what else answers to the shortcut in the field with that
// id: another of Chrome++'s, which leaves one of them out, or Chrome's own,
// which is often the point.
func (a *App) hotkeyNote(field string, value func() string) {
	msgs := locales.In(ui.Current().Locale())
	ui.Dynamic(func() {
		v := value()
		draft := a.draft.Get()
		if v == "" || draft == nil {
			return
		}
		chord := options.Chord(v)
		used := ""
		for _, o := range options.All {
			raw, _ := draft.Raw(o.Section, o.Key)
			if o.Kind == options.Hotkey && "option/"+o.Key != field && options.Chord(ini.Unquote(raw)) == chord {
				used = o.Label(msgs)
			}
		}
		for i, kv := range draft.Keys("keymapping") {
			if sourceField(i) != field && options.Chord(kv.Key) == chord {
				used = locales.KeymapTitle()
			}
		}
		if used != "" {
			ui.Text(locales.HotkeyUsedBy(used)).Style(fieldWarning)
		} else if label, ok := options.ChromeShortcut(v, msgs); ok {
			kit.Muted(locales.HotkeyChrome(label))
		}
	})
}

func keycaps(keys []string) {
	for _, k := range keys {
		if k = strings.TrimSpace(k); k != "" {
			ui.Text(k).Style(keycap)
		}
	}
}

// reference is a list to pick a command or a switch from, as a dialog.
type reference struct {
	title, search string
	entries       []options.Entry
	linkLabel     string
	link          string
	// custom reads what was typed as a value of its own, for what the list
	// lacks, and words for it.
	custom func(query string) (label, value string, ok bool)
	choose func(value string)
}

func (a *App) openReference(r *reference) {
	a.ref = r
	a.refQuery.Set("")
	a.refOpen.Set(true)
}

func (a *App) commandReference(choose func(id string)) {
	a.openReference(&reference{
		title: locales.CommandsTitle(), search: locales.CommandsSearch(), entries: options.ChromeCommands,
		linkLabel: locales.CommandsAll(), link: options.CommandsURL,
		custom: func(q string) (string, string, bool) {
			if q == "" || strings.Trim(q, "0123456789") != "" || options.Int(q) == 0 {
				return "", "", false
			}
			return locales.CommandsUseID(q), q, true
		},
		choose: choose,
	})
}

func (a *App) switchReference(choose func(value string)) {
	a.openReference(&reference{
		title: locales.SwitchesTitle(), search: locales.SwitchesSearch(), entries: options.ChromeSwitches,
		linkLabel: locales.SwitchesAll(), link: options.SwitchesURL,
		custom: func(q string) (string, string, bool) {
			if !strings.HasPrefix(q, "--") || len(q) == 2 {
				return "", "", false
			}
			return locales.SwitchesUse(q), q, true
		},
		choose: choose,
	})
}

// choice is what a reference offers for what was typed, when its list lacks
// it.
type choice struct {
	label, value string
	ok           bool
}

var (
	entryRow    = s.Of(s.Justify(s.Start), s.Gap(12), s.Padding(6, 8), s.Radius(4), s.Hover(s.Background(s.Palette.SurfaceHover)))
	entryGroup  = s.Of(s.FontSize(12), bold, s.TextColor(s.Palette.TextMuted), s.Margin(8, 0, 2))
	entryDetail = s.Of(s.Grow(1), s.MinWidth(0))
)

func (a *App) referenceDialog() {
	ui.Dialog(a.refOpen, func(ui.Element) {
		r := a.ref
		if r == nil {
			return
		}
		c := ui.Current()
		msgs := locales.In(c.Locale())
		langs := searchLangs()
		entries := map[string]options.Entry{}
		for _, e := range r.entries {
			entries[e.Value] = e
		}
		query := func() string { return strings.TrimSpace(a.refQuery.Get()) }
		found := ui.NewMemoFunc(func() []string {
			var values []string
			for _, e := range r.entries {
				if e.Matches(query(), langs...) {
					values = append(values, e.Value)
				}
			}
			return values
		}, slices.Equal)
		// rows are the entries found, each run of a group after a row naming
		// it: "group:" and the name, or "entry:" and the value.
		rows := ui.NewMemoFunc(func() []string {
			var rows []string
			group := ""
			for _, v := range found.Get() {
				if g := entries[v].Group(msgs); g != group {
					group = g
					rows = append(rows, "group:"+g)
				}
				rows = append(rows, "entry:"+v)
			}
			return rows
		}, slices.Equal)
		custom := ui.NewMemo(func() choice {
			label, value, ok := r.custom(query())
			return choice{label, value, ok}
		})
		take := func(value string) {
			a.refOpen.Set(false)
			r.choose(value)
		}
		size := c.Size()
		ui.Column().Style(s.Width(480), s.Gap(12)).Children(func() {
			ui.Text(r.title).Style(s.FontSize(16), bold)
			ui.SearchField(a.refQuery).Placeholder(r.search).OnSubmit(func() {
				switch cu, f := custom.Peek(), found.Peek(); {
				case cu.ok:
					take(cu.value)
				case len(f) > 0:
					take(f[0])
				}
			}).Key("search").Label(r.search).AutoFocus()
			// The list takes what the window leaves around the dialog's
			// title, search field and link.
			ui.ScrollView().Key("list").Style(s.Height(func() s.Length {
				return s.Px(min(320, max(120, size.Get().Height-220)))
			}), s.Gap(2)).Children(func() {
				ui.Show(func() bool { return custom.Get().ok }, func() {
					ui.Button(func() string { return custom.Get().label }).Key("custom").OnClick(func() { take(custom.Peek().value) })
				})
				ui.Show(func() bool { return len(found.Get()) == 0 && !custom.Get().ok }, func() {
					kit.Muted(locales.ReferenceNone())
				})
				ui.For(rows, func(row string) string { return row }, func(row string) {
					if g, ok := strings.CutPrefix(row, "group:"); ok {
						ui.Text(g).Style(entryGroup)
						return
					}
					e := entries[strings.TrimPrefix(row, "entry:")]
					referenceEntry(e, msgs).OnClick(func() { take(e.Value) })
				})
			})
			kit.Link(r.linkLabel, r.link)
		})
	})
}

func referenceEntry(e options.Entry, msgs locales.Messages) ui.Element {
	detail := e.Value
	if e.Detail != "" {
		detail = e.Value + " · " + e.Detail
	}
	return ui.ButtonBase().Key(e.Value).Style(entryRow).Children(func() {
		ui.Text(e.Label(msgs)).Style(entryDetail)
		kit.Muted(detail).Style(s.SingleLine(true))
	})
}

// lines edits a list with a field for each item. A new item starts as an
// empty field, which is no item until it holds text.
func (a *App) lines(id, label, placeholder string, items func() []string, write func([]string)) {
	rows := ui.NewMemoFunc(func() []string {
		rows := items()
		if a.adding.Get() == id {
			rows = append(slices.Clone(rows), "")
		}
		return rows
	}, slices.Equal)
	ui.For(func() []int { return indexes(len(rows.Get())) }, func(i int) int { return i }, func(i int) {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), kit.RowMotion).Children(func() {
			v := follow(func() string {
				if rows := rows.Get(); i < len(rows) {
					return rows[i]
				}
				return ""
			})
			field := ui.TextInput(v).Placeholder(placeholder).Key("field").Style(s.Grow(1), s.MinWidth(0)).Label(label).OnChange(func() {
				list := slices.Clone(rows.Peek())
				list[i] = v.Peek()
				if a.adding.Peek() == id {
					a.adding.Set("")
				}
				write(list)
			})
			if a.focusLine == id && i == len(rows.Peek())-1 {
				field.AutoFocus()
				a.focusLine = ""
			}
			kit.IconButton("remove", trashIcon, locales.ListRemove(), "").OnClick(func() {
				list := ui.Untrack(items)
				if i == len(list) {
					a.adding.Set("")
					return
				}
				write(slices.Delete(slices.Clone(list), i, i+1))
			})
		})
	})
}

// browse asks for a path off the view's thread, where a dialog would hold
// up the frame it was called from.
func (a *App) browse(pick func() string, done func(path string)) {
	go func() {
		if path := pick(); path != "" {
			a.Post(func() { done(path) })
		}
	}()
}
