package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"
)

// Colors only on a real terminal, and never when NO_COLOR is set (https://no-color.org).
var colorOn = func() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	return isTTY(os.Stdout)
}()

func isTTY(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

func paint(code, s string) string {
	if !colorOn {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func mint(s string) string   { return paint("38;5;122", s) }
func dim(s string) string    { return paint("2", s) }
func bold(s string) string   { return paint("1", s) }
func yellow(s string) string { return paint("33", s) }
func red(s string) string    { return paint("31", s) }

func ok(format string, a ...any) { fmt.Println(mint("✓") + " " + fmt.Sprintf(format, a...)) }
func warn(format string, a ...any) {
	fmt.Fprintln(os.Stderr, yellow("!")+" "+fmt.Sprintf(format, a...))
}
func fail(format string, a ...any) { fmt.Fprintln(os.Stderr, red("✗")+" "+fmt.Sprintf(format, a...)) }

const logo = `   ▄▀▀▀▄   Otto CLI
  █ ● ● █  your second brain, in the terminal
   ▀▄▄▄▀`

type spinner struct {
	stop chan struct{}
	wg   sync.WaitGroup
}

// startSpinner shows a spinner on stderr while waiting. On a non-terminal it prints the text once.
func startSpinner(text string) *spinner {
	s := &spinner{stop: make(chan struct{})}
	if !isTTY(os.Stderr) {
		fmt.Fprintln(os.Stderr, text)
		return s
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		for i := 0; ; i++ {
			select {
			case <-s.stop:
				fmt.Fprint(os.Stderr, "\r\x1b[2K")
				return
			default:
			}
			fmt.Fprintf(os.Stderr, "\r%s %s", mint(frames[i%len(frames)]), text)
			time.Sleep(80 * time.Millisecond)
		}
	}()
	return s
}

func (s *spinner) Stop() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
	s.wg.Wait()
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
