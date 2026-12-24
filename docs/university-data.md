# University reference data (country, state, university)

## Source and licence
`services/api/data/universities.json` is built from the open GitHub dataset **Hipo/university-domains-list** (`world_universities_and_domains.json`, 10,278 entries when retrieved), which GitHub reports as **MIT licensed**; copyright stays with its contributors (see `services/api/data/README.md`). The file records its own source, licence, retrieval date and processing notes, and the loader refuses a file that lacks them.

An attempt to use Wikidata first failed: its query service rate-limited the client (HTTP 429 with a retry wait of about 17 minutes, repeated), so that download was abandoned. The loader still supports `kind: "wikidata"` datasets.

## What the data is, and is not
- **Not an official register.** It is community-maintained: expect gaps (for example 476 Indian entries against well over a thousand real universities and deemed universities; Graphic Era is not in it), closed or renamed institutions and the odd wrong entry. Imported rows have `verified = false` and `source = 'open_data'`; nothing in CampusOS claims a partnership or verification.
- **Processing:** whitespace normalised, diacritics removed from state names (so "Mahārāshtra" and "Maharashtra" match), all-caps or all-lowercase states title-cased, exact duplicates (same country and name) merged: 10,278 entries became 10,255 across 201 countries.
- **State / region** is present for only 1,392 entries (about 14%), spelled as the source spells it. For India 224 of 476 have no state. Where a country has no state data, the state picker is not shown and the student browses by country and the name filter. Students can always add a missing university (capped as before) and still choose their own course.
- The picker therefore cannot yet give "every university registered in India and abroad". It gives what this open dataset has. Completing India would need the UGC list (official, with states) loaded the same way.

## How it is loaded
`DATABASE_URL=... go run ./cmd/loadunis [file]` from `services/api`. It applies pending migrations and upserts by external id; re-running updates in place and never touches student-added rows. Migrations: `0023_university_location` (state, location index) and `0024_university_import_key` (generic `external_id`, source `open_data`); rollbacks in `migrations/down/` keep the rows.

## Refreshing
Re-download the source file, re-run the normalisation, review the counts and re-run the loader. No student data is sent anywhere.

## Universities that are not in the list (private, deemed, newly founded)

The reference list is incomplete: about 477 Indian rows, many without a recorded state, and it has no private/public type field. It is not an official register and is never presented as one. So onboarding always shows a "My university is not in this list" box: the student types the full name (and optionally a state) and saves it. `POST /universities` takes `{name, country?, state?}`, de-duplicates by slug (typing an existing name returns the existing row), is capped at 25 student-added rows per account, and stores the row with `source = 'student'` (shown as "added by a student").

When a state is chosen, the search also returns same-country rows whose state is unknown, listed after the exact-state matches and labelled "state not recorded", so those universities are no longer hidden.

Not done: an import of a complete UGC/AICTE list of private universities. That needs a vetted source and a download, and was deliberately left out.
