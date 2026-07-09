package config

import (
	"os"

	"github.com/joho/godotenv"
)

// Config centralizes every knob the app needs. Everything here has a
// free/local default so the project runs without spending money;
// paid providers are opt-in via env vars.
type Config struct {
	Port string

	GitHubToken string // optional for public repos, raises rate limit from 60/hr to 5000/hr

	PostgresURL string
	QdrantURL   string

	// Provider selects which backend does embeddings/LLM calls.
	// "local"  -> Ollama running on the same machine (free)
	// "openai" -> OpenAI API (paid, ~$0.02/1M tokens for embeddings)
	EmbeddingProvider string
	LLMProvider       string

	OpenAIAPIKey string
	OllamaURL    string // e.g. http://localhost:11434

	QdrantCollection string
}

func Load() *Config {
	_ = godotenv.Load() // ok if .env is missing, we fall back to env/defaults

	return &Config{
		Port:              getEnv("PORT", "8080"),
		GitHubToken:       getEnv("GITHUB_TOKEN", ""),
		PostgresURL:       getEnv("POSTGRES_URL", "postgres://postgres:postgres@localhost:5432/knowledge?sslmode=disable"),
		QdrantURL:         getEnv("QDRANT_URL", "http://localhost:6333"),
		EmbeddingProvider: getEnv("EMBEDDING_PROVIDER", "local"),
		LLMProvider:       getEnv("LLM_PROVIDER", "local"),
		OpenAIAPIKey:      getEnv("OPENAI_API_KEY", ""),
		OllamaURL:         getEnv("OLLAMA_URL", "http://localhost:11434"),
		QdrantCollection:  getEnv("QDRANT_COLLECTION", "knowledge_chunks"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
