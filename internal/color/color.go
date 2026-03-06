package color

import (
	"fmt"
	"os"
)

// ANSI escape codes for terminal colors.
const (
	Reset   = "\033[0m"
	Bold    = "\033[1m"
	Red     = "\033[31m"
	Green   = "\033[32m"
	Yellow  = "\033[33m"
	Blue    = "\033[34m"
	Magenta = "\033[35m"
	Cyan    = "\033[36m"
	Gray    = "\033[90m"
)

// Render wraps text with the given ANSI color code and reset suffix.
func Render(color, text string) string {
	return color + text + Reset
}

// Printf prints formatted colored output to stderr.
func Printf(color, format string, args ...any) {
	fmt.Fprintf(os.Stderr, "%s"+format+"%s", append([]any{color}, append(args, Reset)...)...)
}

// Println prints a colored line to stderr.
func Println(color, text string) {
	fmt.Fprintln(os.Stderr, color+text+Reset)
}
