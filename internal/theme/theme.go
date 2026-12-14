// Package theme defines semantic colour tokens shared by all screens.
package theme

type Palette struct {
	ID, Name                                                                  string
	Background, Surface, Text, Muted, Primary, Accent, Border, Success, Error string
}

var palettes = []Palette{
	{"neon", "Neonwave", "#100D1D", "#191329", "#F0EAFB", "#AAA0BD", "#C084FC", "#67E8F9", "#55416E", "#86EFAC", "#FDA4AF"},
	{"dusk", "Dusk", "#17121B", "#261C2A", "#FFF1F2", "#C4A6BA", "#F0ABFC", "#FDBA74", "#69465F", "#BEF264", "#FDA4AF"},
	{"ice", "Ice", "#081820", "#102630", "#ECFEFF", "#94B8C4", "#67E8F9", "#A5B4FC", "#365B6B", "#6EE7B7", "#FDA4AF"},
}

func All() []Palette { return append([]Palette(nil), palettes...) }

func Lookup(id string) (Palette, bool) {
	for _, p := range palettes {
		if p.ID == id {
			return p, true
		}
	}
	return Palette{}, false
}

func Next(id string, delta int) string {
	for i, p := range palettes {
		if p.ID == id {
			return palettes[(i+delta%len(palettes)+len(palettes))%len(palettes)].ID
		}
	}
	return palettes[0].ID
}
