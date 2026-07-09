import { useState } from 'react'
import { fetchGaps } from '../api'

export default function GapPanel({ repo }) {
  const [gaps, setGaps] = useState(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState(null)

  async function loadGaps() {
    if (!repo) return
    setLoading(true)
    setError(null)
    try {
      const result = await fetchGaps(repo)
      setGaps(result)
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="hairline-card p-4">
      <div className="flex items-center justify-between mb-2">
        <h2 className="font-display text-lg text-parchment">Undocumented decisions</h2>
        <button
          onClick={loadGaps}
          disabled={!repo || loading}
          className="text-xs font-mono text-patina hover:text-parchment disabled:opacity-40 transition-colors"
        >
          {loading ? 'scanning…' : 'scan'}
        </button>
      </div>
      <p className="text-xs text-muted mb-3 leading-relaxed">
        Flags significant code changes with no linked PR description or review
        discussion — knowledge at risk of being lost.
      </p>

      {error && <p className="text-xs text-rust font-mono">{error}</p>}

      {gaps && gaps.length === 0 && (
        <p className="text-xs text-patina font-mono">No undocumented gaps found. ✓</p>
      )}

      {gaps && gaps.length > 0 && (
        <ul className="space-y-2 max-h-64 overflow-y-auto">
          {gaps.map((g) => (
            <li key={g.chunk_id}>
              <a
                href={g.url}
                target="_blank"
                rel="noopener noreferrer"
                className="block bg-ink border border-rust/40 rounded px-2.5 py-2 hover:border-rust transition-colors"
              >
                <p className="text-xs font-mono text-rust mb-1">
                  {g.file_paths?.slice(0, 2).join(', ') || 'unknown files'}
                </p>
                <p className="text-[11px] text-muted leading-snug">{g.reason}</p>
              </a>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
