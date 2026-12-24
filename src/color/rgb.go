package color

import (
	"strconv"
	"strings"
)

type RGB struct {
	R, G, B uint8
}

// HexToRGB decides for both the ANSI and the SVG writer what counts as a hex color: #RRGGBB,
// the #RGB shorthand, and 0xRRGGBB, in any case and with surrounding whitespace.
func HexToRGB(hex string) (RGB, bool) {
	hex = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(hex), "#"))

	switch len(hex) {
	case 3:
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	case 8:
		hex = strings.TrimPrefix(hex, "0x")
	}

	if len(hex) != 6 {
		return RGB{}, false
	}

	value, err := strconv.ParseInt(hex, 16, 32)
	if err != nil {
		return RGB{}, false
	}

	return RGB{R: uint8(value >> 16), G: uint8(value >> 8), B: uint8(value)}, true
}

func (c RGB) toAnsi(isBackground bool) Ansi {
	if TrueColor {
		return c.trueColor(isBackground)
	}

	return ansi256(c.closest256(), isBackground)
}

// trueColor avoids fmt.Sprintf because gradients call it for every cell.
func (c RGB) trueColor(isBackground bool) Ansi {
	prefix := "38;2;"
	if isBackground {
		prefix = "48;2;"
	}

	buf := make([]byte, 0, 16)
	buf = append(buf, prefix...)
	buf = strconv.AppendUint(buf, uint64(c.R), 10)
	buf = append(buf, ';')
	buf = strconv.AppendUint(buf, uint64(c.G), 10)
	buf = append(buf, ';')
	buf = strconv.AppendUint(buf, uint64(c.B), 10)

	return Ansi(buf)
}

func (c RGB) closest256() uint8 {
	r, g, b := cubeLevel(c.R), cubeLevel(c.G), cubeLevel(c.B)

	// The corners of the cube are also in the palette's first 16 colors, which terminals
	// let users theme: black is 0, the others are the bright 9 to 15.
	if r%5 == 0 && g%5 == 0 && b%5 == 0 {
		corner := r/5 + g/5*2 + b/5*4
		if corner == 0 {
			return 0
		}

		return corner + 8
	}

	return 16 + 36*r + 6*g + b
}

// cubeLevel returns which of the 256 color palette's six intensities per channel
// (0, 95, 135, 175, 215 and 255) is the closest.
func cubeLevel(channel uint8) uint8 {
	switch {
	case channel < 48:
		return 0
	case channel < 115:
		return 1
	default:
		return (channel - 35) / 40
	}
}

func ansi256(index uint8, isBackground bool) Ansi {
	prefix := "38;5;"
	if isBackground {
		prefix = "48;5;"
	}

	return Ansi(prefix + strconv.Itoa(int(index)))
}
