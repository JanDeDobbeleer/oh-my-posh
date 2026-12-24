package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

// The console prints escape sequences as text until a program turns on their processing, which
// not every shell does. Shells capture our stdout, so this has to address the console itself.
func init() {
	// ConEmu has its own processing.
	if os.Getenv("ConEmuANSI") == "ON" {
		return
	}

	console, err := windows.Open("CONOUT$", windows.O_RDWR, 0)
	if err != nil {
		return
	}

	defer func() { _ = windows.CloseHandle(console) }()

	var mode uint32
	if err := windows.GetConsoleMode(console, &mode); err != nil {
		return
	}

	_ = windows.SetConsoleMode(console, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
}
