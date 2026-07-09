package vectorstore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"knowledge-platform/internal/models"
)

// QdrantStore talks to Qdrant over its plain HTTP API. Using raw HTTP
// instead of the official Go client keeps the dependency footprint
// small and makes the request/response shape easy to reason about.
type QdrantStore struct {
	baseURL    string
	collection string
	client     *http.Client
}

func NewQdrantStore(baseURL, collection string) *QdrantStore {
	return &QdrantStore{
		baseURL:    baseURL,
		collection: collection,
		client:     &http.Client{Timeout: 30 * time.Second},
	}
}

// EnsureCollection creates the collection if it doesn't already exist.
//
// If the collection already exists, Qdrant's PUT is a no-op - it will NOT
// resize an existing collection to match `dims`. That matters here because
// EMBEDDING_PROVIDER is switchable (local Ollama = 768-dim, OpenAI = 1536-dim),
// and the collection lives in a named Docker volume that survives restarts.
// Without this check, switching providers (or re-running ingestion after
// changing .env) silently leaves a collection sized for the *old* provider,
// and every upsert with the new provider's vectors fails with a 400 from
// Qdrant that gives no hint the dimension is the actual cause.
func (q *QdrantStore) EnsureCollection(ctx context.Context, dims int) error {
	getReq, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/collections/%s", q.baseURL, q.collection), nil)
	getResp, err := q.client.Do(getReq)
	if err != nil {
		return fmt.Errorf("could not reach Qdrant at %s - is `docker-compose up` running?: %w", q.baseURL, err)
	}
	defer getResp.Body.Close()

	if getResp.StatusCode == http.StatusOK {
		var parsed struct {
			Result struct {
				Config struct {
					Params struct {
						Vectors struct {
							Size int `json:"size"`
						} `json:"vectors"`
					} `json:"params"`
				} `json:"config"`
			} `json:"result"`
		}
		if decodeErr := json.NewDecoder(getResp.Body).Decode(&parsed); decodeErr == nil {
			existingDims := parsed.Result.Config.Params.Vectors.Size
			if existingDims != 0 && existingDims != dims {
				return fmt.Errorf(
					"qdrant collection %q already exists with vector size %d, but the current embedding provider produces %d-dim vectors. "+
						"This usually means EMBEDDING_PROVIDER was changed after data was already ingested. "+
						"Either set QDRANT_COLLECTION to a new name in .env, or wipe the old collection with: "+
						"curl -X DELETE %s/collections/%s (or `docker compose down -v` to reset everything)",
					q.collection, existingDims, dims, q.baseURL, q.collection,
				)
			}
		}
		// Collection exists and dims match (or we couldn't parse config) - nothing to do.
		return nil
	}

	// Collection doesn't exist (404) - create it.
	body, _ := json.Marshal(map[string]any{
		"vectors": map[string]any{"size": dims, "distance": "Cosine"},
	})
	req, _ := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/collections/%s", q.baseURL, q.collection), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := q.client.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach Qdrant at %s - is `docker-compose up` running?: %w", q.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("qdrant collection creation failed with status %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

type point struct {
	ID      string         `json:"id"`
	Vector  []float32      `json:"vector"`
	Payload map[string]any `json:"payload"`
}

// Upsert stores a chunk + its embedding, along with enough metadata in
// the payload to reconstruct a Citation without a round-trip to Postgres.
func (q *QdrantStore) Upsert(ctx context.Context, chunk models.Chunk, vector []float32) error {
	p := point{
		ID:     chunk.ID,
		Vector: vector,
		Payload: map[string]any{
			"repo":        chunk.Repo,
			"source":      string(chunk.Source),
			"external_id": chunk.ExternalID,
			"author":      chunk.Author,
			"text":        chunk.Text,
			"file_paths":  chunk.FilePaths,
			"symbols":     chunk.Symbols,
			"linked_ids":  chunk.LinkedIDs,
			"url":         chunk.URL,
			"created_at":  chunk.CreatedAt,
		},
	}
	body, _ := json.Marshal(map[string]any{"points": []point{p}})
	req, _ := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/collections/%s/points", q.baseURL, q.collection), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := q.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("qdrant upsert failed with status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// SearchResult is one hit from a similarity search.
type SearchResult struct {
	Score   float64        `json:"score"`
	Payload map[string]any `json:"payload"`
	ID      string         `json:"id"`
}

// Search performs a top-K cosine similarity search.
func (q *QdrantStore) Search(ctx context.Context, vector []float32, topK int) ([]SearchResult, error) {
	body, _ := json.Marshal(map[string]any{
		"vector":       vector,
		"limit":        topK,
		"with_payload": true,
	})
	req, _ := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("%s/collections/%s/points/search", q.baseURL, q.collection), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := q.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		Result []SearchResult `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	return parsed.Result, nil
}
