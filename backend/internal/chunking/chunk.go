package chunking

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"knowledge-platform/internal/entity"
	"knowledge-platform/internal/models"
)

const maxEmbeddingChars = 6000

// FromRawEvent converts one ingested GitHub item into a Chunk ready for
// embedding. This is custom logic (not a generic text splitter) because
// each source type needs different treatment:
//   - commits: message + condensed diff summary
//   - PR bodies: title + description together (this is usually the
//     stated "why", when the author bothered to write one)
//   - comments: the raw discussion text, which is often where the
//     *real* reasoning lives even when the PR description is empty
func FromRawEvent(e models.RawEvent) models.Chunk {
	text := buildText(e)
	symbols := entity.ExtractSymbols(e.Diff)
	paths := entity.ExtractFilePaths(e.Diff)

	return models.Chunk{
		ID:         uuid.NewString(),
		Repo:       e.Repo,
		Source:     e.Source,
		ExternalID: e.ExternalID,
		Author:     e.Author,
		Text:       text,
		FilePaths:  paths,
		Symbols:    symbols,
		LinkedIDs:  e.LinkedIDs,
		URL:        e.URL,
		CreatedAt:  e.CreatedAt,
	}
}

func buildText(e models.RawEvent) string {
	var b strings.Builder

	switch e.Source {
	case models.SourceCommit:
		b.WriteString("Commit message: ")
		b.WriteString(truncate(e.Body, 2000))
		if e.Diff != "" {
			b.WriteString("\n\nFiles changed:\n")
			b.WriteString(truncate(e.Diff, 2000)) // keep chunk size sane
		}
	case models.SourcePRBody:
		b.WriteString("Pull request title: ")
		b.WriteString(e.Title)
		if e.Body != "" {
			b.WriteString("\nDescription: ")
			b.WriteString(truncate(e.Body, 4000))
		}
	case models.SourcePRComment:
		b.WriteString("Review discussion: ")
		b.WriteString(truncate(e.Body, 4000))
	case models.SourceIssue:
		b.WriteString("Issue: ")
		b.WriteString(e.Title)
		b.WriteString("\n")
		b.WriteString(truncate(e.Body, 4000))
	default:
		b.WriteString(truncate(e.Body, 4000))
	}

	return truncate(b.String(), maxEmbeddingChars)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + fmt.Sprintf("\n... [truncated, %d more chars]", len(s)-cut)
}
