import { useState } from 'react'
import { fetchSymbolHistory } from '../api'

export default function SymbolHistoryPanel({ repo }) {
  const [symbol, setSymbol] = useState('')
  const [history, setHistory] = useState(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState(null)

  async function search(e) {
    e.preventDefault()
    if (!repo || !symbol.trim()) return
    setLoading(true)
    setError(null)
    try {
      const result = await fetchSymbolHistory(repo, symbol.trim())
      setHistory(result)
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="hairline-card p-4">
      <h2 className="font-display text-lg text-parchment mb-1">History of a symbol</h2>
      <p className="text-xs text-muted mb-3 leading-relaxed">
        Enter a function or struct name to see every commit and discussion that
        ever touched it, in order.
      </p>

      <form onSubmit={search} className="flex gap-2 mb-3">
        <input
          className="flex-1 bg-ink border border-hairline rounded px-2 py-1.5 text-sm font-mono text-parchment placeholder:text-muted/60 focus:border-patina outline-none"
          placeholder="e.g. RetryPolicy"
          value={symbol}
          onChange={(e) => setSymbol(e.target.value)}
          disabled={!repo}
        />
        <button
          type="submit"
          disabled={!repo || loading}
          className="px-3 py-1.5 bg-panel2 hover:bg-hairline text-parchment text-sm rounded disabled:opacity-40 transition-colors"
        >
          {loading ? '…' : 'Find'}
        </button>
      </form>

      {error && <p className="text-xs text-rust font-mono">{error}</p>}

      {history && history.length === 0 && (
        <p className="text-xs text-muted font-mono">No history found for that symbol.</p>
      )}

      {history && history.length > 0 && (
        <ol className="space-y-2 max-h-72 overflow-y-auto border-l border-hairline pl-3">
          {history.map((c) => (
            <li key={c.id} className="relative">
              <span className="absolute -left-[15px] top-1.5 w-2 h-2 rounded-full bg-patina" />
              <a href={c.url} target="_blank" rel="noopener noreferrer" className="block hover:text-patina transition-colors">
                <p className="text-[11px] font-mono text-muted">
                  {new Date(c.created_at).toLocaleDateString()} · {c.author}
                </p>
                <p className="text-xs text-parchment/90 line-clamp-2">{c.text}</p>
              </a>
            </li>
          ))}
        </ol>
      )}
    </div>
  )
}
