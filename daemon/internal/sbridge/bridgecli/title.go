package bridgecli

import (
	"io"
	"strings"
	"unicode"
)

// maxTitle bounds the title held back to be rewritten; a longer one passes
// through as the agent sent it.
const maxTitle = 1024

// titleSeparator stands between an agent's title and the place added to it.
const titleSeparator = " · "

// placed is title followed by place, or place alone for an empty title.
func placed(title, place string) string {
	if title == "" {
		return place
	}
	return title + titleSeparator + place
}

// plainText is s without control characters, which could end the title it goes
// into.
func plainText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

type titleState int

const (
	titleGround  titleState = iota
	titleEsc                // after ESC
	titleOSC                // after ESC ], reading which OSC it is
	titleText               // in the text of an OSC 0 or 2
	titleTextEsc            // after ESC in that text: an ST when \ follows
)

// titleWriter passes output through, adding place to each title set with OSC 0
// or 2. A sequence that may yet be a title is held back until it is known, so
// one split across writes is still rewritten whole.
type titleWriter struct {
	w     io.Writer
	place string
	state titleState
	held  []byte
}

const (
	esc = 0x1b
	bel = 0x07
	// titlePrefix is the length of "ESC ] N ;", which the text follows.
	titlePrefix = 4
)

func (t *titleWriter) Write(p []byte) (int, error) {
	out := make([]byte, 0, len(p)+len(t.held)+len(t.place)+len(titleSeparator))
	for i := 0; i < len(p); {
		b := p[i]
		switch t.state {
		case titleGround:
			if b == esc {
				t.held, t.state = append(t.held[:0], b), titleEsc
			} else {
				out = append(out, b)
			}
		case titleEsc:
			switch b {
			case ']':
				t.held, t.state = append(t.held, b), titleOSC
			case esc:
				out = append(out, esc)
			default:
				out = t.release(append(out, t.held...), b)
			}
		case titleOSC:
			number := len(t.held) == 2
			switch {
			case number && (b == '0' || b == '2'):
				t.held = append(t.held, b)
			case !number && b == ';':
				t.held, t.state = append(t.held, b), titleText
			case b == esc:
				out = append(out, t.held...)
				t.held, t.state = append(t.held[:0], b), titleEsc
			default:
				out = t.release(append(out, t.held...), b)
			}
		case titleText:
			switch {
			case b == bel:
				out = t.rewrite(out, []byte{bel})
			case b == esc:
				t.held, t.state = append(t.held, b), titleTextEsc
			case len(t.held)-titlePrefix >= maxTitle:
				out = t.release(append(out, t.held...), b)
			default:
				t.held = append(t.held, b)
			}
		case titleTextEsc:
			if b == '\\' {
				t.held = t.held[:len(t.held)-1]
				out = t.rewrite(out, []byte{esc, '\\'})
			} else {
				// Not a terminator: the ESC begins whatever comes next.
				out = append(out, t.held[:len(t.held)-1]...)
				t.held, t.state = append(t.held[:0], esc), titleEsc
				continue
			}
		}
		i++
	}
	if len(out) == 0 {
		return len(p), nil
	}
	if _, err := t.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}

// release gives up on the held sequence: out, which already ends with it, takes
// b as plain output.
func (t *titleWriter) release(out []byte, b byte) []byte {
	t.held, t.state = t.held[:0], titleGround
	return append(out, b)
}

// rewrite appends the held title to out with the place added, ended as the
// agent ended it.
func (t *titleWriter) rewrite(out, terminator []byte) []byte {
	out = append(out, t.held[:titlePrefix]...)
	out = append(out, placed(string(t.held[titlePrefix:]), t.place)...)
	t.held, t.state = t.held[:0], titleGround
	return append(out, terminator...)
}

// Flush writes whatever is still held back, for a stream that ended inside a
// sequence.
func (t *titleWriter) Flush() error {
	held := t.held
	t.held, t.state = nil, titleGround
	if len(held) == 0 {
		return nil
	}
	_, err := t.w.Write(held)
	return err
}
