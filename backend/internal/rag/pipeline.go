package rag

import (
	"context"
	"fmt"
	"strings"

	"knowledge-platform/internal/db"
	"knowledge-platform/internal/embedding"
	"knowledge-platform/internal/models"
	"knowledge-platform/internal/vectorstore"
)

type Pipeline struct {
	embedder embedding.Provider
	store    *vectorstore.QdrantStore
	pg       *db.Store
	llm      LLM
}

func NewPipeline(embedder embedding.Provider, store *vectorstore.QdrantStore, pg *db.Store, llm LLM) *Pipeline {
	return &Pipeline{embedder: embedder, store: store, pg: pg, llm: llm}
}

// Answer runs the full flow: embed the question -> vector search ->
// pull correlated chunks via Postgres links -> build a grounded prompt
// -> ask the LLM to answer using ONLY the provided evidence, with
// citations -> post-process for confidence and conflicts.
func (p *Pipeline) Answer(ctx context.Context, repo, question string, topK int) (*models.AnswerResult, error) {
	qVector, err := p.embedder.Embed(ctx, question)
	if err != nil {
		return nil, fmt.Errorf("embedding question: %w", err)
	}

	hits, err := p.store.Search(ctx, qVector, topK)
	if err != nil {
		return nil, fmt.Errorf("vector search: %w", err)
	}

	if len(hits) == 0 {
		return &models.AnswerResult{
			Question:   question,
			Answer:     "I couldn't find any indexed history relevant to this question. Either nothing was documented, or this repo hasn't been ingested yet.",
			Confidence: models.ConfidenceNone,
		}, nil
	}

	// Pull in correlated chunks (e.g. if the top hit is a commit, also
	// grab PR discussion that shares its symbols/linked IDs) so the LLM
	// sees the full picture, not just isolated top-K hits.
	citations, edges := p.expandWithCorrelation(ctx, repo, hits)

	prompt := buildPrompt(question, citations)
	raw, err := p.llm.Complete(ctx, systemPrompt, prompt)
	if err != nil {
		return nil, fmt.Errorf("llm synthesis: %w", err)
	}

	confidence := scoreConfidence(citations)
	conflicts := detectConflictHints(raw)

	return &models.AnswerResult{
		Question:   question,
		Answer:     raw,
		Confidence: confidence,
		Citations:  citations,
		Conflicts:  conflicts,
		GraphEdges: edges,
	}, nil
}

func (p *Pipeline) expandWithCorrelation(ctx context.Context, repo string, hits []vectorstore.SearchResult) ([]models.Citation, []models.CorrelationEdge) {
	var citations []models.Citation
	var edges []models.CorrelationEdge
	seen := map[string]bool{}

	for _, h := range hits {
		c := citationFromPayload(h)
		if !seen[c.ChunkID] {
			seen[c.ChunkID] = true
			citations = append(citations, c)
		}

		// Correlate via shared symbols/linked IDs stored in Postgres.
		symbols, _ := h.Payload["symbols"].([]any)
		for _, s := range symbols {
			symStr, _ := s.(string)
			if symStr == "" {
				continue
			}
			related, err := p.pg.FindBySymbol(ctx, repo, symStr)
			if err != nil {
				continue
			}
			for _, r := range related {
				if seen[r.ID] {
					continue
				}
				seen[r.ID] = true
				citations = append(citations, models.Citation{
					ChunkID:   r.ID,
					Source:    r.Source,
					Snippet:   truncateForDisplay(r.Text),
					URL:       r.URL,
					Author:    r.Author,
					CreatedAt: r.CreatedAt,
				})
				edges = append(edges, models.CorrelationEdge{
					FromChunkID: c.ChunkID,
					ToChunkID:   r.ID,
					Reason:      "shared_symbol:" + symStr,
					Weight:      1.0,
				})
			}
		}
	}
	return citations, edges
}

func citationFromPayload(h vectorstore.SearchResult) models.Citation {
	get := func(k string) string {
		v, _ := h.Payload[k].(string)
		return v
	}
	return models.Citation{
		ChunkID: h.ID,
		Source:  models.SourceType(get("source")),
		Snippet: truncateForDisplay(get("text")),
		URL:     get("url"),
		Author:  get("author"),
	}
}

func truncateForDisplay(s string) string {
	const max = 400
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

const systemPrompt = `You are an assistant that explains engineering decisions using ONLY the evidence provided below (commits, PR descriptions, and review comments). 

Rules:
1. Never invent information that isn't in the provided evidence.
2. Every claim you make must be traceable to one of the numbered sources below - refer to them as [Source N].
3. If the evidence is thin, weak, or only tangentially related, say so explicitly rather than presenting a confident answer.
4. If two sources appear to contradict each other, point that out explicitly instead of silently picking one.
5. Be concise - a few sentences is usually enough.`

func buildPrompt(question string, citations []models.Citation) string {
	var b strings.Builder
	b.WriteString("Question: " + question + "\n\nEvidence:\n")
	for i, c := range citations {
		b.WriteString(fmt.Sprintf("\n[Source %d] (%s by %s)\n%s\n", i+1, c.Source, c.Author, c.Snippet))
	}
	b.WriteString("\nAnswer the question using only the sources above, citing [Source N] for each claim.")
	return b.String()
}

// scoreConfidence is a heuristic, not a model call: it looks at *what
// kind* of evidence was retrieved to decide how much to trust the
// answer. Direct discussion (PR comments/descriptions) counts as
// strong evidence; commit-message-only or a single weak hit is labeled
// lower confidence so the UI can be honest about uncertainty.
func scoreConfidence(citations []models.Citation) models.ConfidenceLevel {
	if len(citations) == 0 {
		return models.ConfidenceNone
	}
	hasDiscussion := false
	for _, c := range citations {
		if c.Source == models.SourcePRComment || c.Source == models.SourcePRBody || c.Source == models.SourceIssue {
			hasDiscussion = true
			break
		}
	}
	switch {
	case hasDiscussion && len(citations) >= 2:
		return models.ConfidenceHigh
	case hasDiscussion:
		return models.ConfidenceMedium
	default:
		return models.ConfidenceLow // commit-only evidence, no discussion found
	}
}

// detectConflictHints does a cheap keyword scan over the model's own
// output - if it explicitly flagged a contradiction per our system
// prompt instructions, surface that as a structured field the frontend
// can highlight, instead of leaving it buried in prose.
func detectConflictHints(answer string) []string {
	var hints []string
	lower := strings.ToLower(answer)
	markers := []string{"contradict", "however, another source", "conflicting", "disagree"}
	for _, m := range markers {
		if strings.Contains(lower, m) {
			hints = append(hints, "The answer notes a possible conflict between sources - review citations carefully.")
			break
		}
	}
	return hints
}
