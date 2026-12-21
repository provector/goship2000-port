// Package setupui owns the SETUP cell interface. The game imports configuration, not this UI.
package setupui

import (
	"errors"
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"gunship2000-assets/internal/atmosphere"
	"gunship2000-assets/internal/distance"

	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/controllers"
	"gunship2000-assets/game/managedassets"
	"gunship2000-assets/game/state"
	"gunship2000-assets/internal/branding"
	"gunship2000-assets/internal/setupwindow"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

const Title = branding.ProductTitle + " Setup Utility by _provector"

type Setting struct {
	ID      string
	Kind    string
	Choices []string
	Step    int // Percentage increment for stepped sliders. Zero keeps the existing behavior.
	Get     func(*configuration.Config) string
	Set     func(*configuration.Config, string) error
}
type UI struct {
	playlist          *playlistEditor
	preview           previewWorker
	arrows            keyboardArrows
	graphical         bool
	captureArmed      atomic.Bool
	pad               setupNavigation
	keyboardFooter    string
	handleKey         func(*tcell.EventKey) *tcell.EventKey
	Location          *configuration.Location
	LocationOverride  string
	pendingLocation   string
	amiga             amigaAvailability
	choicePicker      *tview.List
	writers           sync.WaitGroup
	controllers       *controllerUI
	ControllerBackend func() (controllers.Backend, error)
	App               *tview.Application
	Doc               *configuration.Document
	Help              *tview.TextView
	helpPanel         *helpPanel
	Footer            *tview.TextView
	Menu              *tview.List
	Table             *tview.Table
	Pages             *tview.Pages
	Main              *tview.Flex
	mainIDs           []string
	menu              string
	focus             map[string]int
	settings          []Setting
	presetButtons     *tview.Form
	popup             bool
	directoryPicker   *tview.Box
	busy              bool
	Rebuild           func(func(string)) error
	Saved             bool
}

// tcell resolves named RGB colors to indexed colors on non-truecolor terminals.
var blue = tcell.ColorBlue.TrueColor()
var red = tcell.ColorMaroon.TrueColor()
var yellow = tcell.ColorYellow.TrueColor()
var white = tcell.ColorWhite.TrueColor()
var amber = tcell.NewRGBColor(160, 96, 0)

const setupFooter = "↑↓ Select  ←→ Adjust  Enter OK  Bksp Back  Esc Cancel  D - Debug Menu"

func New(d *configuration.Document) *UI {
	u := &UI{App: tview.NewApplication(), Doc: d, pendingLocation: filepath.Dir(d.Path), focus: map[string]int{}}
	u.Help = tview.NewTextView().SetDynamicColors(true).SetWrap(true).SetWordWrap(true)
	u.Help.SetBackgroundColor(blue)
	u.helpPanel = newHelpPanel(u.Help)
	u.Help.SetTextColor(white)
	u.Menu = tview.NewList().ShowSecondaryText(false).SetMainTextStyle(tcell.StyleDefault.Foreground(yellow).Background(red).Bold(true)).SetSelectedStyle(tcell.StyleDefault.Foreground(yellow).Background(blue).Bold(true)).SetHighlightFullLine(true)
	u.Menu.SetBorder(true).SetBackgroundColor(red)
	u.Table = tview.NewTable().SetSelectable(true, false).SetSelectedStyle(tcell.StyleDefault.Background(blue).Foreground(yellow).Bold(true))
	u.Table.SetBorder(true).SetBackgroundColor(red)
	u.Footer = tview.NewTextView().SetText(setupFooter).SetTextColor(yellow)
	u.Footer.SetBackgroundColor(blue)
	u.Main = tview.NewFlex().SetDirection(tview.FlexRow)
	u.Pages = tview.NewPages().AddPage("main", u.Main, true, true)
	u.App.SetRoot(u.Pages, true).EnableMouse(false)
	lastHeight := 0
	u.App.SetBeforeDrawFunc(func(s tcell.Screen) bool {
		_, h := s.Size()
		// The longer axis tables may shrink below the selected row on resize.
		if c := u.controllers; h != lastHeight && c != nil && !u.popup && (c.screen == "axis" || c.screen == "basic") {
			// A tall viewport can leave tview tracking the last row. Reset
			// that scroll mode before clamping to the selected row on shrink.
			c.table.SetOffset(c.table.GetOffset())
			c.table.Select(c.table.GetSelection())
		}
		lastHeight = h
		u.refreshFooter()
		u.captureArmed.Store(u.controllers.capture != nil)
		rows := 10
		if u.helpPanel.controls {
			rows = controlsPanelRows
		}
		u.Main.ResizeItem(u.helpPanel, min(rows, max(2, h-5)), 0)
		return false
	})
	u.App.SetMouseCapture(func(event *tcell.EventMouse, action tview.MouseAction) (*tcell.EventMouse, tview.MouseAction) {
		if event != nil && action != tview.MouseMove {
			u.padHints(false)
		}
		if u.playlist != nil && event != nil {
			if u.popup {
				return event, action
			}
			if u.Footer.InRect(event.Position()) {
				if action == tview.MouseLeftUp {
					return event, action
				}
				if action == tview.MouseLeftClick {
					u.togglePreview()
					return nil, action
				}
			}
		}
		if u.choicePicker != nil && event != nil && u.choicePicker.InRect(event.Position()) {
			return event, action
		}
		if c := u.controllers; c != nil && event != nil {
			x, y := event.Position()
			if u.popup && c.exitModal != nil && c.exitModal.InRect(x, y) {
				return event, action
			}
			if u.popup && c.levelForm != nil && c.levelForm.InRect(x, y) {
				return event, action
			}
			if !u.popup && c.screen != "" && c.table.InRect(x, y) {
				switch action {
				case tview.MouseLeftUp:
					return event, action
				case tview.MouseLeftClick, tview.MouseLeftDoubleClick:
					left, top, width, height := c.table.GetInnerRect()
					if x < left || x >= left+width || y < top || y >= top+height {
						break
					}
					row, col := c.table.CellAt(x, y)
					if row < 2 || col < 0 || c.table.GetCell(row, col).NotSelectable {
						break
					}
					c.table.Select(row, 0)
					switch {
					case c.screen != "advanced" && col == c.table.GetColumnCount()-1:
						if id, ok := u.levelID(row); ok {
							u.openAxisLevel(row, col, id)
						}
					case c.screen == "basic" && col == 2:
						if id, ok := basicIDAt(row); ok && isAxis(id) {
							u.toggleBasicInvert(row, id)
						}
					default:
						c.table.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(p tview.Primitive) { u.App.SetFocus(p) })
					}
				case tview.MouseScrollUp:
					if c.screen == "advanced" {
						u.widgetKey(tcell.KeyUp)
					} else {
						u.moveAxisRow(-1)
					}
				case tview.MouseScrollDown:
					if c.screen == "advanced" {
						u.widgetKey(tcell.KeyDown)
					} else {
						u.moveAxisRow(1)
					}
				}
				return nil, action
			}
		}
		if (u.menu == "graphics" || u.menu == "settings" || u.menu == "sound" || u.menu == "playlist" || u.menu == "debug" || u.menu == "atmospheric_visibility") && !u.popup && event != nil && u.Table.InRect(event.Position()) {
			switch action {
			case tview.MouseLeftUp:
				// tview synthesizes a click after delivery of the button release.
				return event, action
			case tview.MouseScrollUp, tview.MouseScrollDown:
				return event, action
			case tview.MouseLeftClick:
				row, col := u.Table.CellAt(event.Position())
				if row >= 0 && row < len(u.settings) && (u.menu == "debug" || u.menu == "atmospheric_visibility" || u.settings[row].Kind == "distance") {
					u.Table.Select(row, 0)
					s := u.settings[row]
					if step := s.Step; step > 0 || s.Kind == "distance" {
						if col == 1 {
							left, _, width := u.Table.GetCell(row, 1).GetLastPosition()
							x, _ := event.Position()
							barWidth := volumeBarWidth
							if s.Kind == "distance" {
								barWidth = 2 * u.Doc.Config.GPU.Limit()
							}
							end := min(width, barWidth) - 1
							if end > 0 && x >= left && x <= left+end {
								if s.Kind == "distance" {
									u.change(row, s.Choices[((x-left)*u.Doc.Config.GPU.Limit()+end/2)/end])
									return nil, action
								}
								steps := 100 / step
								u.change(row, strconv.Itoa(step*(((x-left)*steps+end/2)/end)))
							}
						}
					} else {
						u.activate(row)
					}
					return nil, action
				}
				if row >= 0 && row < len(u.settings) && (portChoice(u.settings[row].ID) || u.settings[row].ID == "amiga_squad_formation_ambience" || u.settings[row].ID == "gps_divisor" || u.settings[row].ID == "controller_pointer_speed" || u.menu == "sound" || u.menu == "playlist") {
					if u.Table.GetCell(row, 0).NotSelectable {
						return nil, action
					}
					u.Table.Select(row, 0)
					u.activate(row)
				}
			}
		}
		if u.directoryPicker != nil && event != nil && u.directoryPicker.InRect(event.Position()) {
			return event, action
		}
		if buttons := u.presetButtons; buttons != nil && event != nil {
			for i := 0; i < buttons.GetButtonCount(); i++ {
				if buttons.GetButton(i).InRect(event.Position()) {
					return event, action
				}
			}
		}
		return nil, action
	})
	u.handleKey = func(e *tcell.EventKey) *tcell.EventKey {
		if e.Key() == setupwindow.RepeatSpace {
			if u.playlist != nil && u.App.GetFocus() == u.Table {
				return nil
			}
			e = tcell.NewEventKey(tcell.KeyRune, ' ', e.Modifiers())
		}
		if e.Key() == setupwindow.UIRefreshKey {
			u.pollPreview()
			return nil
		}
		if e.Key() == tcell.KeyRune && e.Modifiers()&tcell.ModAlt != 0 && e.Modifiers()&tcell.ModCtrl == 0 && (e.Rune() == 'd' || e.Rune() == 'D') {
			u.RevealDebug()
			return nil
		}
		if v, handled := u.controllerInput(e); handled {
			return v
		}
		if e.Key() == tcell.KeyCtrlC {
			if !u.busy {
				u.App.Stop()
			}
			return nil
		}
		back := e.Key() == tcell.KeyBackspace || e.Key() == tcell.KeyBackspace2
		if u.busy && (back || e.Key() == tcell.KeyEscape) {
			return nil
		}
		if back && u.popup {
			if _, editing := u.App.GetFocus().(*tview.InputField); editing {
				return e
			}
			u.closePopup()
			return nil
		}
		if e.Key() == tcell.KeyEscape && u.popup {
			u.closePopup()
			return nil
		}
		if back || e.Key() == tcell.KeyEscape {
			if u.menu != "" {
				u.back()
			} else if !back {
				u.App.Stop()
			}
			return nil
		}
		return e
	}
	u.App.SetInputCapture(u.handleKey)
	// The home list owns plain D. Editors, pickers and other menus keep
	// their regular rune handling.
	u.Menu.SetInputCapture(func(e *tcell.EventKey) *tcell.EventKey {
		if e.Key() == tcell.KeyRune && e.Modifiers()&^tcell.ModShift == 0 && (e.Rune() == 'd' || e.Rune() == 'D') {
			if i := slices.Index(u.mainIDs, "debug"); i >= 0 {
				u.mainIDs = slices.Delete(u.mainIDs, i, i+1)
				u.Menu.RemoveItem(i)
			} else {
				u.RevealDebug()
			}
			return nil
		}
		return e
	})
	u.Menu.SetChangedFunc(func(i int, _, _ string, _ rune) {
		u.showHelp(u.mainIDs[i])
	})
	u.Table.SetSelectionChangedFunc(func(row, col int) {
		if u.playlist != nil {
			if u.playlist.previewRow != row {
				u.stopPreview()
			}
			u.playlistHelp(row)
			return
		}
		if row < len(u.settings) {
			u.focus[u.menu] = row
			u.showHelp(u.settings[row].ID)
		}
	})
	u.Table.SetSelectedFunc(func(row, col int) { u.activate(row) })
	u.Table.SetInputCapture(func(e *tcell.EventKey) *tcell.EventKey {
		r, _ := u.Table.GetSelection()
		if u.playlist != nil {
			switch {
			case e.Key() == tcell.KeyLeft:
				u.setTrackSource(r, configuration.EditionPC)
				return nil
			case e.Key() == tcell.KeyRight:
				u.setTrackSource(r, configuration.EditionAmiga)
				return nil
			case e.Key() == tcell.KeyRune && e.Rune() == ' ':
				u.togglePreview()
				return nil
			}
		}
		if r >= 0 && r < len(u.settings) && u.settings[r].Kind == "distance" && (e.Key() == tcell.KeyLeft || e.Key() == tcell.KeyRight) {
			delta := 1
			if e.Key() == tcell.KeyLeft {
				delta = -1
			}
			u.adjustDistance(r, delta)
			return nil
		}
		if r >= 0 && r < len(u.settings) && u.settings[r].Kind == "level" {
			setting := u.settings[r]
			n, _ := strconv.Atoi(setting.Get(&u.Doc.Config))
			if setting.Step > 0 && (e.Key() == tcell.KeyLeft || e.Key() == tcell.KeyRight) {
				steps, _ := adjustLevel(e.Key(), n/setting.Step, 0, 100/setting.Step)
				u.change(r, strconv.Itoa(steps*setting.Step))
				return nil
			}
			if setting.ID == "gps_divisor" {
				if n, ok := adjustLevel(e.Key(), n, 1, 16); ok {
					u.change(r, strconv.Itoa(n))
					return nil
				}
				return e
			}
			lo := 0
			if u.settings[r].ID == "controller_pointer_speed" {
				lo = -100
			}
			if n, ok := adjustLevel(e.Key(), n, lo, 100); ok {
				u.change(r, strconv.Itoa(n))
				return nil
			}
		}
		return e
	})

	u.initControllers()
	u.mainIDs = []string{"graphics", "sound", "controls", "settings", "rebuild", "convert_replays", "discard", "save"}
	for i, id := range u.mainIDs {
		u.insertMainItem(i, id)
	}
	u.home()
	return u
}
func (u *UI) text(id string) configuration.Text {
	if u.Doc.Config.GPU.OpenGL && id == "modern_defaults" {
		return configuration.Text{Label: "Load Modern Defaults", Tooltip: "Set OpenGL at 1600x1200 and 60fps, VSync off, Wind Cycle, Enhanced weather and Modern terrain and water."}
	}
	t, ok := u.Doc.Config.UI[id]
	if ok {
		return t
	}
	if t, ok = configuration.DefaultText()[id]; ok {
		return t
	}
	return configuration.Text{Label: id, Tooltip: id}
}
func (u *UI) showHelp(id string) {
	if u.playlist != nil {
		row, _ := u.Table.GetSelection()
		u.playlistHelp(row)
		return
	}
	u.helpPanel.buttonPreviewAxis = ""
	t := u.text(id)
	s := t.Tooltip
	if help := u.availabilityHelp(id); help != "" {
		s += "\n" + help
	}
	if id == "original" {
		s += "\nSuggested Custom folder: " + configuration.Relative(u.Doc.InstallDirectory(), configuration.DefaultOriginal)
	}
	if id == "saves_location" {
		s += "\n" + u.pendingLocation
		if u.LocationOverride != "" {
			s += " (set by " + u.LocationOverride + ")"
		}
	}
	if id == "saves" {
		s += "\nUser data: " + filepath.Dir(u.Doc.Path)
	}
	if id == "log_name" {
		s += "\nPath: " + configuration.LogPath(filepath.Dir(u.Doc.Path), u.Doc.Config.Logging)
	}
	u.helpPanel.controls = u.menu == "controls"

	for _, setting := range u.settings {
		if u.menu != "" && setting.ID == id {
			value := ""
			if setting.Get != nil {
				value = u.displayValue(setting, &u.Doc.Config)
			} else if id == "joystick" {
				value = u.controllerName()
			}
			label := t.Label
			if value != "" {
				label += ": " + value
			}
			s = label + "\n" + s
			break
		}
	}
	if id == "collective_mode" || id == "collective_source_override" {
		if p, ok := u.controllers.session.Profiles[u.controllers.session.Selected]; ok {
			source, reason := controllers.CollectiveSource(p)
			if id == "collective_mode" {
				s = collectiveHelp(controllers.CollectiveMode(p))
			} else {
				detail := "Using " + source + " (automatic)"
				if p.CollectiveSource != "" {
					detail = "Using " + source + " (your selection)"
				} else if strings.HasPrefix(reason, "unknown mechanics") {
					detail = "Unknown controller type. Using centered stick."
				}
				s = t.Tooltip + "\n" + detail
			}
		}
	}
	u.Help.SetText(tview.Escape(s))
}
func (u *UI) insertMainItem(index int, id string) {
	label := u.text(id).Label
	if id == "graphics" || id == "sound" || id == "controls" || id == "settings" || id == "debug" {
		label = strings.ToUpper(label)
	}
	u.Menu.InsertItem(index, tview.Escape(label), "", 0, func() {
		switch id {
		case "save":
			u.saveAndExit(false)
		case "discard":
			u.App.Stop()
		case "convert_replays":
			u.convertReplays()
		case "rebuild":
			u.rebuild()
		default:
			u.open(id)
		}
	})
}

