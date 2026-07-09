import { useState } from 'react'
import IngestPanel from './components/IngestPanel'
import ChatPanel from './components/ChatPanel'
import GapPanel from './components/GapPanel'
import EvidenceGraph from './components/EvidenceGraph'
import SymbolHistoryPanel from './components/SymbolHistoryPanel'

export default function App() {
  const [repo, setRepo] = useState('')
  const [latestResult, setLatestResult] = useState(null)

  return (
    <div className="h-screen flex flex-col">
      <header className="border-b border-hairline px-6 py-4 flex items-baseline gap-3">
        <h1 className="font-display text-2xl text-parchment">Provenance</h1>
        <p className="text-xs text-muted font-mono">
          why engineering decisions were made, with citations
        </p>
      </header>

      <div className="flex-1 grid grid-cols-[300px_1fr_300px] overflow-hidden">
        <aside className="border-r border-hairline p-4 space-y-4 overflow-y-auto">
          <IngestPanel repo={repo} setRepo={setRepo} onIngested={() => setLatestResult(null)} />
          <GapPanel repo={repo} />
        </aside>

        <main className="overflow-hidden">
          <ChatPanel repo={repo} onResult={setLatestResult} />
        </main>

        <aside className="border-l border-hairline p-4 space-y-4 overflow-y-auto">
          <EvidenceGraph
            citations={latestResult?.citations}
            edges={latestResult?.graph_edges}
          />
          <SymbolHistoryPanel repo={repo} />
        </aside>
      </div>
    </div>
  )
}
