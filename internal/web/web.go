package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/maestro/runledger/internal/compare"
	"github.com/maestro/runledger/internal/stats"
	"github.com/maestro/runledger/internal/store"
	"github.com/maestro/runledger/internal/worker"
)

//go:embed templates/*
var tmplFS embed.FS

//go:embed static/app.css
var appCSS string // inlined per page so /login renders before auth

type UI struct {
	Store *store.Store
	Tmpl  *template.Template
}

func New(s *store.Store) (*UI, error) {
	t, err := template.New("").Funcs(template.FuncMap{
		"prettyJSON": func(raw string) string {
			var value any
			if json.Unmarshal([]byte(raw), &value) != nil {
				return raw
			}
			formatted, err := json.MarshalIndent(value, "", "  ")
			if err != nil {
				return raw
			}
			return string(formatted)
		},
		"ptrInt": func(p *int) string {
			if p == nil {
				return "—"
			}
			return strconv.Itoa(*p)
		},
		"ptrFloat": func(p *float64) string {
			if p == nil {
				return "—"
			}
			return fmt.Sprintf("%.2f", *p)
		},
		"css": func() template.CSS { return template.CSS(appCSS) },
		"pct": func(f float64) string { return fmt.Sprintf("%.0f%%", f*100) },
		"short": func(v string) string {
			if len(v) > 8 {
				return v[:8]
			}
			return v
		},
		"ratio": func(a, b int) int {
			if b == 0 {
				return 0
			}
			return a * 100 / b
		},
		"dur": func(p *float64) string {
			if p == nil {
				return "—"
			}
			return (time.Duration(*p * float64(time.Second))).Round(time.Second).String()
		},
		"outcome": func(v *compare.AttemptView) string {
			o, _ := stats.Classify(store.Attempt{AgentExit: v.AgentExit, JudgeExit: v.JudgeExit, Clean: v.Clean})
			return string(o)
		},
		"yesNo": func(b bool) string {
			if b {
				return "yes"
			}
			return "no"
		},
	}).ParseFS(tmplFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &UI{Store: s, Tmpl: t}, nil
}

func (u *UI) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", u.home)
	mux.HandleFunc("GET /runs/{id}", u.runDetail)
	mux.HandleFunc("GET /compare", u.comparePage)
	mux.HandleFunc("GET /models", u.models)
	mux.HandleFunc("GET /tests", u.tests)
	mux.HandleFunc("POST /runs/{id}/retest", u.retest)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

func (u *UI) home(w http.ResponseWriter, r *http.Request) {
	o, err := stats.Build(r.Context(), u.Store)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	u.render(w, "home.html", map[string]any{"Title": "Overview", "Nav": "runs", "O": o})
}

func (u *UI) render(w http.ResponseWriter, name string, data map[string]any) {
	if err := u.Tmpl.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), 500)
	}
}

func (u *UI) tests(w http.ResponseWriter, r *http.Request) {
	rows, err := stats.Tasks(r.Context(), u.Store)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	u.render(w, "tests.html", map[string]any{"Title": "Tests", "Nav": "tests", "Rows": rows})
}

// retest mirrors POST /api/runs/clone: clone the snapshot and queue a new run.
func (u *UI) retest(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "cross-site request rejected", http.StatusForbidden)
		return
	}
	run, err := u.Store.GetRun(r.Context(), r.PathValue("id"))
	if err != nil {
		http.Error(w, "run not found", http.StatusNotFound)
		return
	}
	snap, err := u.Store.CloneSnapshot(r.Context(), run.SnapshotID, uuid.NewString())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	nr := store.Run{ID: uuid.NewString(), SnapshotID: snap.ID, Status: store.StatusQueued, Source: "retest"}
	if err := u.Store.InsertRun(r.Context(), nr); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, "/runs/"+nr.ID, http.StatusSeeOther)
}

func (u *UI) runDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	run, err := u.Store.GetRun(r.Context(), id)
	if err != nil {
		http.Error(w, "not found", 404)
		return
	}
	snap, _ := u.Store.GetSnapshot(r.Context(), run.SnapshotID)
	attempts, _ := u.Store.ListAttemptsForRun(r.Context(), id)
	matrix, _ := stats.RunMatrix(r.Context(), u.Store, id)
	u.render(w, "run.html", map[string]any{
		"Title": "Run " + id, "Nav": "runs", "Run": run, "Snapshot": snap, "Attempts": attempts, "Matrix": matrix,
	})
}

func (u *UI) comparePage(w http.ResponseWriter, r *http.Request) {
	a := r.URL.Query().Get("a")
	b := r.URL.Query().Get("b")
	data := map[string]any{"Title": "Compare", "Nav": "compare", "A": a, "B": b}
	if a != "" && b != "" {
		res, err := worker.CompareRuns(r.Context(), u.Store, a, b)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		data["Result"] = res
	}
	u.render(w, "compare.html", data)
}

func (u *UI) models(w http.ResponseWriter, r *http.Request) {
	profiles, err := u.Store.ListModelProfiles(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	u.render(w, "models.html", map[string]any{"Title": "Models", "Nav": "models", "Profiles": profiles})
}

// sameOrigin blocks cross-site form posts (CSRF). Non-browser clients send neither header.
func sameOrigin(r *http.Request) bool {
	if sfs := r.Header.Get("Sec-Fetch-Site"); sfs != "" {
		return sfs == "same-origin"
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		return err == nil && u.Host == r.Host
	}
	return true
}