// RevealDebug inserts one session-local row without rebuilding the current
// page. The list keeps the selected action even when its row moves.
func (u *UI) saveAndExit(confirmed bool) {
	var err error
	if u.pendingLocation != filepath.Dir(u.Doc.Path) {
		if u.Location == nil || u.LocationOverride != "" {
			u.message("Saves Location is set by the launch options.")
			return
		}
		err = u.Location.SwitchData(u.pendingLocation, confirmed, u.saveSession, state.ValidateStoredRoster)
	} else {
		err = u.saveSession()
	}
	if errors.Is(err, configuration.ErrExistingLocation) {
		m := tview.NewModal().SetText(tview.Escape("Use the existing careers and settings in " + u.pendingLocation + " on the next launch? Changes made here are saved to the current store.")).AddButtons([]string{"Cancel", "Switch"}).SetDoneFunc(func(i int, _ string) {
			u.closePopup()
			u.App.SetFocus(u.Menu)
			if i == 1 {
				u.saveAndExit(true)
			}
		})
		m.SetBackgroundColor(amber)
		u.overlay(m, 74, 12)
		return
	}
	if err != nil {
		u.message(err.Error())
		return
	}
	u.Saved = true
	u.App.Stop()
}
func (u *UI) RevealDebug() {
	if slices.Contains(u.mainIDs, "debug") {
		return
	}
	i := slices.Index(u.mainIDs, "rebuild")
	u.mainIDs = slices.Insert(u.mainIDs, i, "debug")
	u.insertMainItem(i, "debug")
}

