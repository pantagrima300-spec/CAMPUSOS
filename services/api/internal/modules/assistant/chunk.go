package assistant

import (
	"errors"
	"strings"
	"unicode/utf8"
)

type Page struct {
	Number int
	Text   string
}

type Chunk struct {
	Index   int
	Page    int
	Content string
}

const (
	chunkTarget  = 900
	chunkMax     = 1200
	chunkOverlap = 150
	MaxChunks    = 600
)

var ErrTooManyChunks = errors.New("document is too large to process")

func ChunkPages(pages []Page) ([]Chunk, error) {
	var out []Chunk
	for _, p := range pages {
		pieces := splitPage(normalise(p.Text))
		prevTail := ""
		for _, piece := range pieces {
			content := piece
			if prevTail != "" {
				content = prevTail + " " + piece
			}
			out = append(out, Chunk{Index: len(out), Page: p.Number, Content: content})
			if len(out) > MaxChunks {
				return nil, ErrTooManyChunks
			}
			prevTail = tail(piece, chunkOverlap)
		}
	}
	return out, nil
}

func normalise(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.Join(strings.Fields(l), " ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func splitPage(text string) []string {
	if text == "" {
		return nil
	}
	var paras []string
	for _, p := range strings.Split(text, "\n\n") {

		p = strings.TrimSpace(strings.ReplaceAll(p, "\n", " "))
		if p != "" {
			paras = append(paras, p)
		}
	}
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, p := range paras {
		for _, part := range boundedParts(p) {
			if cur.Len() > 0 && cur.Len()+1+len(part) > chunkTarget {
				flush()
			}
			if cur.Len() > 0 {
				cur.WriteByte(' ')
			}
			cur.WriteString(part)
		}
	}
	flush()
	return out
}

func boundedParts(p string) []string {
	limit := chunkMax - chunkOverlap - 1
	if len(p) <= limit {
		return []string{p}
	}
	var out []string
	rest := p
	for len(rest) > limit {
		cut := lastBoundary(rest, limit)
		out = append(out, strings.TrimSpace(rest[:cut]))
		rest = strings.TrimSpace(rest[cut:])
	}
	if rest != "" {
		out = append(out, rest)
	}
	return out
}

func lastBoundary(s string, limit int) int {
	window := s[:limit]
	if i := strings.LastIndexAny(window, ".!?"); i >= limit/2 && i+1 < len(s) && s[i+1] == ' ' {
		return i + 1
	}
	if i := strings.LastIndexByte(window, ' '); i > 0 {
		return i
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return cut
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	t := s[len(s)-n:]
	if i := strings.IndexByte(t, ' '); i >= 0 {
		t = t[i+1:]
	} else {
		for len(t) > 0 && !utf8.RuneStart(t[0]) {
			t = t[1:]
		}
	}
	return t
}
