package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/maestro/runledger/internal/auth"
	"github.com/maestro/runledger/internal/importrun"
	"github.com/maestro/runledger/internal/mcp"
	"github.com/maestro/runledger/internal/store"
	"github.com/maestro/runledger/internal/web"
	"github.com/maestro/runledger/internal/worker"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		serveCmd(os.Args[2:])
	case "import":
		importCmd(os.Args[2:])
	case "attach-telemetry":
		attachTelemetryCmd(os.Args[2:])
	case "mock-worker":
		mockWorkerCmd(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `runledger — local LLM benchmark ledger

Usage:
  runledger serve --data DIR --token TOKEN [--addr :8080]
  runledger import --data DIR --source PATH [--cohort 5m|15m|30m] [--fail-after N]
  runledger attach-telemetry --data DIR < telemetry.json
  runledger mock-worker --url URL --token TOKEN --worker-id ID
`)
}

func serveCmd(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	data := fs.String("data", "/data", "data directory")
	addr := fs.String("addr", ":8080", "listen address")
	token := fs.String("token", os.Getenv("RUNLEDGER_TOKEN"), "bearer token")
	stale := fs.Duration("stale", 2*time.Minute, "interrupt running jobs after missed heartbeat")
	_ = fs.Parse(args)

	if *token == "" {
		log.Fatal("token required (--token or RUNLEDGER_TOKEN)")
	}
	s, err := store.Open(*data)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()

	ui, err := web.New(s)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	ui.Register(mux)
	api := &worker.API{Store: s, StaleAfter: *stale}
	api.Register(mux)
	mcpServer := &mcp.Server{Store: s}
	mux.Handle("/mcp", mcpServer.Handler())
	mux.Handle("/mcp/", mcpServer.Handler())

	// Health + login without auth for swarm checks / browser sign-in
	outer := http.NewServeMux()
	outer.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	outer.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		next := r.URL.Query().Get("next")
		if next == "" {
			next = "/"
		}
		_ = ui.Tmpl.ExecuteTemplate(w, "login.html", map[string]any{"Title": "Sign in", "Next": next, "Error": ""})
	})
	outer.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		got := r.FormValue("token")
		next := r.FormValue("next")
		if next == "" || !strings.HasPrefix(next, "/") {
			next = "/"
		}
		if got != *token {
			_ = ui.Tmpl.ExecuteTemplate(w, "login.html", map[string]any{
				"Title": "Sign in", "Next": next, "Error": "Invalid token",
			})
			return
		}
		auth.SetTokenCookie(w, r, *token)
		http.Redirect(w, r, next, http.StatusFound)
	})
	outer.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		auth.ClearTokenCookie(w)
		http.Redirect(w, r, "/login", http.StatusFound)
	})
	outer.Handle("/", auth.Middleware(*token, mux))

	log.Printf("runledger listening on %s (data=%s)", *addr, *data)
	log.Fatal(http.ListenAndServe(*addr, outer))
}

func attachTelemetryCmd(args []string) {
	fs := flag.NewFlagSet("attach-telemetry", flag.ExitOnError)
	data := fs.String("data", "/data", "data directory")
	_ = fs.Parse(args)
	var measurements map[string]store.Telemetry
	decoder := json.NewDecoder(os.Stdin)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&measurements); err != nil {
		log.Fatal(err)
	}
	if len(measurements) == 0 {
		log.Fatal("no attempt telemetry supplied")
	}
	s, err := store.Open(*data)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	if err := s.AttachTelemetry(context.Background(), measurements); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Telemetry attached to %d attempts\n", len(measurements))
}

func importCmd(args []string) {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	data := fs.String("data", "/data", "data directory")
	source := fs.String("source", "", "cohort source directory")
	cohort := fs.String("cohort", "", "5m|15m|30m")
	failAfter := fs.Int("fail-after", 0, "stop after N attempts (test incomplete)")
	_ = fs.Parse(args)
	if *source == "" {
		log.Fatal("--source required")
	}
	s, err := store.Open(*data)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	out, err := importrun.Import(context.Background(), s, importrun.Options{
		SourceDir: *source, Cohort: *cohort, FailAfter: *failAfter,
	})
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
	if err != nil {
		log.Fatal(err)
	}
}

func mockWorkerCmd(args []string) {
	fs := flag.NewFlagSet("mock-worker", flag.ExitOnError)
	base := fs.String("url", "http://127.0.0.1:8080", "runledger base URL")
	token := fs.String("token", os.Getenv("RUNLEDGER_TOKEN"), "bearer token")
	workerID := fs.String("worker-id", "mock-1", "worker id")
	_ = fs.Parse(args)
	if *token == "" {
		log.Fatal("token required")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	doJSON := func(method, path string, body any, out any) error {
		var r *http.Request
		var err error
		if body != nil {
			b, _ := json.Marshal(body)
			r, err = http.NewRequest(method, *base+path, bytes.NewReader(b))
			if err != nil {
				return err
			}
			r.Header.Set("Content-Type", "application/json")
		} else {
			r, err = http.NewRequest(method, *base+path, nil)
			if err != nil {
				return err
			}
		}
		r.Header.Set("Authorization", "Bearer "+*token)
		resp, err := client.Do(r)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("%s %s: %s", method, path, resp.Status)
		}
		if out != nil {
			return json.NewDecoder(resp.Body).Decode(out)
		}
		return nil
	}

	var claim struct {
		Run *store.Run `json:"run"`
	}
	if err := doJSON("POST", "/api/worker/claim", map[string]string{"worker_id": *workerID}, &claim); err != nil {
		log.Fatal(err)
	}
	if claim.Run == nil {
		fmt.Println(`{"run":null}`)
		return
	}
	runID := claim.Run.ID
	_ = doJSON("POST", "/api/worker/heartbeat", map[string]string{"worker_id": *workerID, "run_id": runID}, nil)
	exit, judge := 0, 0
	sec := 1.5
	var submitOut map[string]any
	if err := doJSON("POST", "/api/worker/submit", map[string]any{
		"worker_id": *workerID, "run_id": runID,
		"task_id": "mock-task", "model_profile_id": "mock-model",
		"iteration": 1, "agent_exit": exit, "judge_exit": judge,
		"seconds": sec, "clean": true, "fingerprint": "mock-" + runID,
	}, &submitOut); err != nil {
		log.Fatal(err)
	}
	if err := doJSON("POST", "/api/worker/complete", map[string]string{"worker_id": *workerID, "run_id": runID}, nil); err != nil {
		log.Fatal(err)
	}
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"run_id": runID, "submit": submitOut})
}
