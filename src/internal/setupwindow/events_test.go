package setupwindow

import (
	"encoding/binary"
	"github.com/gdamore/tcell/v2"
	"testing"
)

func TestCommittedTextStopsAtFirstTerminator(t *testing.T) {
	s := &screen{SimulationScreen: tcell.NewSimulationScreen("UTF-8")}
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	h := host{screen: s, focus: true}
	var e event
	b := e.bytes()
	binary.LittleEndian.PutUint32(b, 0x303)
	copy(b[12:44], []byte("Łx\x00pad"))
	h.dispatch(&e)
	for _, want := range "Łx" {
		k, ok := s.PollEvent().(*tcell.EventKey)
		if !ok || k.Rune() != want {
			t.Fatalf("wanted %q, got %v", want, k)
		}
	}
	if s.HasPendingEvent() {
		t.Fatal("read bytes past the terminator")
	}
	h.focus = false
	h.dispatch(&e)
	if s.HasPendingEvent() {
		t.Fatal("unfocused text reached the UI")
	}
}

func TestScaleShortcutUsesFreshMainKeyboardStroke(t *testing.T) {
	s := &screen{SimulationScreen: tcell.NewSimulationScreen("UTF-8")}
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	h := host{screen: s, focus: true}
	for _, tc := range []struct {
		sym    uint32
		char   byte
		repeat byte
		mod    uint16
		want   tcell.Key
	}{
		{' ', ' ', 0, 0, tcell.KeyRune},
		{' ', ' ', 1, 0, RepeatSpace},
		{' ', ' ', 0, 0, tcell.KeyRune},
		{'=', '=', 0, 0, scalePress},
		{'=', '+', 0, 1, scalePress},
		{'+', '+', 0, 0, scalePress},
		{'-', '-', 0, 0, scalePress},
		{'-', '-', 1, 0, scaleRepeat},
		{scanMask | 87, '+', 0, 0, tcell.KeyRune},
		{'=', '=', 0, 0xc0, tcell.KeyRune},
		{'-', '_', 0, 1, tcell.KeyRune},
	} {
		var down, text event
		b := down.bytes()
		binary.LittleEndian.PutUint32(b, 0x300)
		b[13] = tc.repeat
		binary.LittleEndian.PutUint32(b[20:], tc.sym)
		binary.LittleEndian.PutUint16(b[24:], tc.mod)
		h.dispatch(&down)
		b = text.bytes()
		binary.LittleEndian.PutUint32(b, 0x303)
		b[12] = tc.char
		h.dispatch(&text)
		got := s.PollEvent().(*tcell.EventKey)
		if got.Key() != tc.want || got.Rune() != rune(tc.char) {
			t.Fatalf("sym=%d char=%c wanted %d, got %v", tc.sym, tc.char, tc.want, got)
		}
	}
}
