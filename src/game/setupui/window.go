package setupui

import (
	"github.com/rivo/tview"
	"gunship2000-assets/internal/setupwindow"
)

func (u *UI) RunWindow() error {
	u.graphical = true
	u.setFooter(u.Footer.GetText(false))
	return setupwindow.Run(Title, u.App, u.Run, u.ControllerBackend, setupwindow.NavigationInput{Sample: u.sampleNavigation, CaptureArmed: u.captureArmed.Load, PhysicalActivity: u.keyboardActivity, VerticalKey: u.verticalKey, TickVerticalKey: u.tickVerticalKey}, func() {
		u.stopPreview()
		u.arrows = keyboardArrows{}
		u.resetNavigationRepeat()
		u.pad.release = nil
		u.pad.connected = false
		u.pad.opening = false
		c := u.controllers
		if c.capture != nil || c.rearm != nil || c.pending != nil {
			c.capture = nil
			c.rearm = nil
			c.pending = nil
			c.wizard = false
			u.closeControllerPopup()
			u.controllerHelp("Capture cancelled when SETUP lost focus. Your previous binding is unchanged.")
		}
	}, func() {
		if !u.busy {
			u.App.Stop()
		}
	}, setupwindow.ScaleOptions{
		Preferred: u.Doc.Config.SetupUIScaleQuarters,
		Allow: func() bool {
			c := u.controllers
			_, editing := u.App.GetFocus().(*tview.InputField)
			return !editing && !u.busy && !u.popup && c.capture == nil && c.rearm == nil && c.pending == nil
		},
		Changed: func(quarters int) { u.Doc.Config.SetupUIScaleQuarters = quarters },
	})
}