func (u *UI) home() {
	u.App.EnableMouse(false)
	u.menu = ""
	u.body(u.Menu)
	u.App.SetFocus(u.Menu)
	u.showHelp(u.currentID())
}
func (u *UI) open(id string) {
	u.App.EnableMouse(id == "graphics" || id == "settings" || id == "sound" || id == "debug" || id == "atmospheric_visibility")
	if id == "settings" || id == "sound" {
		u.refreshAmigaAvailability()
	}
	remember := u.focus[id]
	u.menu = id
	u.settings = catalogueFor(id, u.Doc.Config.GPU)
	u.Table.Clear().SetFixed(0, 0)
	u.Table.SetTitle("")
	if id == "settings" || id == "atmospheric_visibility" {
		u.Table.SetTitle(tview.Escape(strings.ToUpper(u.text(id).Label)))
	}
	for i := range u.settings {
		u.row(i)
	}
	u.body(u.Table)
	u.App.SetFocus(u.Table)
	r := min(remember, len(u.settings)-1)
	u.Table.Select(max(0, r), 0)
	if len(u.settings) > 0 {
		u.showHelp(u.settings[max(0, r)].ID)
	}
}
func (u *UI) displayValue(s Setting, config *configuration.Config) string {
	if s.ID == "original" {
		if config.OriginalSource == configuration.OriginalUnselected {
			return "Choose Steam, GOG or Custom"
		}
		selected, _ := managedassets.PreferredInstallation(*config, u.Doc.InstallDirectory(), nil)
		return selected.String()
	}
	if s.ID == "amiga_installation" && config.AmigaInstallation == "" {
		return configuration.DefaultAmigaInstallation + "/"
	}
	if s.Kind == "location" {
		return u.pendingLocation
	}
	value := s.Get(config)
	if s.ID == "renderer" {
		return configuration.RendererLabel(value)
	}
	if s.Kind == "choice" || s.Kind == "cycle" {
		if choice, ok := u.text(s.ID).Choices[value]; ok {
			value = choice.Label
		}
	}
	return value
}

