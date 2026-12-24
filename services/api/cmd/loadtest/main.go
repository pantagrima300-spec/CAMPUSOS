// Command loadtest measures API latency for a fixed mix of read endpoints. Standard library only.
//
//	loadtest -mode register -users 20            create (or reuse) synthetic students
//	loadtest -mode run -users 20 -c 16 -d 30s    log them in and drive the mix, then print percentiles
//
// It is a closed-loop test from one machine: each worker sends the next request when the previous one
// finishes, so it shows how latency behaves at a given concurrency, not what a real crowd of students would see.
// Use it only against a throw-away database (it creates users). The password comes from LOAD_PASSWORD
// (a throw-away value; the default is fine for a scratch database) and is never printed.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// The mix: the aggregation-heavy reads students open most. Weights are relative.
var mix = []struct {
	path   string
	weight int
}{
	{"/me", 3},
	{"/academics/overview", 3},
	{"/academics/subjects", 2},
	{"/planner/topics", 2},
	{"/planner/plan?week_start={monday}&now_local={now}", 2},
	{"/practice/questions", 3},
	{"/practice/facets", 1},
	{"/practice/progress", 2},
	{"/adaptive/next", 2},
	{"/adaptive/topics", 2},
	{"/learning/profile", 3},
	{"/learning/revision-suggestions", 2},
	{"/learning/goals", 1},
	{"/diagnosis/patterns", 1},
	{"/knowledge/graph?subject_id={subject}", 2},
	{"/insights/overview", 1},
}

type user struct{ token, subject string }

type sample struct {
	path   string
	status int
	d      time.Duration
}

func main() {
	base := flag.String("base", "http://localhost:8081/api/v1", "API base URL")
	mode := flag.String("mode", "run", "register or run")
	users := flag.Int("users", 20, "synthetic students")
	conc := flag.Int("c", 16, "concurrent workers")
	dur := flag.Duration("d", 30*time.Second, "measurement duration")
	warm := flag.Duration("warmup", 5*time.Second, "warm-up before measuring")
	flag.Parse()
	pw := os.Getenv("LOAD_PASSWORD")
	if pw == "" {
		pw = "load-test-password-1"
	}
	cl := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 256}}
	email := func(i int) string { return fmt.Sprintf("load%d@load.test", i) }

	switch *mode {
	case "register":
		ok := 0
		for i := 0; i < *users; i++ {
			code, _ := post(cl, *base+"/auth/register", "", map[string]any{"email": email(i), "password": pw, "display_name": fmt.Sprintf("Load %d", i)})
			if code == 201 || code == 409 {
				ok++
			} else {
				fmt.Fprintf(os.Stderr, "register %d: HTTP %d\n", i, code)
			}
		}
		fmt.Printf("%d/%d synthetic students ready\n", ok, *users)
	case "run":
		tokens := make([]user, 0, *users)
		for i := 0; i < *users; i++ {
			code, body := post(cl, *base+"/auth/login", "", map[string]any{"email": email(i), "password": pw})
			if code != 200 {
				fmt.Fprintf(os.Stderr, "login %d failed with HTTP %d (run -mode register first)\n", i, code)
				os.Exit(1)
			}
			var r struct {
				AccessToken string `json:"access_token"`
			}
			_ = json.Unmarshal(body, &r)
			u := user{token: r.AccessToken}
			req, _ := http.NewRequest("GET", *base+"/academics/subjects", nil)
			req.Header.Set("Authorization", "Bearer "+u.token)
			if res, err := cl.Do(req); err == nil {
				var l struct {
					Items []struct {
						ID string `json:"id"`
					} `json:"items"`
				}
				_ = json.NewDecoder(res.Body).Decode(&l)
				_ = res.Body.Close()
				if len(l.Items) > 0 {
					u.subject = l.Items[0].ID
				}
			}
			if u.subject == "" {
				fmt.Fprintf(os.Stderr, "student %d has no subjects: seed the database before -mode run\n", i)
				os.Exit(1)
			}
			tokens = append(tokens, u)
		}
		run(cl, *base, tokens, *conc, *warm, *dur)
	default:
		fmt.Fprintln(os.Stderr, "mode must be register or run")
		os.Exit(2)
	}
}

