package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"instamark/internal/video"
)

func TestCheckForUpdates(t *testing.T) {
	a := newApp()
	checks := 0
	a.checkUpdate = func() { checks++ }
	tt := ui.NewTester(a.view, 940, 620)
	click(t, tt, "Check for Updates…")
	if checks != 1 {
		t.Errorf("checked %d times", checks)
	}
}

func TestQuitDuringExport(t *testing.T) {
	for _, test := range []struct {
		name        string
		phase       phase
		stop        bool
		asks, quits bool
	}{
		{"not exporting", editing, false, false, true},
		{"exporting, kept", exporting, false, true, false},
		{"exporting, stopped", exporting, true, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newApp()
			a.phase.Set(test.phase)
			a.video.Set(&video.Video{})
			asked := false
			a.askToStop = func() bool { asked = true; return test.stop }
			if quits := a.mayQuit(); quits != test.quits || asked != test.asks {
				t.Errorf("quits %v, asked %v", quits, asked)
			}
			if exports := a.phase.Peek() == exporting; exports != (test.asks && !test.stop) {
				t.Errorf("exporting afterwards: %v", exports)
			}
		})
	}
}

func TestQuitWhileAsked(t *testing.T) {
	a := newApp()
	a.phase.Set(exporting)
	a.video.Set(&video.Video{})
	asked := 0
	a.askToStop = func() bool {
		asked++
		if asked == 1 && a.mayQuit() {
			t.Error("quits before the answer")
		}
		return true
	}
	if !a.mayQuit() || asked != 1 {
		t.Errorf("asked %d times", asked)
	}
}
