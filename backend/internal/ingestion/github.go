package ingestion

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"knowledge-platform/internal/models"
)

// GitHubIngestor pulls history out of a public repo using GitHub's plain
// REST API over net/http. No SDK dependency - this keeps the module's
// dependency tree small and every request/response shape explicit and
// easy to reason about. With no token you get 60 req/hr (fine for a
// small demo repo); with a personal access token (still free, just
// generate one in GitHub Settings > Developer Settings) you get 5000
// req/hr.
type GitHubIngestor struct {
	token  string
	client *http.Client
}

func NewGitHubIngestor(token string) *GitHubIngestor {
	return &GitHubIngestor{
		token:  token,
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

func (g *GitHubIngestor) do(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return fmt.Errorf("request to %s failed: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("GitHub API rate limit likely hit (403) - set GITHUB_TOKEN in .env to raise the limit from 60/hr to 5000/hr, still free")
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub API returned status %d for %s", resp.StatusCode, url)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// --- Raw GitHub API response shapes (only the fields we actually use) ---

type ghCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Name string    `json:"name"`
			Date time.Time `json:"date"`
		} `json:"author"`
	} `json:"commit"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	HTMLURL string `json:"html_url"`
}

type ghCommitDetail struct {
	Files []struct {
		Filename string `json:"filename"`
		Patch    string `json:"patch"`
	} `json:"files"`
}

type ghPullRequest struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	HTMLURL   string    `json:"html_url"`
	CreatedAt time.Time `json:"created_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

type ghComment struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	HTMLURL   string    `json:"html_url"`
	CreatedAt time.Time `json:"created_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

type ghIssue struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	CreatedAt   time.Time `json:"created_at"`
	User        struct {
		Login string `json:"login"`
	} `json:"user"`
	PullRequest *struct{} `json:"pull_request,omitempty"` // present only if this "issue" is actually a PR
}

// FetchAll performs a one-shot backfill: commits, PRs (with review +
// conversation comments), and standalone issues. This is what you run
// once against a chosen demo repo instead of relying on live webhooks,
// since webhooks need a public server URL to receive events.
func (g *GitHubIngestor) FetchAll(ctx context.Context, owner, repo string, maxItems int) ([]models.RawEvent, error) {
	var events []models.RawEvent

	commitEvents, err := g.fetchCommits(ctx, owner, repo, maxItems)
	if err != nil {
		return nil, fmt.Errorf("fetch commits: %w", err)
	}
	events = append(events, commitEvents...)

	prEvents, err := g.fetchPullRequests(ctx, owner, repo, maxItems)
	if err != nil {
		return nil, fmt.Errorf("fetch PRs: %w", err)
	}
	events = append(events, prEvents...)

	issueEvents, err := g.fetchIssues(ctx, owner, repo, maxItems)
	if err != nil {
		return nil, fmt.Errorf("fetch issues: %w", err)
	}
	events = append(events, issueEvents...)

	return events, nil
}

func (g *GitHubIngestor) fetchCommits(ctx context.Context, owner, repo string, max int) ([]models.RawEvent, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/commits?per_page=%d", owner, repo, clampPerPage(max))
	var commits []ghCommit
	if err := g.do(ctx, url, &commits); err != nil {
		return nil, err
	}

	var events []models.RawEvent
	for _, c := range commits {
		var detail ghCommitDetail
		diff := ""
		var paths []string
		detailURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/commits/%s", owner, repo, c.SHA)
		if err := g.do(ctx, detailURL, &detail); err == nil {
			for _, f := range detail.Files {
				paths = append(paths, f.Filename)
				diff += fmt.Sprintf("--- %s\n%s\n", f.Filename, f.Patch)
			}
		}

		author := c.Author.Login
		if author == "" {
			author = c.Commit.Author.Name
		}

		events = append(events, models.RawEvent{
			ID:         uuid.NewString(),
			Repo:       owner + "/" + repo,
			Source:     models.SourceCommit,
			ExternalID: c.SHA,
			Author:     author,
			Body:       c.Commit.Message,
			Diff:       diff,
			URL:        c.HTMLURL,
			CreatedAt:  c.Commit.Author.Date,
			LinkedIDs:  extractIssueRefs(c.Commit.Message),
		})
		_ = paths // available on the chunk struct too if needed later
	}
	return events, nil
}

func (g *GitHubIngestor) fetchPullRequests(ctx context.Context, owner, repo string, max int) ([]models.RawEvent, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/pulls?state=all&per_page=%d", owner, repo, clampPerPage(max))
	var prs []ghPullRequest
	if err := g.do(ctx, url, &prs); err != nil {
		return nil, err
	}

	var events []models.RawEvent
	for _, pr := range prs {
		events = append(events, models.RawEvent{
			ID:         uuid.NewString(),
			Repo:       owner + "/" + repo,
			Source:     models.SourcePRBody,
			ExternalID: fmt.Sprintf("pr-%d", pr.Number),
			Author:     pr.User.Login,
			Title:      pr.Title,
			Body:       pr.Body,
			URL:        pr.HTMLURL,
			CreatedAt:  pr.CreatedAt,
			LinkedIDs:  extractIssueRefs(pr.Title + " " + pr.Body),
		})

		// Inline code review comments - usually the highest-signal
		// source for "why", since this is where disagreement and
		// justification actually happens.
		reviewURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/pulls/%d/comments", owner, repo, pr.Number)
		var reviewComments []ghComment
		if err := g.do(ctx, reviewURL, &reviewComments); err == nil {
			for _, cm := range reviewComments {
				events = append(events, models.RawEvent{
					ID:         uuid.NewString(),
					Repo:       owner + "/" + repo,
					Source:     models.SourcePRComment,
					ExternalID: fmt.Sprintf("pr-%d-review-%d", pr.Number, cm.ID),
					Author:     cm.User.Login,
					Body:       cm.Body,
					URL:        cm.HTMLURL,
					CreatedAt:  cm.CreatedAt,
					LinkedIDs:  append([]string{fmt.Sprintf("#%d", pr.Number)}, extractIssueRefs(cm.Body)...),
				})
			}
		}

		// General PR conversation (GitHub stores these as "issue comments").
		convURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/issues/%d/comments", owner, repo, pr.Number)
		var convComments []ghComment
		if err := g.do(ctx, convURL, &convComments); err == nil {
			for _, cm := range convComments {
				events = append(events, models.RawEvent{
					ID:         uuid.NewString(),
					Repo:       owner + "/" + repo,
					Source:     models.SourcePRComment,
					ExternalID: fmt.Sprintf("pr-%d-conv-%d", pr.Number, cm.ID),
					Author:     cm.User.Login,
					Body:       cm.Body,
					URL:        cm.HTMLURL,
					CreatedAt:  cm.CreatedAt,
					LinkedIDs:  append([]string{fmt.Sprintf("#%d", pr.Number)}, extractIssueRefs(cm.Body)...),
				})
			}
		}
	}
	return events, nil
}

func (g *GitHubIngestor) fetchIssues(ctx context.Context, owner, repo string, max int) ([]models.RawEvent, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/issues?state=all&per_page=%d", owner, repo, clampPerPage(max))
	var issues []ghIssue
	if err := g.do(ctx, url, &issues); err != nil {
		return nil, err
	}

	var events []models.RawEvent
	for _, is := range issues {
		if is.PullRequest != nil {
			continue // already handled in fetchPullRequests
		}
		events = append(events, models.RawEvent{
			ID:         uuid.NewString(),
			Repo:       owner + "/" + repo,
			Source:     models.SourceIssue,
			ExternalID: fmt.Sprintf("issue-%d", is.Number),
			Author:     is.User.Login,
			Title:      is.Title,
			Body:       is.Body,
			URL:        is.HTMLURL,
			CreatedAt:  is.CreatedAt,
		})
	}
	return events, nil
}

// extractIssueRefs pulls out "#123" style references so commits/PRs/
// comments can be correlated even without embeddings.
func extractIssueRefs(text string) []string {
	var refs []string
	words := strings.Fields(text)
	for _, w := range words {
		w = strings.Trim(w, ".,;:()[]")
		if strings.HasPrefix(w, "#") && len(w) > 1 {
			numPart := w[1:]
			isNum := true
			for _, r := range numPart {
				if r < '0' || r > '9' {
					isNum = false
					break
				}
			}
			if isNum {
				refs = append(refs, w)
			}
		}
	}
	return refs
}

func clampPerPage(n int) int {
	if n <= 0 {
		return 30
	}
	if n > 100 {
		return 100
	}
	return n
}
