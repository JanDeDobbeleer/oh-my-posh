package color

import (
	"errors"
	"testing"

	"github.com/alecthomas/assert"
	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"
	"github.com/jandedobbeleer/oh-my-posh/src/template"
)

func TestGetAnsiFromColorString(t *testing.T) {
	cases := []struct {
		Case       string
		Expected   Ansi
		Color      Ansi
		Background bool
		Color256   bool
	}{
		{Case: "256 color", Expected: Ansi("38;5;99"), Color: "99", Background: false},
		{Case: "256 color", Expected: Ansi("38;5;122"), Color: "122", Background: false},
		{Case: "Invalid background", Expected: emptyColor, Color: "invalid", Background: true},
		{Case: "Invalid background", Expected: emptyColor, Color: "invalid", Background: false},
		{Case: "Hex foreground", Expected: Ansi("38;2;170;187;204"), Color: "#AABBCC", Background: false},
		{Case: "Hex background", Expected: Ansi("48;2;170;187;204"), Color: "#AABBCC", Background: true},
		{Case: "Base 8 foreground", Expected: Ansi("31"), Color: "red", Background: false},
		{Case: "Base 8 background", Expected: Ansi("41"), Color: "red", Background: true},
		{Case: "Base 16 foreground", Expected: Ansi("91"), Color: "lightRed", Background: false},
		{Case: "Base 16 background", Expected: Ansi("101"), Color: "lightRed", Background: true},
		{Case: "Non true color TERM", Expected: Ansi("38;5;146"), Color: "#AABBCC", Color256: true},
		{Case: "Non true color TERM background", Expected: Ansi("48;5;60"), Color: "#5F5F87", Background: true, Color256: true},
		{Case: "Non true color TERM channel between two levels", Expected: Ansi("38;5;59"), Color: "#303030", Color256: true},
		{Case: "Non true color TERM channel closer to the lower level", Expected: Ansi("38;5;0"), Color: "#2F2F2F", Color256: true},
		{Case: "Non true color TERM black", Expected: Ansi("38;5;0"), Color: "#000000", Color256: true},
		{Case: "Non true color TERM pure red", Expected: Ansi("38;5;9"), Color: "#FF0000", Color256: true},
		{Case: "Non true color TERM pure blue", Expected: Ansi("38;5;12"), Color: "#0000FF", Color256: true},
		{Case: "Non true color TERM white", Expected: Ansi("38;5;15"), Color: "#FFFFFF", Color256: true},
		{Case: "256 color background", Expected: Ansi("48;5;99"), Color: "99", Background: true},
		{Case: "256 color out of range", Expected: emptyColor, Color: "256"},
		{Case: "Hex shorthand", Expected: Ansi("38;2;170;187;204"), Color: "#ABC"},
		{Case: "Hex with 0x prefix", Expected: Ansi("38;2;170;187;204"), Color: "#0xAABBCC"},
		{Case: "Hex with surrounding whitespace", Expected: Ansi("38;2;170;187;204"), Color: "#AABBCC "},
		{Case: "Hex with an invalid digit", Expected: emptyColor, Color: "#AABBCG"},
		{Case: "Hex with a missing digit", Expected: emptyColor, Color: "#AABBC"},
	}

	origTrueColor := TrueColor
	t.Cleanup(func() { TrueColor = origTrueColor })

	for _, tc := range cases {
		ansiColors := &Defaults{}
		TrueColor = !tc.Color256
		ansiColor := ansiColors.ToAnsi(tc.Color, tc.Background)
		assert.Equal(t, tc.Expected, ansiColor, tc.Case)
	}
}

func TestMakeColors(t *testing.T) {
	env := &mock.Environment{}

	cache.Device.Set(accentColor, &Set{}, cache.INFINITE)
	defer cache.Device.DeleteAll()

	env.On("WindowsRegistryKeyValue", `HKEY_CURRENT_USER\Software\Microsoft\Windows\DWM\ColorizationColor`).Return(&runtime.WindowsRegistryValue{}, errors.New("err"))
	colors := MakeColors(nil, false, "", env)
	assert.IsType(t, &Defaults{}, colors)

	colors = MakeColors(nil, true, "", env)
	assert.IsType(t, &Cached{}, colors)
	assert.IsType(t, &Defaults{}, colors.(*Cached).ansiColors)

	colors = MakeColors(testPalette, false, "", env)
	assert.IsType(t, &PaletteColors{}, colors)
	assert.IsType(t, &Defaults{}, colors.(*PaletteColors).ansiColors)

	colors = MakeColors(testPalette, true, "", env)
	assert.IsType(t, &Cached{}, colors)
	assert.IsType(t, &PaletteColors{}, colors.(*Cached).ansiColors)
	assert.IsType(t, &Defaults{}, colors.(*Cached).ansiColors.(*PaletteColors).ansiColors)
}

// A gradient string must round-trip untouched through every String decorator, never mangled
// by hex/256 parsing or palette resolution, so the terminal writer can render it per cell.
func TestGradientPassesThroughAnsiColorDecorators(t *testing.T) {
	gradient := Ansi("linear-gradient(#FF0000, #0000FF)")

	cases := []struct {
		Colors String
		Case   string
	}{
		{Case: "Defaults", Colors: &Defaults{}},
		{Case: "PaletteColors", Colors: &PaletteColors{ansiColors: &Defaults{}, palette: testPalette}},
		{Case: "Cached", Colors: &Cached{ansiColors: &Defaults{}}},
	}

	for _, tc := range cases {
		assert.Equal(t, gradient, tc.Colors.ToAnsi(gradient, false), tc.Case)
		assert.Equal(t, gradient, tc.Colors.ToAnsi(gradient, true), tc.Case)
	}
}

func TestAnsiRender(t *testing.T) {
	cases := []struct {
		Case     string
		Expected Ansi
		Term     string
	}{
		{Case: "Inside vscode", Expected: "#123456", Term: "vscode"},
		{Case: "Outside vscode", Expected: "", Term: "windowsterminal"},
	}

	for _, tc := range cases {
		env := new(mock.Environment)
		env.On("Getenv", "TERM_PROGRAM").Return(tc.Term)
		env.On("Shell").Return("foo")

		template.Cache = new(cache.Template)
		template.Init(env, nil, nil)

		ansi := Ansi("{{ if eq \"vscode\" .Env.TERM_PROGRAM }}#123456{{end}}")
		got := ansi.ResolveTemplate()

		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}
