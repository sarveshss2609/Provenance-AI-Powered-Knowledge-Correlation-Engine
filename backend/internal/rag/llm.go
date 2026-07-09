package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// LLM abstracts the answer-synthesis call so swapping providers is a
// config change, same pattern as the embedding.Provider interface.
type LLM interface {
	Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error)
}

func NewLLM(provider, openAIKey, ollamaURL string) (LLM, error) {
	switch provider {
	case "openai":
		if openAIKey == "" {
			return nil, fmt.Errorf("OPENAI_API_KEY is required when LLM_PROVIDER=openai")
		}
		return &OpenAILLM{apiKey: openAIKey, model: "gpt-4o-mini"}, nil
	case "local", "":
		return &OllamaLLM{baseURL: ollamaURL, model: "llama3"}, nil
	default:
		return nil, fmt.Errorf("unknown LLM provider: %s", provider)
	}
}

// --- OpenAI (paid, a few dollars for a whole semester of testing) ---

type OpenAILLM struct {
	apiKey string
	model  string
}

func (o *OpenAILLM) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"model": o.model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"temperature": 0.2,
	})
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+o.apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("openai returned no choices")
	}
	return parsed.Choices[0].Message.Content, nil
}

// --- Ollama (free, runs locally - default) ---

type OllamaLLM struct {
	baseURL string
	model   string
}

func (o *OllamaLLM) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	fullPrompt := systemPrompt + "\n\n" + userPrompt
	body, _ := json.Marshal(map[string]any{
		"model":  o.model,
		"prompt": fullPrompt,
		"stream": false,
		"options": map[string]any{
			"temperature": 0.2,
			"num_predict": 384,
		},
	})
	req, err := http.NewRequestWithContext(ctx, "POST", o.baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not reach Ollama at %s - is it running? (`ollama serve`, `ollama pull llama3`): %w", o.baseURL, err)
	}
	defer resp.Body.Close()

	var parsed struct {
		Response string `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", err
	}
	return parsed.Response, nil
}
