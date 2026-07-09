package db

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lib/pq"

	_ "github.com/lib/pq" // postgres driver registration
	"knowledge-platform/internal/models"
)

const schema = `
CREATE TABLE IF NOT EXISTS chunks (
	id           TEXT PRIMARY KEY,
	repo         TEXT NOT NULL,
	source       TEXT NOT NULL,
	external_id  TEXT NOT NULL,
	author       TEXT,
	text         TEXT NOT NULL,
	file_paths   TEXT[],
	symbols      TEXT[],
	linked_ids   TEXT[],
	url          TEXT,
	created_at   TIMESTAMPTZ NOT NULL,
	has_discussion BOOLEAN DEFAULT FALSE
);

CREATE TABLE IF NOT EXISTS correlation_edges (
	from_chunk_id TEXT NOT NULL,
	to_chunk_id   TEXT NOT NULL,
	reason        TEXT NOT NULL,
	weight        DOUBLE PRECISION NOT NULL,
	PRIMARY KEY (from_chunk_id, to_chunk_id)
);

CREATE INDEX IF NOT EXISTS idx_chunks_repo ON chunks(repo);
CREATE INDEX IF NOT EXISTS idx_chunks_symbols ON chunks USING GIN(symbols);
CREATE INDEX IF NOT EXISTS idx_chunks_linked_ids ON chunks USING GIN(linked_ids);
`

type Store struct {
	db *sql.DB
}

func Connect(ctx context.Context, url string) (*Store, error) {
	conn, err := sql.Open("postgres", url)
	if err != nil {
		return nil, fmt.Errorf("could not open postgres connection: %w", err)
	}
	if err := conn.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("could not reach Postgres - is `docker-compose up` running?: %w", err)
	}
	if _, err := conn.ExecContext(ctx, schema); err != nil {
		return nil, fmt.Errorf("schema migration failed: %w", err)
	}
	return &Store{db: conn}, nil
}

func (s *Store) Close() { _ = s.db.Close() }

// SaveChunk stores chunk metadata (not the vector - that lives in Qdrant).
func (s *Store) SaveChunk(ctx context.Context, c models.Chunk, hasDiscussion bool) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO chunks (id, repo, source, external_id, author, text, file_paths, symbols, linked_ids, url, created_at, has_discussion)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (id) DO NOTHING
	`, c.ID, c.Repo, c.Source, c.ExternalID, c.Author, c.Text,
		pq.Array(c.FilePaths), pq.Array(c.Symbols), pq.Array(c.LinkedIDs),
		c.URL, c.CreatedAt, hasDiscussion)
	return err
}

// SaveEdge records a correlation between two chunks.
func (s *Store) SaveEdge(ctx context.Context, e models.CorrelationEdge) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO correlation_edges (from_chunk_id, to_chunk_id, reason, weight)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (from_chunk_id, to_chunk_id) DO UPDATE SET weight = EXCLUDED.weight
	`, e.FromChunkID, e.ToChunkID, e.Reason, e.Weight)
	return err
}

// FindByLinkedID looks up chunks sharing an external reference
// (e.g. all chunks tagged with "#123").
func (s *Store) FindByLinkedID(ctx context.Context, repo, linkedID string) ([]models.Chunk, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, repo, source, external_id, author, text, file_paths, symbols, linked_ids, url, created_at
		FROM chunks WHERE repo = $1 AND $2 = ANY(linked_ids)
	`, repo, linkedID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanChunks(rows)
}

// FindBySymbol finds every chunk that touched a given function/struct
// name - this is the core of "history of this line of code".
func (s *Store) FindBySymbol(ctx context.Context, repo, symbol string) ([]models.Chunk, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, repo, source, external_id, author, text, file_paths, symbols, linked_ids, url, created_at
		FROM chunks WHERE repo = $1 AND $2 = ANY(symbols)
		ORDER BY created_at ASC
	`, repo, symbol)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanChunks(rows)
}

// FindGaps implements the "gap detector": commits with a sizeable diff
// (proxied here by having at least 2 extracted symbols) that have no
// linked PR description or comment discussion touching the same code.
func (s *Store) FindGaps(ctx context.Context, repo string) ([]models.GapFlag, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.repo, c.file_paths, c.url, c.created_at
		FROM chunks c
		WHERE c.repo = $1
		  AND c.source = 'commit'
		  AND array_length(c.symbols, 1) >= 2
		  AND NOT EXISTS (
		      SELECT 1 FROM chunks d
		      WHERE d.repo = c.repo
		        AND d.source IN ('pr_description', 'pr_comment')
		        AND d.symbols && c.symbols
		  )
	`, repo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var gaps []models.GapFlag
	for rows.Next() {
		var g models.GapFlag
		var filePaths pq.StringArray
		if err := rows.Scan(&g.ChunkID, &g.Repo, &filePaths, &g.URL, &g.CreatedAt); err != nil {
			return nil, err
		}
		g.FilePaths = []string(filePaths)
		g.Reason = "significant code change with no linked PR description or review discussion"
		gaps = append(gaps, g)
	}
	return gaps, nil
}

func scanChunks(rows *sql.Rows) ([]models.Chunk, error) {
	var chunks []models.Chunk
	for rows.Next() {
		var c models.Chunk
		var filePaths, symbols, linkedIDs pq.StringArray
		if err := rows.Scan(&c.ID, &c.Repo, &c.Source, &c.ExternalID, &c.Author, &c.Text,
			&filePaths, &symbols, &linkedIDs, &c.URL, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.FilePaths = []string(filePaths)
		c.Symbols = []string(symbols)
		c.LinkedIDs = []string(linkedIDs)
		chunks = append(chunks, c)
	}
	return chunks, nil
}
