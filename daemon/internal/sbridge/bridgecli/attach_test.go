package bridgecli

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestBGWatcherNotesAColourSet(t *testing.T) {
	tests := []struct {
		name, stream string
		want         bool
	}{
		{"plain output", "hello\r\n", false},
		{"colour set", "a\x1b]11;#102030\x07b", true},
		{"query", "a\x1b]11;?\x07b", false},
		{"query, then set", "\x1b]11;?\x07\x1b]11;rgb:1/2/3\x1b\\", true},
		{"foreground only", "\x1b]10;#ffffff\x07", false},
		{"prefix at the very end", "a\x1b]11;", false},
	}
	for _, tc := range tests {
		// Every split point, since PTY output arrives in arbitrary chunks.
		for cut := 0; cut <= len(tc.stream); cut++ {
			w := &bgWatcher{w: io.Discard}
			_, _ = w.Write([]byte(tc.stream[:cut]))
			_, _ = w.Write([]byte(tc.stream[cut:]))
			if w.set != tc.want {
				t.Errorf("%s, cut at %d: set = %v, want %v", tc.name, cut, w.set, tc.want)
			}
		}
	}
}

func TestPlainTextDropsWhatWouldEndATitle(t *testing.T) {
	if got := plainText("auth\x07 · \x1b]0;home\tshell\x7f"); got != "auth · ]0;homeshell" {
		t.Errorf("plainText = %q, want the control characters gone", got)
	}
}

func TestTitleWriterAddsThePlaceToTheTitlesAnAgentSets(t *testing.T) {
	const place = "auth · homeshell"
	long := strings.Repeat("x", maxTitle+1)
	tests := []struct {
		name, stream, want string
	}{
		{"plain output", "hello\r\n", "hello\r\n"},
		{"icon and window title", "a\x1b]0;✳ Claude Code\x07b", "a\x1b]0;✳ Claude Code · auth · homeshell\x07b"},
		{"window title ended by ST", "\x1b]2;Fix login\x1b\\", "\x1b]2;Fix login · auth · homeshell\x1b\\"},
		{"an empty title", "\x1b]0;\x07", "\x1b]0;auth · homeshell\x07"},
		{"two titles", "\x1b]0;a\x07\x1b]2;b\x07", "\x1b]0;a · auth · homeshell\x07\x1b]2;b · auth · homeshell\x07"},
		{"an escape before a title", "\x1b\x1b]0;a\x07", "\x1b\x1b]0;a · auth · homeshell\x07"},
		{"icon title alone", "\x1b]1;tab\x07", "\x1b]1;tab\x07"},
		{"other OSCs", "\x1b]11;#102030\x07\x1b]111\x07\x1b]22;x\x07", "\x1b]11;#102030\x07\x1b]111\x07\x1b]22;x\x07"},
		{"a CSI sequence", "\x1b[2J\x1b[H", "\x1b[2J\x1b[H"},
		{"a title broken off by another sequence", "\x1b]0;ab\x1b[2J", "\x1b]0;ab\x1b[2J"},
		{"a title that never ends", "\x1b]0;abc", "\x1b]0;abc"},
		{"a title too long to hold", "\x1b]0;" + long + "\x07", "\x1b]0;" + long + "\x07"},
	}
	for _, tc := range tests {
		// Every split point, since PTY output arrives in arbitrary chunks.
		for cut := 0; cut <= len(tc.stream); cut++ {
			var out bytes.Buffer
			w := &titleWriter{w: &out, place: place}
			_, _ = w.Write([]byte(tc.stream[:cut]))
			_, _ = w.Write([]byte(tc.stream[cut:]))
			_ = w.Flush()
			if got := out.String(); got != tc.want {
				t.Errorf("%s, cut at %d: wrote %q, want %q", tc.name, cut, got, tc.want)
			}
		}
	}
}
