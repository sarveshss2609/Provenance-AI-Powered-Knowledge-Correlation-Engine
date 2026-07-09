package models

import "time"

// SourceType identifies which GitHub artifact a chunk came from.
type SourceType string

const (
	SourceCommit     SourceType = "commit"
	SourcePRTitle    SourceType = "pr_title"
	SourcePRBody     SourceType = "pr_description"
	SourcePRComment  SourceType = "pr_comment"
	SourceIssue      SourceType = "issue"
	SourceIssueComment SourceType = "issue_comment"
	SourceReadme     SourceType = "readme"
)

// RawEvent is what lands on the queue the moment a webhook/backfill job
// pulls something from GitHub. It hasn't been chunked or embedded yet.
type RawEvent struct {
	ID         string     `json:"id"`
	Repo       string     `json:"repo"` // "owner/name"
	Source     SourceType `json:"source"`
	ExternalID string     `json:"external_id"` // commit SHA, PR number, comment ID etc.
	Author     string     `json:"author"`
	Title      string     `json:"title,omitempty"`
	Body       string     `json:"body"`
	Diff       string     `json:"diff,omitempty"`
	URL        string     `json:"url"`
	CreatedAt  time.Time  `json:"created_at"`
	// LinkedIDs holds references discovered directly in the text,
	// e.g. "#123", "PR#45" - filled in during entity extraction.
	LinkedIDs []string `json:"linked_ids,omitempty"`
}

// Chunk is the unit that actually gets embedded and stored in Qdrant.
type Chunk struct {
	ID           string     `json:"id"`
	Repo         string     `json:"repo"`
	Source       SourceType `json:"source"`
	ExternalID   string     `json:"external_id"`
	Author       string     `json:"author"`
	Text         string     `json:"text"` // the cleaned text that gets embedded
	FilePaths    []string   `json:"file_paths,omitempty"`
	Symbols      []string   `json:"symbols,omitempty"` // function/struct names touched
	LinkedIDs    []string   `json:"linked_ids,omitempty"`
	URL          string     `json:"url"`
	CreatedAt    time.Time  `json:"created_at"`
}

// CorrelationEdge links two chunks that are believed to be about the
// same decision (shared symbol, shared issue reference, or high
// embedding similarity as a fallback).
type CorrelationEdge struct {
	FromChunkID string  `json:"from_chunk_id"`
	ToChunkID   string  `json:"to_chunk_id"`
	Reason      string  `json:"reason"` // "shared_symbol" | "explicit_reference" | "semantic_similarity"
	Weight      float64 `json:"weight"`
}

// Citation is a single piece of evidence attached to an answer.
type Citation struct {
	ChunkID   string     `json:"chunk_id"`
	Source    SourceType `json:"source"`
	Snippet   string     `json:"snippet"`
	URL       string     `json:"url"`
	Author    string     `json:"author"`
	CreatedAt time.Time  `json:"created_at"`
}

// ConfidenceLevel communicates how much evidence backs an answer.
type ConfidenceLevel string

const (
	ConfidenceHigh       ConfidenceLevel = "high"        // direct discussion found
	ConfidenceMedium     ConfidenceLevel = "medium"       // partial / indirect evidence
	ConfidenceLow        ConfidenceLevel = "low"          // inferred from diff only
	ConfidenceNone       ConfidenceLevel = "none"         // nothing found at all
)

// AnswerResult is what the /query endpoint returns to the frontend.
type AnswerResult struct {
	Question   string          `json:"question"`
	Answer     string          `json:"answer"`
	Confidence ConfidenceLevel `json:"confidence"`
	Citations  []Citation      `json:"citations"`
	Conflicts  []string        `json:"conflicts,omitempty"`
	GraphEdges []CorrelationEdge `json:"graph_edges,omitempty"`
}

// GapFlag represents a significant, undocumented change the "gap
// detector" surfaced proactively.
type GapFlag struct {
	ChunkID     string    `json:"chunk_id"`
	Repo        string    `json:"repo"`
	FilePaths   []string  `json:"file_paths"`
	Reason      string    `json:"reason"` // e.g. "large diff, no PR description, no comments"
	URL         string    `json:"url"`
	CreatedAt   time.Time `json:"created_at"`
}
