package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maestro/runledger/internal/importrun"
	"github.com/maestro/runledger/internal/store"
	"github.com/maestro/runledger/internal/web"
)

func server(t *testing.T, doImport bool) (*store.Store, http.Handler, string) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	runID := ""
	if doImport {
		out, err := importrun.Import(context.Background(), s, importrun.Options{
			SourceDir: filepath.Join("..", "..", "testdata", "synthetic", "cohort-5m"), Cohort: "5m"})
		if err != nil {
			t.Fatal(err)
		}
		runID = out.RunID
	}
	ui, err := web.New(s)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	ui.Register(mux)
	return s, mux, runID
}

func do(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, code int, want ...string) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	for _, w := range want {
		if !strings.Contains(rec.Body.String(), w) {
			t.Errorf("body missing %q", w)
		}
	}
}

func TestOverview(t *testing.T) {
	_, h, id := server(t, true)
	expect(t, do(h, "GET", "/"), 200, "Pass rate", "33%", "/runs/"+id, "badge", "<style>")
	_, h, _ = server(t, false)
	expect(t, do(h, "GET", "/"), 200, "No runs yet")
}

func TestTestsPageAndRetest(t *testing.T) {
	s, h, id := server(t, true)
	expect(t, do(h, "GET", "/tests"), 200, "shared", "dual", "Retest")
	rec := do(h, "POST", "/runs/"+id+"/retest")
	if rec.Code != 303 || !strings.HasPrefix(rec.Header().Get("Location"), "/runs/") {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get("Location"))
	}
	runs, _ := s.ListRuns(context.Background())
	if len(runs) != 2 {
		t.Fatalf("runs=%d", len(runs))
	}
	for _, r := range runs {
		if r.ID != id {
			snap, _ := s.GetSnapshot(context.Background(), r.SnapshotID)
			if r.Status != store.StatusQueued || r.Source != "retest" || snap.ClonedFromID == "" {
				t.Fatalf("%+v %+v", r, snap)
			}
		}
	}
	expect(t, do(h, "POST", "/runs/nope/retest"), 404)
	if runs, _ = s.ListRuns(context.Background()); len(runs) != 2 {
		t.Fatal("unknown retest created a run")
	}
}

func TestRunDetail(t *testing.T) {
	s, h, id := server(t, true)
	expect(t, do(h, "GET", "/runs/"+id), 200, `class="timeout"`, `class="pass"`, "judge ok")
	expect(t, do(h, "GET", "/runs/nope"), 404)
	do(h, "POST", "/runs/"+id+"/retest")
	runs, _ := s.ListRuns(context.Background())
	for _, r := range runs {
		if r.ID != id { // retest run has no attempts
			expect(t, do(h, "GET", "/runs/"+r.ID), 200, "Missing", "dashed", "queued")
		}
	}
}

func TestCompareAndModels(t *testing.T) {
	_, h, id := server(t, true)
	expect(t, do(h, "GET", "/compare?a="+id+"&b="+id), 200, "Paired attempts", "badge")
	expect(t, do(h, "GET", "/compare"), 200, "Enter two run IDs")
	expect(t, do(h, "GET", "/models"), 200, "bonsai")
}

func TestRetestRejectsCrossSite(t *testing.T) {
	s, h, id := server(t, true)
	for _, hdr := range [][2]string{{"Sec-Fetch-Site", "cross-site"}, {"Origin", "https://evil.example"}} {
		req := httptest.NewRequest("POST", "/runs/"+id+"/retest", nil)
		req.Header.Set(hdr[0], hdr[1])
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 403 {
			t.Fatalf("%v: %d", hdr, rec.Code)
		}
	}
	if runs, _ := s.ListRuns(context.Background()); len(runs) != 1 {
		t.Fatal("cross-site request created a run")
	}
	req := httptest.NewRequest("POST", "/runs/"+id+"/retest", nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 303 {
		t.Fatalf("same-origin: %d", rec.Code)
	}
}
