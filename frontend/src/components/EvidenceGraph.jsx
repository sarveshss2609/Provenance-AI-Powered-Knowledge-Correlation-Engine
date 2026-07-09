const SOURCE_COLORS = {
  commit: '#6B8F71',
  pr_description: '#C98A3E',
  pr_comment: '#C98A3E',
  issue: '#8A8275',
}

export default function EvidenceGraph({ citations, edges }) {
  if (!citations || citations.length === 0) {
    return (
      <div className="hairline-card p-4">
        <h2 className="font-display text-lg text-parchment mb-1">Evidence graph</h2>
        <p className="text-xs text-muted">Ask a question to see how sources connect.</p>
      </div>
    )
  }

  const width = 280
  const height = 220
  const cx = width / 2
  const cy = height / 2
  const radius = 85

  const positions = citations.map((c, i) => {
    const angle = (i / citations.length) * Math.PI * 2 - Math.PI / 2
    return {
      id: c.chunk_id,
      x: cx + radius * Math.cos(angle),
      y: cy + radius * Math.sin(angle),
      color: SOURCE_COLORS[c.source] || '#8A8275',
      source: c.source,
    }
  })

  const posById = Object.fromEntries(positions.map((p) => [p.id, p]))

  return (
    <div className="hairline-card p-4">
      <h2 className="font-display text-lg text-parchment mb-1">Evidence graph</h2>
      <p className="text-xs text-muted mb-3">
        How the retrieved sources connect — shared symbols and references.
      </p>
      <svg viewBox={`0 0 ${width} ${height}`} className="w-full">
        {edges?.map((e, i) => {
          const from = posById[e.from_chunk_id]
          const to = posById[e.to_chunk_id]
          if (!from || !to) return null
          return (
            <line
              key={i}
              x1={from.x}
              y1={from.y}
              x2={to.x}
              y2={to.y}
              stroke="#3A342C"
              strokeWidth="1.5"
            />
          )
        })}
        {positions.map((p, i) => (
          <g key={p.id}>
            <circle cx={p.x} cy={p.y} r="7" fill={p.color} opacity="0.85" />
            <text
              x={p.x}
              y={p.y - 12}
              textAnchor="middle"
              fontSize="9"
              fontFamily="IBM Plex Mono, monospace"
              fill="#8A8275"
            >
              {i + 1}
            </text>
          </g>
        ))}
      </svg>
    </div>
  )
}
