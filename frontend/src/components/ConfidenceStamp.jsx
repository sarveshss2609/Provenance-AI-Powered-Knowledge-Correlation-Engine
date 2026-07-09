const STAMP_STYLES = {
  high: { label: 'Verified', color: '#6B8F71' },
  medium: { label: 'Partial evidence', color: '#C98A3E' },
  low: { label: 'Inferred only', color: '#A6553A' },
  none: { label: 'No evidence found', color: '#8A8275' },
}

export default function ConfidenceStamp({ level }) {
  const style = STAMP_STYLES[level] || STAMP_STYLES.none
  return (
    <span className="stamp" style={{ color: style.color }}>
      {style.label}
    </span>
  )
}
