import React, { useCallback, useEffect, useMemo } from 'react'
import { useDashboardStore } from '../store/useDashboardStore'
import { connectToMetrics } from '../services/websocket'
import MetricCard from '../components/MetricCard'
import ChartPanel from '../components/ChartPanel'

function WarRoom() {
  const circuitState = useDashboardStore((state) => state.circuitState)
  const rps = useDashboardStore((state) => state.rps)
  const activeRequests = useDashboardStore((state) => state.activeRequests)
  const successCount = useDashboardStore((state) => state.successCount)
  const failureCount = useDashboardStore((state) => state.failureCount)
  const timeoutCount = useDashboardStore((state) => state.timeoutCount)
  const fallbackCount = useDashboardStore((state) => state.fallbackCount)
  const setMetrics = useDashboardStore((state) => state.setMetrics)

  const handlePayload = useCallback((payload) => {
    setMetrics(payload)
  }, [setMetrics])

  useEffect(() => {
    const controller = connectToMetrics(handlePayload)

    return () => {
      controller.close()
    }
  }, [handlePayload])

  const circuitColor = useMemo(() => {
    if (circuitState === 'OPEN') return '#f43f5e'
    if (circuitState === 'HALF_OPEN') return '#f59e0b'
    return '#10b981'
  }, [circuitState])

  const circuitClass = `status-indicator status-${circuitState.toLowerCase()}`

  return (
    <main className="dashboard-container">
      <header style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '2.5rem' }}>
        <div>
          <div style={{ color: 'var(--text-muted)', textTransform: 'uppercase', letterSpacing: '4px', fontSize: '0.75rem', fontWeight: 600, marginBottom: '0.25rem' }}>
            War Room
          </div>
          <h1 style={{ margin: 0, fontSize: '2.5rem', fontWeight: 800, letterSpacing: '-0.025em', background: 'linear-gradient(to right, #f8fafc, #94a3b8)', WebkitBackgroundClip: 'text', WebkitTextFillColor: 'transparent' }}>
            Project Sentinel
          </h1>
        </div>
        <div className={circuitClass}>
          <span className="orb"></span>
          <span>{circuitState}</span>
        </div>
      </header>

      <section style={{ display: 'grid', gap: '1.5rem', gridTemplateColumns: 'repeat(3, minmax(0, 1fr))', marginBottom: '1.5rem' }}>
        <MetricCard label="RPS" value={rps} accent="#38bdf8" />
        <MetricCard label="Active Requests" value={activeRequests} accent="#f59e0b" />
        <MetricCard label="Circuit State" value={circuitState} accent={circuitColor} />
      </section>

      <section style={{ display: 'grid', gap: '1.5rem', gridTemplateColumns: 'repeat(4, minmax(0, 1fr))', marginBottom: '2rem' }}>
        <MetricCard label="Success" value={successCount} accent="#10b981" />
        <MetricCard label="Failures" value={failureCount} accent="#f43f5e" />
        <MetricCard label="Timeouts" value={timeoutCount} accent="#f97316" />
        <MetricCard label="Fallbacks" value={fallbackCount} accent="#a78bfa" />
      </section>

      <ChartPanel />
    </main>
  )
}

export default WarRoom

