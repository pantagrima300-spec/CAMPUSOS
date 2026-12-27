package assistant

import (
	"strings"
	"testing"
	"time"
)

func TestChunkingWorstCaseInputsAreFast(t *testing.T) {
	big := MaxTextBytes
	cases := map[string]string{
		"one long word":     strings.Repeat("a", big),
		"sentences":         strings.Repeat("A. ", big/3),
		"blank lines":       strings.Repeat("\n\n", big/2),
		"spaces":            strings.Repeat(" ", big),
		"tabs and newlines": strings.Repeat("x\t\ny\n", big/5),
		"multibyte":         strings.Repeat("日", big/3),
		"short paragraphs":  strings.Repeat("hi\n\n", big/4),
		"punctuation soup":  strings.Repeat(".!? ", big/4),
	}
	for name, text := range cases {
		start := time.Now()
		_, err := ChunkPages([]Page{{Number: 1, Text: text}})
		d := time.Since(start)
		t.Logf("%-18s %8s err=%v", name, d.Round(time.Millisecond), err)
		if d > 3*time.Second {
			t.Errorf("%s took %s", name, d)
		}
	}
}
