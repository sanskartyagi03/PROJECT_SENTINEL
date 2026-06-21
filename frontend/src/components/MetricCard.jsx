import React from 'react'

const MetricCard = React.memo(function MetricCard({ label, value, accent = '#60a5fa' }) {
  return (
    <section className="glass-card" style={{ minWidth: 180 }}>
      <div style={{ fontSize: '0.75rem', color: 'var(--text-muted)', textTransform: 'uppercase', letterSpacing: '0.1em', fontWeight: 600 }}>
        {label}
      </div>
      <div style={{ fontSize: '2.25rem', fontWeight: 800, color: accent, marginTop: '0.5rem', fontFamily: 'var(--font-display)', letterSpacing: '-0.02em' }}>
        {value}
      </div>
    </section>
  )
})


export default MetricCard
