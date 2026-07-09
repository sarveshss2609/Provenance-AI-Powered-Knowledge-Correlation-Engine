const BASE_URL = import.meta.env.VITE_API_URL || 'http://localhost:8080'

/**
 * Triggers a one-shot backfill for a public repo and streams progress
 * via Server-Sent Events. onProgress/onDone/onError are callbacks.
 */
export function ingestRepo(owner, repo, maxItems, { onProgress, onDone, onError }) {
  const controller = new AbortController()

  fetch(`${BASE_URL}/api/ingest`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ owner, repo, max_items: maxItems }),
    signal: controller.signal,
  })
    .then(async (res) => {
      if (!res.body) throw new Error('Streaming not supported by this browser')
      const reader = res.body.getReader()
      const decoder = new TextDecoder()
      let buffer = ''

      while (true) {
        const { value, done } = await reader.read()
        if (done) break
        buffer += decoder.decode(value, { stream: true })

        const chunks = buffer.split('\n\n')
        buffer = chunks.pop() ?? ''

        for (const chunk of chunks) {
          const eventMatch = chunk.match(/^event: (.+)$/m)
          const dataMatch = chunk.match(/^data: (.+)$/m)
          if (!eventMatch || !dataMatch) continue

          const eventName = eventMatch[1]
          const data = JSON.parse(dataMatch[1])

          if (eventName === 'progress') onProgress?.(data)
          if (eventName === 'complete') onDone?.(data)
          if (eventName === 'error') onError?.(new Error(data.error))
        }
      }
    })
    .catch((err) => onError?.(err))

  return () => controller.abort()
}

export async function queryRepo(repo, question, topK = 6) {
  const res = await fetch(`${BASE_URL}/api/query`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ repo, question, top_k: topK }),
  })
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body.error || `Query failed with status ${res.status}`)
  }
  return res.json()
}

export async function fetchGaps(repo) {
  const res = await fetch(`${BASE_URL}/api/gaps?repo=${encodeURIComponent(repo)}`)
  if (!res.ok) throw new Error('Failed to fetch gaps')
  const data = await res.json()
  return data.gaps || []
}

export async function fetchSymbolHistory(repo, symbol) {
  const res = await fetch(
    `${BASE_URL}/api/symbol-history?repo=${encodeURIComponent(repo)}&symbol=${encodeURIComponent(symbol)}`,
  )
  if (!res.ok) throw new Error('Failed to fetch symbol history')
  const data = await res.json()
  return data.history || []
}
