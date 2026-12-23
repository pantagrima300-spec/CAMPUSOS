package optimisation

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/optlab"
)

type Handler struct {
	store  Store
	runner *Runner
}

func NewHandler(s Store, r *Runner) *Handler { return &Handler{store: s, runner: r} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/meta", h.user(h.meta))
	r.Get("/experiments", h.user(h.list))
	r.Post("/experiments", h.user(h.create))
	r.Get("/experiments/{id}", h.user(h.get))
	r.Delete("/experiments/{id}", h.user(h.remove))
	r.Get("/experiments/{id}/export", h.user(h.export))
	return r
}

type userFunc func(w http.ResponseWriter, r *http.Request, uid string)

func (h *Handler) user(fn userFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uid, ok := auth.UserID(r.Context())
		if !ok {
			httpx.WriteError(w, httpx.Unauthorized("authentication required"))
			return
		}
		fn(w, r, uid)
	}
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, httpx.NotFound("not found"))
	case errors.Is(err, ErrBusy):
		httpx.WriteError(w, httpx.Conflict("experiment_running", "an experiment is already running; wait for it to finish or delete it"))
	case errors.Is(err, ErrFull):
		httpx.WriteError(w, httpx.Conflict("experiments_full", "you have 50 stored experiments; delete some first"))
	default:
		httpx.WriteError(w, err)
	}
}

func id(w http.ResponseWriter, r *http.Request) (string, bool) {
	v := chi.URLParam(r, "id")
	if !catalog.IsUUID(v) {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return "", false
	}
	return v, true
}

// ---- meta ----

type algoInfo struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"` // baseline or search
	Selectable  bool   `json:"selectable"`
	Description string `json:"description"`
}

type metaView struct {
	EngineVersion   string                    `json:"engine_version"`
	Algorithms      []algoInfo                `json:"algorithms"`
	Workloads       []string                  `json:"workloads"`
	WeightPresets   map[string]optlab.Weights `json:"weight_presets"`
	HardConstraints []string                  `json:"hard_constraints"`
	Objectives      []string                  `json:"objectives"`
	Dataset         string                    `json:"dataset"`
	Limits          map[string]int            `json:"limits"`
	Statement       string                    `json:"statement"`
}

func (h *Handler) meta(w http.ResponseWriter, _ *http.Request, _ string) {
	httpx.WriteJSON(w, http.StatusOK, metaView{
		EngineVersion: optlab.Version,
		Algorithms: []algoInfo{
			{"greedy", "baseline", false, "The scheduler CampusOS ships today: highest priority first, each session on the lightest day. Always runs."},
			{"greedy_edf", "baseline", false, "A deterministic rule that knows deadlines: earliest deadline first. Always runs, so search has to beat a sensible heuristic."},
			{"random", "search", true, "Random search with the same evaluation budget: the sanity baseline for every metaheuristic."},
			{"ga", "search", true, "Real-coded genetic algorithm (tournament selection, blend crossover, Gaussian mutation, elitism). Default settings, not tuned."},
			{"pso", "search", true, "Global-best particle swarm with inertia weight. Default constants, not tuned."},
			{"gwo", "search", true, "The original Grey Wolf Optimizer. Default settings, not tuned. No modified variant."},
		},
		Workloads:     optlab.Workloads,
		WeightPresets: optlab.WeightPresets,
		HardConstraints: []string{
			"Sessions lie inside your availability and outside classes.",
			"No two sessions overlap, and sessions in the same free stretch keep a break between them.",
			"A day never exceeds the daily study limit, counting minutes already studied.",
			"No task is given more minutes than it asked for.",
		},
		Objectives: []string{
			"Coverage: priority-weighted share of the work that was placed.",
			"Deadline: share of deadline work placed on or before its due day.",
			"Balance: evenness of daily minutes over the days with free time.",
			"Switching: fewer subject changes between consecutive sessions on a day.",
			"Preference: minutes inside the preferred evening period.",
			"Revision: revision minutes placed after the last session of the task being revised.",
		},
		Dataset: "Synthetic study weeks produced by the engine's generator (seeded, four workloads). No real student data is used.",
		Limits: map[string]int{"min_instances": MinInstances, "max_instances": MaxInstances, "max_repeats": MaxRepeats, "min_evaluations": MinEvals, "max_evaluations": MaxEvals,
			"max_total_evaluations": MaxTotalEvals, "max_stored": MaxStored},
		Statement: "Results compare algorithms on generated weeks under our own objective. They do not show how any algorithm would perform for you, and they say nothing about learning outcomes.",
	})
}