func post(cl *http.Client, url, tok string, body any) (int, []byte) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, err := cl.Do(req)
	if err != nil {
		return 0, nil
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, out
}

func run(cl *http.Client, base string, tokens []user, conc int, warm, dur time.Duration) {
	var pick []string
	for _, m := range mix {
		for i := 0; i < m.weight; i++ {
			pick = append(pick, m.path)
		}
	}
	var (
		mu      sync.Mutex
		samples []sample
		wg      sync.WaitGroup
	)
	start := time.Now()
	measureFrom := start.Add(warm)
	stop := measureFrom.Add(dur)
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			rng := rand.New(rand.NewSource(int64(w) + 1))
			for time.Now().Before(stop) {
				tmpl := pick[rng.Intn(len(pick))]
				u := tokens[rng.Intn(len(tokens))]
				now := time.Now()
				monday := now.AddDate(0, 0, -((int(now.Weekday()) + 6) % 7)).Format("2006-01-02")
				path := strings.NewReplacer("{subject}", u.subject, "{monday}", monday, "{now}", now.Format("2006-01-02T15:04")).Replace(tmpl)
				p := tmpl
				if i := strings.Index(p, "?"); i >= 0 {
					p = p[:i] // report by route, not by each student's query string
				}
				t0 := time.Now()
				req, _ := http.NewRequest("GET", base+path, nil)
				req.Header.Set("Authorization", "Bearer "+u.token)
				res, err := cl.Do(req)
				st := 0
				if err == nil {
					_, _ = io.Copy(io.Discard, res.Body)
					_ = res.Body.Close()
					st = res.StatusCode
				}
				if t0.Before(measureFrom) {
					continue
				}
				mu.Lock()
				samples = append(samples, sample{p, st, time.Since(t0)})
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	report(samples, conc, dur)
}

func pct(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	i := int(float64(len(d)-1) * p)
	return d[i]
}

func report(samples []sample, conc int, dur time.Duration) {
	by := map[string][]time.Duration{}
	statuses := map[int]int{}
	var all []time.Duration
	errs := 0
	for _, s := range samples {
		by[s.path] = append(by[s.path], s.d)
		statuses[s.status]++
		all = append(all, s.d)
		if s.status < 200 || s.status > 299 {
			errs++
		}
	}
	paths := make([]string, 0, len(by))
	for p := range by {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, d := range by {
		sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	}
	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
	fmt.Printf("machine: %s/%s, %d CPUs (client and server share it), concurrency %d, measured %s\n", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), conc, dur)
	fmt.Printf("%-34s %7s %6s %8s %8s %8s %8s\n", "endpoint", "n", "errs", "p50", "p95", "p99", "max")
	for _, p := range paths {
		d := by[p]
		e := 0
		for _, s := range samples {
			if s.path == p && (s.status < 200 || s.status > 299) {
				e++
			}
		}
		fmt.Printf("%-34s %7d %6d %8s %8s %8s %8s\n", p, len(d), e, r(pct(d, .5)), r(pct(d, .95)), r(pct(d, .99)), r(d[len(d)-1]))
	}
	fmt.Printf("%-34s %7d %6d %8s %8s %8s %8s\n", "ALL", len(all), errs, r(pct(all, .5)), r(pct(all, .95)), r(pct(all, .99)), r(pct(all, 1)))
	fmt.Printf("throughput: %.0f requests/s\n", float64(len(all))/dur.Seconds())
	var codes []string
	for c, n := range statuses {
		codes = append(codes, fmt.Sprintf("%d:%d", c, n))
	}
	sort.Strings(codes)
	fmt.Println("status counts:", strings.Join(codes, " "))
}

func r(d time.Duration) string { return d.Round(10 * time.Microsecond).String() }
