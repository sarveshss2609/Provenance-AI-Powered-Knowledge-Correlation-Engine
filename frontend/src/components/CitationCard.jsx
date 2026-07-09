const SOURCE_LABELS = {
  commit: 'Commit',
  pr_title: 'PR Title',
  pr_description: 'Pull Request',
  pr_comment: 'Review Discussion',
  issue: 'Issue',
  issue_comment: 'Issue Comment',
  readme: 'Documentation',
}

export default function CitationCard({ citation, index }) {
  const label = SOURCE_LABELS[citation.source] || citation.source

  return (
    <a
      href={citation.url}
      target="_blank"
      rel="noopener noreferrer"
      className="hairline-card block p-3 hover:border-patina transition-colors group"
    >
      <div className="flex items-center justify-between mb-1.5">
        <span className="font-mono text-[11px] text-amber uppercase tracking-wide">
          Source {index + 1} · {label}
        </span>
        <span className="font-mono text-[11px] text-muted group-hover:text-patina transition-colors">
          {citation.author || 'unknown'}
        </span>
      </div>
      <p className="text-sm text-parchment/90 leading-relaxed line-clamp-3 font-body">
        {citation.snippet}
      </p>
    </a>
  )
}
