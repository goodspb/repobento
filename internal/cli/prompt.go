package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

// errNoInput means stdin closed before a valid answer was given.
var errNoInput = errors.New("no valid answer before end of input")

// prompter asks questions on a line-oriented terminal. With assumeYes set,
// every question silently takes its default.
type prompter struct {
	in        *bufio.Reader
	out       io.Writer
	assumeYes bool
}

func newPrompter(in io.Reader, out io.Writer, assumeYes bool) *prompter {
	return &prompter{in: bufio.NewReader(in), out: out, assumeYes: assumeYes}
}

// ask prints q and returns the trimmed reply. eof reports that input is
// exhausted, so callers can stop re-asking.
func (p *prompter) ask(q string) (reply string, eof bool, err error) {
	fmt.Fprint(p.out, q)
	line, err := p.in.ReadString('\n')
	if errors.Is(err, io.EOF) {
		fmt.Fprintln(p.out)
		return strings.TrimSpace(line), true, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read answer: %w", err)
	}
	return strings.TrimSpace(line), false, nil
}

// confirm asks a yes/no question; an empty reply or end of input means def.
func (p *prompter) confirm(q string, def bool) (bool, error) {
	if p.assumeYes {
		return def, nil
	}
	hint := " [y/N] "
	if def {
		hint = " [Y/n] "
	}
	for {
		reply, eof, err := p.ask(q + hint)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(reply) {
		case "":
			return def, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		if eof {
			return false, errNoInput
		}
		fmt.Fprintln(p.out, "Please answer y or n.")
	}
}
