package mcp

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/maestro/runledger/internal/store"
	"github.com/maestro/runledger/internal/worker"
)

type Server struct {
	Store *store.Store
}

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResp struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id"`
	Result  any    `json:"result,omitempty"`
	Error   *rpcErr `json:"error,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSON(w, map[string]any{
				"name":    "runledger",
				"version": "0.1.0",
				"tools":   toolDefs(),
			})
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req rpcReq
		if err := json.Unmarshal(body, &req); err != nil {
			writeJSON(w, rpcResp{JSONRPC: "2.0", ID: nil, Error: &rpcErr{Code: -32700, Message: "parse error"}})
			return
		}
		res, rpcErr := s.dispatch(r, req)
		resp := rpcResp{JSONRPC: "2.0", ID: req.ID, Result: res, Error: rpcErr}
		writeJSON(w, resp)
	})
}

func toolDefs() []map[string]any {
	return []map[string]any{
		{"name": "list_runs", "description": "List benchmark runs", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		{"name": "get_run", "description": "Get a run with attempts", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"run_id": map[string]any{"type": "string"}}, "required": []string{"run_id"}}},
		{"name": "compare_runs", "description": "Compare two runs on shared tasks", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"a": map[string]any{"type": "string"}, "b": map[string]any{"type": "string"}}, "required": []string{"a", "b"}}},
		{"name": "list_model_profiles", "description": "List model profiles", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
	}
}

func (s *Server) dispatch(r *http.Request, req rpcReq) (any, *rpcErr) {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "runledger", "version": "0.1.0"},
		}, nil
	case "tools/list":
		return map[string]any{"tools": toolDefs()}, nil
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcErr{Code: -32602, Message: "invalid params"}
		}
		out, err := s.callTool(r, p.Name, p.Arguments)
		if err != nil {
			return nil, &rpcErr{Code: -32000, Message: err.Error()}
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": string(b)}},
			"isError": false,
		}, nil
	case "notifications/initialized", "ping":
		return map[string]any{}, nil
	default:
		return nil, &rpcErr{Code: -32601, Message: "method not found: " + req.Method}
	}
}

func (s *Server) callTool(r *http.Request, name string, args map[string]any) (any, error) {
	ctx := r.Context()
	switch name {
	case "list_runs":
		runs, err := s.Store.ListRuns(ctx)
		return map[string]any{"runs": runs}, err
	case "get_run":
		id, _ := args["run_id"].(string)
		run, err := s.Store.GetRun(ctx, id)
		if err != nil {
			return nil, err
		}
		snap, _ := s.Store.GetSnapshot(ctx, run.SnapshotID)
		attempts, _ := s.Store.ListAttemptsForRun(ctx, id)
		return map[string]any{"run": run, "snapshot": snap, "attempts": attempts}, nil
	case "compare_runs":
		a, _ := args["a"].(string)
		b, _ := args["b"].(string)
		return worker.CompareRuns(ctx, s.Store, a, b)
	case "list_model_profiles":
		profiles, err := s.Store.ListModelProfiles(ctx)
		return map[string]any{"model_profiles": profiles}, err
	default:
		return nil, errToolUnknown(name)
	}
}

type toolErr string

func (e toolErr) Error() string { return string(e) }

func errToolUnknown(name string) error { return toolErr("unknown tool: " + name) }

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
