import { useState } from 'react'
import { ingestRepo } from '../api'

export default function IngestPanel({ repo, setRepo, onIngested }) {
  const [owner, setOwner] = useState('')
  const [repoName, setRepoName] = useState('')
  const [status, setStatus] = useState(null) // { stage, done, total } | 'complete' | error string
  const [running, setRunning] = useState(false)

  function startIngest(e) {
    e.preventDefault()
    if (!owner.trim() || !repoName.trim()) return

    setRunning(true)
    setStatus({ stage: 'starting', done: 0, total: 1 })

    ingestRepo(owner.trim(), repoName.trim(), 60, {
      onProgress: (p) => setStatus(p),
      onDone: () => {
        setRunning(false)
        setStatus('complete')
        const fullRepo = `${owner.trim()}/${repoName.trim()}`
        setRepo(fullRepo)
        onIngested?.(fullRepo)
      },
      onError: (err) => {
        setRunning(false)
        setStatus(`error: ${err.message}`)
      },
    })
  }

  const pct =
    status && typeof status === 'object' && status.total > 0
      ? Math.round((status.done / status.total) * 100)
      : 0

  return (
    <div className="hairline-card p-4">
      <h2 className="font-display text-lg text-parchment mb-1">Index a repository</h2>
      <p className="text-xs text-muted mb-3 leading-relaxed">
        Pulls commits, PR discussions, and issues from a public GitHub repo, then
        embeds them for search. Uses ~60 req to GitHub's free API.
      </p>

      <form onSubmit={startIngest} className="flex flex-col gap-2 mb-3">
        <input
          className="bg-ink border border-hairline rounded px-2 py-1.5 text-sm font-mono text-parchment placeholder:text-muted/60 focus:border-patina outline-none"
          placeholder="owner (e.g. gin-gonic)"
          value={owner}
          onChange={(e) => setOwner(e.target.value)}
          disabled={running}
        />
        <input
          className="bg-ink border border-hairline rounded px-2 py-1.5 text-sm font-mono text-parchment placeholder:text-muted/60 focus:border-patina outline-none"
          placeholder="repo (e.g. gin)"
          value={repoName}
          onChange={(e) => setRepoName(e.target.value)}
          disabled={running}
        />
        <button
          type="submit"
          disabled={running}
          className="px-3 py-1.5 bg-patina/90 hover:bg-patina text-ink text-sm font-medium rounded disabled:opacity-50 transition-colors whitespace-nowrap"
        >
          {running ? 'Indexing…' : 'Index'}
        </button>
      </form>

      {status && typeof status === 'object' && (
        <div>
          <div className="flex justify-between text-xs font-mono text-muted mb-1">
            <span>{status.stage}</span>
            <span>{status.done}/{status.total}</span>
          </div>
          <div className="h-1.5 bg-ink rounded-full overflow-hidden">
            <div
              className="h-full bg-patina transition-all duration-300"
              style={{ width: `${pct}%` }}
            />
          </div>
        </div>
      )}
      {status === 'complete' && (
        <p className="text-xs text-patina font-mono">✓ Indexed {owner}/{repoName}</p>
      )}
      {typeof status === 'string' && status.startsWith('error') && (
        <p className="text-xs text-rust font-mono">{status}</p>
      )}

      {repo && (
        <p className="text-xs text-muted mt-3 pt-3 border-t border-hairline font-mono">
          Currently querying: <span className="text-parchment">{repo}</span>
        </p>
      )}
    </div>
  )
}
