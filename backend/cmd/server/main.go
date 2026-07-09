package main

import (
	"context"
	"log"
	"net/http"

	"knowledge-platform/internal/api"
	"knowledge-platform/internal/config"
	"knowledge-platform/internal/db"
	"knowledge-platform/internal/embedding"
	"knowledge-platform/internal/ingestion"
	"knowledge-platform/internal/rag"
	"knowledge-platform/internal/vectorstore"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	log.Printf("embedding provider: %s | llm provider: %s (use 'local' for a fully free setup via Ollama)", cfg.EmbeddingProvider, cfg.LLMProvider)

	pg, err := db.Connect(ctx, cfg.PostgresURL)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer pg.Close()

	vectors := vectorstore.NewQdrantStore(cfg.QdrantURL, cfg.QdrantCollection)

	embedder, err := embedding.NewProvider(cfg.EmbeddingProvider, cfg.OpenAIAPIKey, cfg.OllamaURL)
	if err != nil {
		log.Fatalf("embedding provider: %v", err)
	}

	llm, err := rag.NewLLM(cfg.LLMProvider, cfg.OpenAIAPIKey, cfg.OllamaURL)
	if err != nil {
		log.Fatalf("llm provider: %v", err)
	}

	gh := ingestion.NewGitHubIngestor(cfg.GitHubToken)
	orchestrator := ingestion.NewOrchestrator(gh, embedder, vectors, pg)
	pipeline := rag.NewPipeline(embedder, vectors, pg, llm)

	server := api.NewServer(orchestrator, pipeline, pg)

	log.Printf("listening on :%s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, server.Routes()); err != nil {
		log.Fatal(err)
	}
}
