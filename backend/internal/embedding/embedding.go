package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Provider abstracts away *how* we get a vector for a piece of text, so
// swapping between free local models and paid APIs is a one-line config
// change, not a code rewrite.
type Provider interface {
	Embed(ctx context.Context, text string) ([]float32, error)
	Dimensions() int
}

// NewProvider builds the right implementation from config.
func NewProvider(provider, openAIKey, ollamaURL string) (Provider, error) {
	switch provider {
	case "openai":
		if openAIKey == "" {
			return nil, fmt.Errorf("OPENAI_API_KEY is required when EMBEDDING_PROVIDER=openai")
		}
		return &OpenAIEmbedder{apiKey: openAIKey, model: "text-embedding-3-small"}, nil
	case "local", "":
		return &OllamaEmbedder{baseURL: ollamaURL, model: "nomic-embed-text"}, nil
	default:
		return nil, fmt.Errorf("unknown embedding provider: %s", provider)
	}
}

// --- OpenAI (paid, ~$0.02 per 1M tokens - negligible cost, but not free) ---

type OpenAIEmbedder struct {
	apiKey string
	model  string
}

func (o *OpenAIEmbedder) Dimensions() int { return 1536 }

func (o *OpenAIEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	body, _ := json.Marshal(map[string]string{"model": o.model, "input": text})
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+o.apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("openai embedding request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decoding openai embedding response: %w", err)
	}
	if len(parsed.Data) == 0 || len(parsed.Data[0].Embedding) == 0 {
		return nil, fmt.Errorf("openai returned no embedding data")
	}
	return parsed.Data[0].Embedding, nil
}

// --- Ollama (free, runs locally - default so the project costs $0) ---

type OllamaEmbedder struct {
	baseURL string
	model   string
}

// nomic-embed-text produces 768-dim vectors.
func (o *OllamaEmbedder) Dimensions() int { return 768 }

func (o *OllamaEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	body, _ := json.Marshal(map[string]string{"model": o.model, "prompt": text})
	req, err := http.NewRequestWithContext(ctx, "POST", o.baseURL+"/api/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach Ollama at %s - is it running? (`ollama serve`, `ollama pull nomic-embed-text`): %w", o.baseURL, err)
	}
	defer resp.Body.Close()

	// Ollama returns errors as a 4xx/5xx with a JSON body like
	// {"error": "model 'nomic-embed-text' not found, try pulling it first"}.
	// That decodes "successfully" into the struct below (unknown fields are
	// just ignored), leaving Embedding as nil with no Go error - which then
	// gets marshaled as JSON `null` and sent to Qdrant, which rejects it with
	// a cryptic "did not match any variant of untagged enum VectorStruct"
	// instead of the real, actionable problem. Check the status first so we
	// surface Ollama's actual error message.
	if resp.StatusCode != http.StatusOK {
		var errBody struct {
			Error string `json:"error"`
		}
		body, _ := io.ReadAll(resp.Body)
		_ = json.Unmarshal(body, &errBody)
		if errBody.Error != "" {
			return nil, fmt.Errorf("ollama embedding request failed: %s (do you need to run `ollama pull %s`?)", errBody.Error, o.model)
		}
		return nil, fmt.Errorf("ollama embedding request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Embedding []float32 `json:"embedding"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decoding ollama embedding response: %w", err)
	}
	if len(parsed.Embedding) == 0 {
		return nil, fmt.Errorf("ollama returned an empty embedding for model %q - check `ollama list` includes it", o.model)
	}
	return parsed.Embedding, nil
}
