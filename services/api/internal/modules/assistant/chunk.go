package assistant

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// Page is extracted text with its page number (0 when the format has no pages).
type Page struct {
	Number int
	Text   string
}

// Chunk is a bounded piece of one page, ready to index.
type Chunk struct {
	Index   int
	Page    int // 0 = none
	Content string
}

const (
	chunkTarget  = 900  // characters: start a new chunk once the next paragraph would pass this
	chunkMax     = 1200 // hard bound, well under the 4000-character column limit
	chunkOverlap = 150  // trailing characters repeated at the start of the next chunk on the same page
	MaxChunks    = 600  // per document: bounds embedding cost and processing time
)

var ErrTooManyChunks = errors.New("document is too large to process")

// ChunkPages splits pages into overlapping, bounded chunks. Chunks never span pages, so a page
// reference is always exact. The output is deterministic.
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

// normalise strips NULs and control characters, repairs invalid UTF-8 and collapses runs of spaces,
// keeping paragraph breaks (blank lines) as the unit the splitter works on.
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
		// PDFs and wrapped text use single newlines inside a paragraph.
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

// boundedParts returns p unchanged when it fits, otherwise splits at sentence ends and, failing
// that, at word boundaries, so no part exceeds chunkMax - chunkOverlap (room for the overlap prefix).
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

// lastBoundary finds a cut point <= limit bytes: after a sentence end if one exists in the back
// half, else at a space, else at a rune boundary.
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

// tail returns up to n bytes from the end of s, starting at a word boundary.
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
