package entity

import (
	"regexp"
	"strings"
)

// This package does lightweight, regex-based extraction rather than a
// full compiler-grade AST parse. That's a deliberate tradeoff: we only
// need "good enough" symbol names to correlate records across sources,
// not a semantically perfect understanding of the code.

var (
	filePathRe = regexp.MustCompile(`(?m)^---\s+(\S+)`)
	// Matches common Go/JS/Python-ish declarations: func Foo(, function foo(,
	// type Foo struct, class Foo, const Foo =, def foo(
	symbolRe = regexp.MustCompile(`(?m)(?:func\s+(\w+)|function\s+(\w+)|type\s+(\w+)\s+struct|class\s+(\w+)|def\s+(\w+)|const\s+(\w+)\s*=)`)
)

// ExtractFilePaths pulls the list of files touched by a diff.
func ExtractFilePaths(diff string) []string {
	if diff == "" {
		return nil
	}
	matches := filePathRe.FindAllStringSubmatch(diff, -1)
	seen := map[string]bool{}
	var paths []string
	for _, m := range matches {
		p := m[1]
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths
}

// ExtractSymbols pulls function/struct/class names that were added or
// modified in a diff. These become the "join key" that links a commit,
// a PR discussion mentioning the same symbol, and a later commit that
// touches it again - without needing embeddings to figure that out.
func ExtractSymbols(diff string) []string {
	if diff == "" {
		return nil
	}
	matches := symbolRe.FindAllStringSubmatch(diff, -1)
	seen := map[string]bool{}
	var symbols []string
	for _, m := range matches {
		for _, group := range m[1:] {
			if group != "" && !seen[group] {
				seen[group] = true
				symbols = append(symbols, group)
			}
		}
	}
	return symbols
}

// MentionsSymbol does a cheap substring/word-boundary check for whether
// a piece of free text (e.g. a Slack-style PR comment) references a
// known symbol name. Used during correlation of comments to code.
func MentionsSymbol(text string, symbol string) bool {
	if symbol == "" {
		return false
	}
	lower := strings.ToLower(text)
	return strings.Contains(lower, strings.ToLower(symbol))
}
