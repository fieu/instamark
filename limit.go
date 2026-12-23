package main

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// customLimit is the option of limitMenu that asks for a number. The others are
// values of limits.
const customLimit = "custom"

var limitProblem = fmt.Sprintf("Type a file size from %d to %d MB, without decimals.", minLimit, maxLimit)

// limitMenu is the menu of file sizes, and the field to type another in. The
// limit follows what is typed while that is one; export refuses the rest.
func (a *app) limitMenu(tip string) {
	first := a.limit.Peek()
	if a.ownLimit.Peek() {
		first = customLimit
	}
	chosen := ui.NewSignal(first)
	asked := false // for the field, just now
	use := func(limit string) {
		a.limit.Set(limit)
		if a.problem.Peek() == limitProblem {
			a.problem.Set("")
		}
	}
	ui.Watch(chosen.Get, func(v, _ string) {
		if v != customLimit {
			a.ownLimit.Set(false)
			use(v)
		} else if !a.ownLimit.Peek() {
			asked = true
			a.typedLimit.Set(a.limit.Peek())
			a.ownLimit.Set(true)
		}
	})
	ui.Watch(a.typedLimit.Get, func(typed, _ string) {
		if limit, ok := parseLimit(typed); ok && a.ownLimit.Peek() {
			use(limit)
		}
	})
	menu("File size", chosen, append(slices.Clone(limits), choice{customLimit, "Custom…"}), tip)
	ui.Show(a.ownLimit.Get, func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(0, 0, 0, 62)).Children(func() { // under the menu
			field := ui.TextInput(a.typedLimit).MaxLength(6).Label("File size in MB").Style(s.Width(64), s.Shrink(0))
			if _, ok := parseLimit(a.typedLimit.Peek()); asked || !ok {
				field.AutoFocus()
			}
			asked = false
			ui.Text(fmt.Sprintf("MB, %d to %d", minLimit, maxLimit)).Style(small)
		})
	})
}

// limitName is how the folded controls call the limit.
func (a *app) limitName() string {
	if !a.ownLimit.Get() {
		return nameOf(limits, a.limit.Get())
	}
	limit, ok := parseLimit(a.typedLimit.Get())
	if !ok {
		return "Custom file size not set"
	}
	return "Under " + limit + " MB"
}
