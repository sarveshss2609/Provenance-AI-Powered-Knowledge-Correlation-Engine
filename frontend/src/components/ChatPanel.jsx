import { useState, useRef, useEffect } from 'react'
import { queryRepo } from '../api'
import ConfidenceStamp from './ConfidenceStamp'
import CitationCard from './CitationCard'

export default function ChatPanel({ repo, onResult }) {
  const [question, setQuestion] = useState('')
  const [history, setHistory] = useState([]) // [{ question, result, loading, error }]
  const bottomRef = useRef(null)

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [history])

  async function ask(e) {
    e.preventDefault()
    if (!question.trim() || !repo) return

    const q = question.trim()
    setQuestion('')
    setHistory((h) => [...h, { question: q, result: null, loading: true, error: null }])

    try {
      const result = await queryRepo(repo, q)
      setHistory((h) => {
        const copy = [...h]
        copy[copy.length - 1] = { question: q, result, loading: false, error: null }
        return copy
      })
      onResult?.(result)
    } catch (err) {
      setHistory((h) => {
        const copy = [...h]
        copy[copy.length - 1] = { question: q, result: null, loading: false, error: err.message }
        return copy
      })
    }
  }

  return (
    <div className="flex flex-col h-full">
      <div className="flex-1 overflow-y-auto px-6 py-6 space-y-8">
        {history.length === 0 && (
          <div className="text-center mt-20">
            <p className="font-display text-2xl text-parchment/70 mb-2">
              Ask why a decision was made
            </p>
            <p className="text-sm text-muted max-w-md mx-auto">
              {repo
                ? `Try: "Why was JWT replaced with OAuth?" or "Why does this retry loop exist?"`
                : 'Index a repository on the left to get started.'}
            </p>
          </div>
        )}

        {history.map((turn, i) => (
          <div key={i} className="space-y-3">
            <div className="flex justify-end">
              <div className="bg-panel2 border border-hairline rounded-lg px-4 py-2 max-w-xl">
                <p className="text-sm text-parchment font-body">{turn.question}</p>
              </div>
            </div>

            {turn.loading && (
              <p className="text-sm text-muted font-mono animate-pulse">
                searching commit history, PR discussions…
              </p>
            )}

            {turn.error && (
              <p className="text-sm text-rust font-mono">Error: {turn.error}</p>
            )}

            {turn.result && (
              <div className="space-y-4">
                <div className="flex items-start gap-3">
                  <ConfidenceStamp level={turn.result.confidence} />
                </div>

                <p className="font-display text-base text-parchment leading-relaxed max-w-3xl">
                  {turn.result.answer}
                </p>

                {turn.result.conflicts?.length > 0 && (
                  <div className="border border-rust/50 bg-rust/10 rounded-md px-3 py-2">
                    {turn.result.conflicts.map((c, idx) => (
                      <p key={idx} className="text-xs text-rust font-mono">⚠ {c}</p>
                    ))}
                  </div>
                )}

                {turn.result.citations?.length > 0 && (
                  <div>
                    <p className="text-xs font-mono uppercase tracking-wide text-muted mb-2">
                      Evidence ({turn.result.citations.length})
                    </p>
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                      {turn.result.citations.map((c, idx) => (
                        <CitationCard key={c.chunk_id || idx} citation={c} index={idx} />
                      ))}
                    </div>
                  </div>
                )}
              </div>
            )}
          </div>
        ))}
        <div ref={bottomRef} />
      </div>

      <form onSubmit={ask} className="border-t border-hairline p-4 flex gap-2">
        <input
          className="flex-1 bg-panel border border-hairline rounded px-3 py-2 text-sm text-parchment placeholder:text-muted/60 focus:border-patina outline-none"
          placeholder={repo ? 'Why was...?' : 'Index a repo first'}
          value={question}
          onChange={(e) => setQuestion(e.target.value)}
          disabled={!repo}
        />
        <button
          type="submit"
          disabled={!repo || !question.trim()}
          className="px-4 py-2 bg-amber/90 hover:bg-amber text-ink text-sm font-medium rounded disabled:opacity-40 transition-colors"
        >
          Ask
        </button>
      </form>
    </div>
  )
}