const distanceWidth = 2 * distance.Extreme

func (u *UI) adjustDistance(row, delta int) {
	s := u.settings[row]
	d := u.Doc.Config.Runtime.Distance
	g := u.Doc.Config.GPU
	g.Adjust(&d, s.ID == "object_distance", delta)
	d = g.Levels(d)
	level := d.Terrain
	if s.ID == "object_distance" {
		level = d.Objects
	}
	u.change(row, s.Choices[level])
}

func (u *UI) row(i int) {

	s := u.settings[i]
	value := ""
	if s.Kind == "collective_mode" || s.Kind == "collective_source" {
		value = u.collectiveSettingValue(s.Kind)
	}
	if s.ID == "joystick" {
		value = u.controllerName()
	}
	if s.Get != nil || s.Kind == "location" {
		value = u.displayValue(s, &u.Doc.Config)
	}
	if s.Kind == "distance" {
		d := u.Doc.Config.GPU.DisplayDistance(u.Doc.Config.Runtime)
		top := u.Doc.Config.GPU.Limit()
		level, limit := d.Terrain, top
		if s.ID == "object_distance" {
			level, limit = d.Objects, d.Terrain
		}
		if u.Doc.Config.GPU.Renderer(u.Doc.Config.Runtime) == configuration.Integer {
			limit = 0
		}
		bar := levelFill(level, 0, top, 2*top)
		value = string([]rune(bar)[:2*limit]) + strings.Repeat("-", 2*(top-limit)) + " " + s.Choices[level]
	}
	if s.Kind == "level" {
		n, _ := strconv.Atoi(value)
		value = volumeBar(n)
		if s.ID == "profile_start" || s.ID == "profile_full" || s.ID == "profile_amount" {
			profiles := u.Doc.Config.Atmosphere.Independent()
			for j, p := range profiles {
				if u.settings[2].Get(&u.Doc.Config) != atmosphere.Names[j] {
					continue
				}
				start, full := p.DistanceLabels()
				label := start
				if s.ID == "profile_full" {
					label = full
				}
				if s.ID == "profile_amount" {
					label = fmt.Sprintf("%g%%", p.Maximum)
				}
				value = levelFill(n, 0, 100, 14) + " " + label
			}
		}
		if s.ID == "gps_divisor" {
			value = fmt.Sprintf("%s %d", levelFill(n, 1, 16, 20), n)
		}
		if s.ID == "controller_pointer_speed" {
			value = fmt.Sprintf("%s %+d", levelFill(n, -100, 100, 20), n)
		}
	}
	if s.Kind == "disabled" {
		value = "Unavailable"
	}
	color := white
	if s.Kind == "info" {
		color = tcell.ColorSilver
	}
	if u.amiga.unavailable(s.ID) != "" && (s.ID == "amiga_squad_formation_ambience" || (s.Get != nil && s.Get(&u.Doc.Config) == "amiga")) {
		value += " (unavailable)"
		color = tcell.ColorSilver
	}
	label := u.text(s.ID).Label
	if s.Kind == "basic" || s.Kind == "controller_advanced" || s.Kind == "controller_axis" || s.Kind == "advanced" || s.Kind == "logging" || s.Kind == "device" {
		label = strings.ToUpper(label)
	}
	u.Table.SetCell(i, 0, tview.NewTableCell(tview.Escape(label)).SetTextColor(yellow).SetBackgroundColor(red).SetAttributes(tcell.AttrBold))
	if u.menuColumns() > 1 {
		u.Table.SetCell(i, 1, tview.NewTableCell(tview.Escape(value)).SetTextColor(color).SetBackgroundColor(red).SetAttributes(tcell.AttrBold))
	}
}
func (u *UI) change(row int, value string) {
	s := u.settings[row]
	c := u.Doc.Config
	if (s.ID == "amiga_squad_formation_ambience" || value == "amiga") && u.amiga.unavailable(s.ID) != "" {
		u.showHelp(s.ID)
		return
	}
	if s.Set == nil {
		return
	}
	if e := s.Set(&c, value); e != nil {
		u.message(e.Error())
		return
	}
	if e := c.Validate(); e != nil {
		u.message(e.Error())
		return
	}
	u.Doc.Config = c
	if s.ID == "renderer" {
		u.focus[u.menu] = row
		u.open(u.menu)
		return
	}
	for i := range u.settings {
		u.row(i)
	}
	u.showHelp(s.ID)
}
func (u *UI) activate(row int) {
	if u.playlist != nil {
		u.activatePlaylist(row)
		return
	}
	if row >= 0 && row < len(u.settings) {
		switch u.settings[row].Kind {
		case "playlist":
			u.openPlaylist()
			return
		case "collective_mode", "collective_source":
			u.chooseCollective(u.settings[row].Kind == "collective_source")
			return
		case "reset_bindings":
			u.resetBindings()
			return
		case "device":
			u.deviceChoices()
			return
		case "basic":
			u.openControllerEditor("basic")
			return
		case "controller_advanced":
			u.openControllerEditor("advanced")
			return
		case "controller_axis":
			u.openControllerEditor("axis")
			return
		}
	}
	if row < 0 || row >= len(u.settings) {
		return
	}
	s := u.settings[row]
	if u.menu == "sound" || s.ID == "amiga_squad_formation_ambience" {
		u.refreshAmigaAvailability()
		u.row(row)
	}
	if s.ID == "original" {
		u.selectInstallation(row, managedassets.InstalledGames())
		return
	}
	switch s.Kind {
	case "preset":
		u.confirmGraphicsPreset(s.ID)
	case "toggle":
		u.change(row, "")
	case "choice":
		u.choose(row)
	case "distance":
		u.adjustDistance(row, 1)
	case "cycle":
		for i, k := range s.Choices {
			if s.Get(&u.Doc.Config) == k {
				u.change(row, s.Choices[(i+1)%len(s.Choices)])
				break
			}
		}
	case "location":
		if u.LocationOverride != "" {
			u.message("Saves Location is fixed by " + u.LocationOverride + " for this launch.")
			return
		}
		u.input(row)
	case "level", "input":
		if s.Step == 0 {
			u.input(row)
		}
	case "action":
		u.change(row, "")
	case "atmospheric_visibility":
		u.open(s.Kind)
	case "disabled":
		u.message(u.text(s.ID).Tooltip)
	case "back":
		u.back()
	case "advanced":
		u.open("advanced")
	case "logging":
		u.open("logging")
	case "rebuild":
		u.rebuild()
	case "commands":
		u.commands()
	}
}
func (u *UI) overlay(p tview.Primitive, w, h int) {
	u.resetNavigationRepeat()
	u.popup = true
	u.refreshFooter()
	center := tview.NewFlex().AddItem(nil, 0, 1, false).AddItem(tview.NewFlex().SetDirection(tview.FlexRow).AddItem(nil, 0, 1, false).AddItem(p, h, 0, true).AddItem(nil, 0, 1, false), w, 0, true).AddItem(nil, 0, 1, false)
	u.Pages.AddPage("popup", center, true, true)
	u.App.SetFocus(p)
}
func (u *UI) closePopup() {
	u.resetNavigationRepeat()
	u.choicePicker = nil
	if u.directoryPicker != nil {
		u.App.EnableMouse(u.menu == "graphics" || u.menu == "settings" || u.menu == "sound")
		u.directoryPicker = nil
	}

	if u.presetButtons != nil {
		u.App.EnableMouse(u.menu == "graphics" || u.menu == "settings" || u.menu == "sound")
		u.presetButtons = nil
	}
	if u.controllers != nil {
		u.controllers.devicePicker = nil
	}
	u.Pages.RemovePage("popup")
	u.popup = false
	u.refreshFooter()
	if u.menu == "" {
		u.App.SetFocus(u.Menu)
	} else {
		u.App.SetFocus(u.Table)
	}
	u.showHelp(u.currentID())
}
func portChoice(id string) bool {
	return id == "port_preset" || id == "longbow_cockpit" || id == "visibility" || id == "pattern_motion" || id == "force_visibility"
}