// ---- experiments ----

func (h *Handler) list(w http.ResponseWriter, r *http.Request, uid string) {
	items, err := h.store.List(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request, uid string) {
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in.Normalise()
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	cfg := in.Config()
	eid, err := h.store.Create(r.Context(), uid, in.Name, cfg)
	if err != nil {
		fail(w, err)
		return
	}
	h.runner.Submit(eid, cfg)
	e, err := h.store.Get(r.Context(), uid, eid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, e)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request, uid string) {
	eid, ok := id(w, r)
	if !ok {
		return
	}
	e, err := h.store.Get(r.Context(), uid, eid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, e)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request, uid string) {
	eid, ok := id(w, r)
	if !ok {
		return
	}
	if err := h.store.Delete(r.Context(), uid, eid); err != nil {
		fail(w, err)
		return
	}
	h.runner.Cancel(eid)
	w.WriteHeader(http.StatusNoContent)
}

// ---- export ----

func (h *Handler) export(w http.ResponseWriter, r *http.Request, uid string) {
	eid, ok := id(w, r)
	if !ok {
		return
	}
	e, err := h.store.Get(r.Context(), uid, eid)
	if err != nil {
		fail(w, err)
		return
	}
	if e.Status != "done" || e.Report == nil {
		httpx.WriteError(w, httpx.Conflict("not_finished", "only a finished experiment can be exported"))
		return
	}
	format, table := r.URL.Query().Get("format"), r.URL.Query().Get("table")
	short := eid[:8]
	switch format {
	case "", "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="optlab-%s.json"`, short))
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(e)
	case "csv":
		if table == "" {
			table = "results"
		}
		rows, ok := CSVRows(*e.Report, table)
		if !ok {
			httpx.WriteError(w, httpx.Validation(map[string]string{"table": "must be results, paired or convergence"}))
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="optlab-%s-%s.csv"`, short, table))
		cw := csv.NewWriter(w)
		_ = cw.WriteAll(rows)
	default:
		httpx.WriteError(w, httpx.Validation(map[string]string{"format": "must be json or csv"}))
	}
}

func f3(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }

// CSVRows renders one table of a report. Every cell is a number or one of our own algorithm and workload
// names, so no cell can start with a spreadsheet formula character.
func CSVRows(r optlab.Report, table string) ([][]string, bool) {
	switch table {
	case "results":
		out := [][]string{{"workload", "algorithm", "runs", "feasible_percent", "objective_mean", "objective_sd", "objective_ci_low", "objective_ci_high", "coverage", "deadline", "balance", "switching", "preference", "revision", "unscheduled_tasks", "runtime_ms", "stability_sd"}}
		for _, a := range r.Results {
			out = append(out, []string{r.Config.Workload, a.Algorithm, strconv.Itoa(a.Runs), f3(a.FeasiblePct), f3(a.Score.Mean), f3(a.Score.SD), f3(a.Score.CILow), f3(a.Score.CIHigh),
				f3(a.Coverage.Mean), f3(a.Deadline.Mean), f3(a.Balance.Mean), f3(a.Switching.Mean), f3(a.Preference.Mean), f3(a.Revision.Mean), f3(a.Unscheduled.Mean), f3(a.RuntimeMs.Mean), f3(a.Stability)})
		}
		return out, true
	case "paired":
		out := [][]string{{"workload", "first", "second", "mean_difference", "ci_low", "ci_high", "first_better", "first_worse", "equal", "instances"}}
		for _, p := range r.Paired {
			out = append(out, []string{r.Config.Workload, p.Algorithm, p.Baseline, f3(p.Diff.Mean), f3(p.Diff.CILow), f3(p.Diff.CIHigh), strconv.Itoa(p.Wins), strconv.Itoa(p.Losses), strconv.Itoa(p.Ties), strconv.Itoa(p.Diff.N)})
		}
		return out, true
	case "convergence":
		out := [][]string{{"workload", "algorithm", "budget_percent", "mean_best_objective"}}
		for _, a := range r.Results {
			for i, v := range a.Convergence {
				out = append(out, []string{r.Config.Workload, a.Algorithm, strconv.Itoa((i + 1) * 100 / len(a.Convergence)), f3(v)})
			}
		}
		return out, true
	}
	return nil, false
}
