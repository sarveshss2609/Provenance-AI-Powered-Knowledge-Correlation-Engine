package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"knowledge-platform/internal/db"
	"knowledge-platform/internal/ingestion"
	"knowledge-platform/internal/rag"
)

type Server struct {
	orchestrator *ingestion.Orchestrator
	pipeline     *rag.Pipeline
	pg           *db.Store
}

func NewServer(o *ingestion.Orchestrator, p *rag.Pipeline, pg *db.Store) *Server {
	return &Server{orchestrator: o, pipeline: p, pg: pg}
}

// Routes builds the HTTP mux. Uses Go 1.22's stdlib method+path
// patterns (e.g. "POST /api/query") so no router dependency is needed.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/ingest", s.handleIngest)
	mux.HandleFunc("POST /api/query", s.handleQuery)
	mux.HandleFunc("GET /api/gaps", s.handleGaps)
	mux.HandleFunc("GET /api/symbol-history", s.handleSymbolHistory)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

type ingestRequest struct {
	Owner    string `json:"owner"`
	Repo     string `json:"repo"`
	MaxItems int    `json:"max_items"`
}

// handleIngest triggers a one-shot backfill for a public repo and
// streams progress back via Server-Sent Events, so the frontend shows
// live status instead of a blind spinner during a potentially
// multi-minute ingestion run.
func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	var req ingestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Owner == "" || req.Repo == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("owner and repo are required"))
		return
	}
	if req.MaxItems == 0 {
		req.MaxItems = 50
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("streaming not supported"))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Minute)
	defer cancel()

	sendEvent := func(event string, data any) {
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		flusher.Flush()
	}

	err := s.orchestrator.Run(ctx, req.Owner, req.Repo, req.MaxItems, func(stage string, done, total int) {
		sendEvent("progress", map[string]any{"stage": stage, "done": done, "total": total})
	})
	if err != nil {
		sendEvent("error", map[string]string{"error": err.Error()})
		return
	}
	sendEvent("complete", map[string]string{"status": "done"})
}

type queryRequest struct {
	Repo     string `json:"repo"`
	Question string `json:"question"`
	TopK     int    `json:"top_k"`
}

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	var req queryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Repo == "" || req.Question == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("repo and question are required"))
		return
	}
	if req.TopK == 0 {
		req.TopK = 6
	}

	result, err := s.pipeline.Answer(r.Context(), req.Repo, req.Question, req.TopK)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGaps(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	if repo == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("repo query param required, e.g. ?repo=owner/name"))
		return
	}
	gaps, err := s.pg.FindGaps(r.Context(), repo)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"gaps": gaps})
}

func (s *Server) handleSymbolHistory(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	symbol := r.URL.Query().Get("symbol")
	if repo == "" || symbol == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("repo and symbol query params required"))
		return
	}
	chunks, err := s.pg.FindBySymbol(r.Context(), repo, symbol)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": chunks})
}
