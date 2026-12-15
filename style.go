package main

import (
	"io"
	"os"

	"golang.org/x/term"
)

// style marks what the user must act on, compare or worry about, and dims the
// rest, so a review does not read as one block of equal lines. It only wraps
// text that is already escaped (esc, quote): the escapes it adds are its own.
// Off, it returns the text as is, which is what tests, pipes and NO_COLOR get.
type style struct{ on bool }

// styleFor turns styling on when w is a terminal, unless NO_COLOR is set
// (https://no-color.org) or the terminal is dumb.
func styleFor(w io.Writer) style {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return style{}
	}
	return style{on: term.IsTerminal(int(f.Fd()))}
}

func (s style) wrap(sgr, text string) string {
	if !s.on || text == "" {
		return text
	}
	return "\x1b[" + sgr + "m" + text + "\x1b[0m"
}

// head is a title: the review's, a message's.
func (s style) head(text string) string { return s.wrap("1", text) }

// strong is a value that decides what is approved: the action, the text.
func (s style) strong(text string) string { return s.wrap("1", text) }

// match is what the user compares with the phone: check words, the code.
func (s style) match(text string) string { return s.wrap("1;35", text) }

// prompt is a question or an instruction the user must act on.
func (s style) prompt(text string) string { return s.wrap("1;36", text) }

// warn is a risk to read before approving.
func (s style) warn(text string) string { return s.wrap("1;33", text) }

// bad is a failure.
func (s style) bad(text string) string { return s.wrap("1;31", text) }

// good is a success.
func (s style) good(text string) string { return s.wrap("32", text) }

// note is informational: progress, hints, what is merely claimed.
func (s style) note(text string) string { return s.wrap("2", text) }
