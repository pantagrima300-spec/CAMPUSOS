# Reference data

`universities.json` — university names by country (and, where known, state), built from
[Hipo/university-domains-list](https://github.com/Hipo/university-domains-list) (`world_universities_and_domains.json`),
MIT licence as reported by the repository's GitHub metadata. Copyright remains with that project's contributors.
Retrieval date, normalisation steps and limits are recorded inside the file (`source`, `license`, `retrieved`, `notes`).
It is not an official register. Load with `go run ./cmd/loadunis` from `services/api`; see `docs/university-data.md`.
