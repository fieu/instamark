package watermark

import (
	"embed"
	"fmt"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Font is a typeface the text can have.
type Font struct {
	Name   string
	file   string // in fontFiles, or "" for the system's own
	Weight int    // one its file has, as Windows would thicken a lighter one
}

// Fonts are the typefaces to choose from, from Google Fonts but the first.
var Fonts = []Font{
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

// LoadFonts makes the fonts known to the text system, once.
var LoadFonts = sync.OnceValue(func() error {
	for _, f := range Fonts {
		if f.System() {
			continue
		}
		data, err := fontFiles.ReadFile("fonts/" + f.file + ".ttf")
		if err != nil {
			return err
		}
		if err := ui.RegisterFont(data, f.Name); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
})

// FontNamed returns the font called name, or the system's if there is none.
func FontNamed(name string) Font {
	for _, f := range Fonts {
		if f.Name == name {
			return f
		}
	}
	return Fonts[0]
}

// System tells whether the font is the system's own.
func (f Font) System() bool { return f.file == "" }

// family is the font as a CSS font-family, with the system's for the letters
// it lacks.
func (f Font) family() string {
	const system = "system-ui, sans-serif"
	if f.System() {
		return system
	}
	return "'" + f.Name + "', " + system
}