func (u *UI) choose(row int) {
	s := u.settings[row]
	var values []pickerValue
	for _, key := range s.Choices {
		key := key
		t, ok := u.text(s.ID).Choices[key]
		if !ok {
			t.Label = key
		}
		disabled := key == "amiga" && u.amiga.unavailable(s.ID) != ""
		values = append(values, pickerValue{Key: key, Label: t.Label, Disabled: disabled, Accept: func() {
			if key == "amiga" {
				u.refreshAmigaAvailability()
				if u.amiga.unavailable(s.ID) != "" {
					u.showHelp(s.ID)
					return
				}
			}
			u.closePopup()
			if s.ID == "sound_preset" {
				u.confirmPreset(s.ID, map[string]string{"music_edition": key, "menu_effects_edition": key, "sim_effects_edition": key, "speech_edition": key, "rotor_edition": key}, true)
				return
			}
			u.change(row, key)
		}})
	}
	list := valuePicker(u.text(s.ID).Label, values, s.Get(&u.Doc.Config))

	if u.menu == "sound" || portChoice(s.ID) {
		u.choicePicker = list
	}
	list.SetChangedFunc(func(i int, _, _ string, _ rune) {
		if i >= 0 && i < len(s.Choices) {
			q := u.text(s.ID).Choices[s.Choices[i]]
			if s.Choices[i] == "amiga" && u.amiga.unavailable(s.ID) != "" {
				q.Tooltip = u.availabilityHelp(s.ID)
			}
			u.Help.SetText(tview.Escape(u.text(s.ID).Tooltip + "\n" + q.Tooltip))
		}
	})
	list.SetInputCapture(func(e *tcell.EventKey) *tcell.EventKey {
		if e.Key() == tcell.KeyEscape {
			u.closePopup()
			u.showHelp(s.ID)
			return nil
		}
		return e
	})
	u.overlay(list, 58, min(17, len(s.Choices)+2))
}
func (u *UI) input(row int) {
	s := u.settings[row]
	f := tview.NewForm()
	f.SetBackgroundColor(amber)
	f.SetLabelColor(yellow).SetFieldTextColor(white).SetFieldBackgroundColor(blue).SetButtonTextColor(yellow).SetButtonBackgroundColor(blue)
	f.SetBorder(true).SetTitle(tview.Escape(u.text(s.ID).Label))
	if s.ID == "amiga_installation" {
		f.AddInputField("Folder", s.Get(&u.Doc.Config), 42, nil, nil)
		f.GetFormItem(0).(*tview.InputField).SetPlaceholder(configuration.DefaultAmigaInstallation + "/")
		u.directoryPicker = f.Box
		u.App.EnableMouse(true)
	} else {
		f.AddInputField("Value", u.displayValue(s, &u.Doc.Config), 32, nil, nil)
	}
	f.AddButton("Apply", func() {
		v := f.GetFormItem(0).(*tview.InputField).GetText()
		u.closePopup()
		if s.Kind == "location" {
			if !filepath.IsAbs(v) {
				u.message("Enter an absolute path to a player-data folder.")
				return
			}
			u.pendingLocation = filepath.Clean(v)
			u.row(row)
			u.showHelp(s.ID)
			return
		}
		u.change(row, v)
	})
	f.AddButton("Cancel", u.closePopup)
	f.SetCancelFunc(u.closePopup)
	buttonArrows(f)
	u.overlay(f, 64, 9)
}
func (u *UI) message(text string) {
	m := tview.NewModal().SetText(tview.Escape(text)).AddButtons([]string{"OK"}).SetDoneFunc(func(_ int, _ string) {
		u.closePopup()
		if u.menu == "" {
			u.App.SetFocus(u.Menu)
		}
	})
	m.SetBackgroundColor(amber)
	m.SetTextColor(white).SetButtonTextColor(yellow).SetButtonBackgroundColor(blue)
	u.overlay(m, 70, 12)
}
func (u *UI) Run() error {
	defer u.writers.Wait()
	defer u.preview.close()

	return u.App.Run()
}
func (u *UI) rebuild() { u.runRebuild() }

