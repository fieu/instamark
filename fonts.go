package main

import (
	"embed"
	"fmt"
	"sync"

	"github.com/egoist/mygo/ui"
)

// font is a typeface the text can have.
type font struct {
	name   string
	file   string // in fontFiles, or "" for the system's own
	weight int    // one its file has, as Windows would thicken a lighter one
}

// fonts are the typefaces to choose from, from Google Fonts but the first.
var fonts = []font{
	{"System", "", 600},
	{"Montserrat", "Montserrat", 600},
	{"Poppins", "Poppins", 600},
	{"Oswald", "Oswald", 600},
	{"Bebas Neue", "BebasNeue", 400},
	{"Orbitron", "Orbitron", 600},
	{"Playfair Display", "PlayfairDisplay", 600},
	{"Cinzel", "Cinzel", 600},
	{"Roboto Slab", "RobotoSlab", 600},
	{"Space Mono", "SpaceMono", 700},
	{"Caveat", "Caveat", 600},
	{"Dancing Script", "DancingScript", 600},
	{"Pacifico", "Pacifico", 400},
	{"Permanent Marker", "PermanentMarker", 400},
}

//go:embed fonts/*.ttf
var fontFiles embed.FS

// loadFonts makes the fonts known to the text system, once.
var loadFonts = sync.OnceValue(func() error {
	for _, f := range fonts {
		if f.system() {
			continue
		}
		data, err := fontFiles.ReadFile("fonts/" + f.file + ".ttf")
		if err != nil {
			return err
		}
		if err := ui.RegisterFont(data, f.name); err != nil {
			return fmt.Errorf("%s: %w", f.name, err)
		}
	}
	return nil
})

// fontNamed returns the font called name, or the system's if there is none.
func fontNamed(name string) font {
	for _, f := range fonts {
		if f.name == name {
			return f
		}
	}
	return fonts[0]
}

func (f font) system() bool { return f.file == "" }

// family is the font as a CSS font-family, with the system's for the letters
// it lacks.
func (f font) family() string {
	const system = "system-ui, sans-serif"
	if f.system() {
		return system
	}
	return "'" + f.name + "', " + system
}
