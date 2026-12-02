package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"

	"github.com/maestro/runledger/internal/store"
	"github.com/maestro/runledger/internal/worker"
)

//go:embed templates/*
var tmplFS embed.FS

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
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

func (u *UI) home(w http.ResponseWriter, r *http.Request) {
	runs, err := u.Store.ListRuns(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	type row struct {
		Run      store.Run
		Snapshot *store.RunSnapshot
		Attempts int
	}
	var rows []row
	for _, run := range runs {
		snap, _ := u.Store.GetSnapshot(r.Context(), run.SnapshotID)
		atts, _ := u.Store.ListAttemptsForRun(r.Context(), run.ID)
		rows = append(rows, row{Run: run, Snapshot: snap, Attempts: len(atts)})
	}
	_ = u.Tmpl.ExecuteTemplate(w, "home.html", map[string]any{"Rows": rows})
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
	_ = u.Tmpl.ExecuteTemplate(w, "run.html", map[string]any{
		"Run": run, "Snapshot": snap, "Attempts": attempts,
	})
}

func (u *UI) comparePage(w http.ResponseWriter, r *http.Request) {
	a := r.URL.Query().Get("a")
	b := r.URL.Query().Get("b")
	data := map[string]any{"A": a, "B": b}
	if a != "" && b != "" {
		res, err := worker.CompareRuns(r.Context(), u.Store, a, b)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		data["Result"] = res
	}
	_ = u.Tmpl.ExecuteTemplate(w, "compare.html", data)
}

func (u *UI) models(w http.ResponseWriter, r *http.Request) {
	profiles, err := u.Store.ListModelProfiles(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	_ = u.Tmpl.ExecuteTemplate(w, "models.html", map[string]any{"Profiles": profiles})
}