// Static equal-size, midpoint-aligned preview crosses; no hardware sampling.
const NeutralAxes = "        Pitch               Collective\n          ░                     ░\n          ░                     ░\n      ░░░░█░░░░             ░░░░█░░░░\n          ░                     ░\n          ░                     ░\n      Roll/Bank             Yaw/Rotor"

func (u *UI) body(p tview.Primitive) {
	u.resetNavigationRepeat()
	footer := setupFooter
	if table, ok := p.(*tview.Table); ok {
		axisEditor := u.controllers != nil && table == u.controllers.table &&
			(u.controllers.screen == "basic" || u.controllers.screen == "axis")
		p = fullWidthTable(table, axisEditor)
		if axisEditor {
			footer = "↑↓ Row  ←→ Adjust  Enter Select  Bksp Back  Esc Cancel"
			if u.controllers.screen == "basic" {
				footer = "↑↓ Row  ←→ Adjust  Enter Bind/OK  Space Invert  Bksp Back  Esc Cancel"
			}
		}
	}
	u.setFooter(footer)
	u.Main.Clear()
	u.Main.AddItem(u.helpPanel, 10, 0, false).AddItem(p, 0, 1, true).AddItem(u.Footer, 1, 0, false)
}
func (u *UI) setFooter(footer string) {
	if u.graphical {
		footer = strings.ReplaceAll(footer, "  ", " ") + "  +/- UI Scale"
	}
	u.keyboardFooter = footer
	u.refreshFooter()
}
func (u *UI) back() {
	if u.playlist != nil {
		u.playlistBack()
		return
	}
	if u.menu == "advanced" || u.menu == "logging" || u.menu == "atmospheric_visibility" {
		u.open("debug")
	} else if u.menu != "" {
		u.home()
	}
}
func (u *UI) currentID() string {
	if u.menu == "" {
		return u.mainIDs[u.Menu.GetCurrentItem()]
	}
	r, _ := u.Table.GetSelection()
	if r >= 0 && r < len(u.settings) {
		return u.settings[r].ID
	}
	return "back"
}

const volumeBarWidth = 20

func volumeBar(n int) string {
	return fmt.Sprintf("%s %3d%%", levelFill(n, 0, 100, volumeBarWidth), n)
}

func (u *UI) menuColumns() int {
	for _, s := range u.settings {
		if s.Get != nil || s.ID == "joystick" || s.Kind == "disabled" {
			return 2
		}
	}
	return 1
}
