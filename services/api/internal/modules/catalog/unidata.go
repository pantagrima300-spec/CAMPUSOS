package catalog

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
)

// UniDataset is the on-disk form of the imported university list (data/universities.json).
type UniDataset struct {
	Kind      string    `json:"kind"` // wikidata | open_data: stored as the rows' source
	Source    string    `json:"source"`
	License   string    `json:"license"`
	Retrieved string    `json:"retrieved"`
	Notes     string    `json:"notes"`
	Items     []UniItem `json:"items"`
}

type UniItem struct {
	ID      string `json:"id"` // stable key within the dataset
	Name    string `json:"name"`
	Country string `json:"country"`
	State   string `json:"state,omitempty"`
}

// ImportSlug is unique per dataset key, so same-named universities in different places never collide.
func ImportSlug(name, id string) string {
	h := sha1.Sum([]byte(id))
	short := hex.EncodeToString(h[:])[:8]
	if s := Slugify(name); s != "" {
		if len(s) > 80 {
			s = strings.Trim(s[:80], "-")
		}
		return s + "-" + short
	}
	return short
}

// LoadUniversities upserts the dataset by external id. It never touches rows that came from students, and
// reports how many rows it inserted, updated, and skipped as unusable.
func LoadUniversities(ctx context.Context, pool *pgxpool.Pool, r io.Reader) (inserted, updated, skipped int, err error) {
	var ds UniDataset
	if err = json.NewDecoder(r).Decode(&ds); err != nil {
		return
	}
	if ds.Source == "" || ds.License == "" || ds.Retrieved == "" {
		err = fmt.Errorf("dataset must record its source, license and retrieval date")
		return
	}
	if ds.Kind != "wikidata" && ds.Kind != "open_data" {
		err = fmt.Errorf("dataset kind must be wikidata or open_data")
		return
	}
	for _, it := range ds.Items {
		name := strings.Join(strings.Fields(it.Name), " ")
		if it.ID == "" || utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 200 || strings.HasPrefix(name, "Q") && len(name) > 1 && name[1] >= '0' && name[1] <= '9' {
			skipped++
			continue
		}
		var ins bool
		err = pool.QueryRow(ctx, `
INSERT INTO universities (name, slug, country, state, source, external_id)
VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), $6, $5)
ON CONFLICT (external_id) DO UPDATE SET name = EXCLUDED.name, country = EXCLUDED.country, state = EXCLUDED.state
RETURNING (xmax = 0)`, name, ImportSlug(name, it.ID), it.Country, it.State, it.ID, ds.Kind).Scan(&ins)
		if err != nil {
			err = fmt.Errorf("%s (%s): %w", name, it.ID, err)
			return
		}
		if ins {
			inserted++
		} else {
			updated++
		}
	}
	return
}
