package ingestion

import (
	"context"
	"fmt"
	"strings"

	"knowledge-platform/internal/chunking"
	"knowledge-platform/internal/db"
	"knowledge-platform/internal/embedding"
	"knowledge-platform/internal/models"
	"knowledge-platform/internal/vectorstore"
)

// Orchestrator wires ingestion -> chunking -> correlation -> embedding
// -> storage into one pipeline you can trigger for any public repo.
type Orchestrator struct {
	gh       *GitHubIngestor
	embedder embedding.Provider
	vectors  *vectorstore.QdrantStore
	pg       *db.Store
}

func NewOrchestrator(gh *GitHubIngestor, embedder embedding.Provider, vectors *vectorstore.QdrantStore, pg *db.Store) *Orchestrator {
	return &Orchestrator{gh: gh, embedder: embedder, vectors: vectors, pg: pg}
}

type ProgressFunc func(stage string, done, total int)

// Run performs a full backfill for owner/repo: fetch -> chunk -> embed
// -> store in both Qdrant (vector) and Postgres (metadata + correlation).
func (o *Orchestrator) Run(ctx context.Context, owner, repo string, maxItems int, progress ProgressFunc) error {
	if progress == nil {
		progress = func(string, int, int) {}
	}

	progress("fetching from GitHub", 0, 1)
	events, err := o.gh.FetchAll(ctx, owner, repo, maxItems)
	if err != nil {
		return fmt.Errorf("ingestion failed: %w", err)
	}
	progress("fetching from GitHub", 1, 1)

	if err := o.vectors.EnsureCollection(ctx, o.embedder.Dimensions()); err != nil {
		return err
	}

	repoKey := owner + "/" + repo
	total := len(events)

	// Track which PR/issue numbers have discussion, for correlation.
	discussionByRef := map[string]bool{}
	for _, e := range events {
		if e.Source == models.SourcePRComment || e.Source == models.SourcePRBody {
			discussionByRef[e.ExternalID] = true
		}
	}

	for i, e := range events {
		chunk := chunking.FromRawEvent(e)

		vec, err := o.embedder.Embed(ctx, chunk.Text)
		if err != nil {
			return fmt.Errorf("embedding chunk %s: %w", chunk.ExternalID, err)
		}

		if err := o.vectors.Upsert(ctx, chunk, vec); err != nil {
			return fmt.Errorf("storing vector for %s: %w", chunk.ExternalID, err)
		}

		hasDiscussion := len(chunk.Symbols) == 0 || discussionExistsForSymbols(discussionByRef, chunk)
		if err := o.pg.SaveChunk(ctx, chunk, hasDiscussion); err != nil {
			return fmt.Errorf("storing metadata for %s: %w", chunk.ExternalID, err)
		}

		// Correlate via explicit references (e.g. "#123") - cheap and
		// reliable, doesn't need embeddings at all.
		for _, ref := range chunk.LinkedIDs {
			related, err := o.pg.FindByLinkedID(ctx, repoKey, ref)
			if err != nil {
				continue
			}
			for _, r := range related {
				if r.ID == chunk.ID {
					continue
				}
				_ = o.pg.SaveEdge(ctx, models.CorrelationEdge{
					FromChunkID: chunk.ID,
					ToChunkID:   r.ID,
					Reason:      "explicit_reference:" + ref,
					Weight:      1.0,
				})
			}
		}

		progress("embedding + storing", i+1, total)
	}

	return nil
}

func discussionExistsForSymbols(discussionByRef map[string]bool, c models.Chunk) bool {
	for _, ref := range c.LinkedIDs {
		if discussionByRef[strings.TrimPrefix(ref, "#")] {
			return true
		}
	}
	return false
}
