import React from 'react'
import {
  LineChart,
  Line,
  CartesianGrid,
  XAxis,
  YAxis,
  Tooltip,
  ResponsiveContainer,
  BarChart,
  Bar,
} from 'recharts'
import { useDashboardStore } from '../store/useDashboardStore'

const ChartPanel = React.memo(function ChartPanel() {
  const history = useDashboardStore((state) => state.history)

  return (
    <section style={{ display: 'grid', gap: 16, gridTemplateColumns: 'repeat(2, minmax(0, 1fr))' }}>
      <div style={{ background: '#0f172a', borderRadius: 12, padding: 16 }}>
        <div style={{ color: '#e2e8f0', marginBottom: 12, fontWeight: 600 }}>RPS over time</div>
        <ResponsiveContainer width="100%" height={280}>
          <LineChart data={history}>
            <CartesianGrid stroke="#1e293b" />
            <XAxis dataKey="time" stroke="#94a3b8" minTickGap={20} />
            <YAxis stroke="#94a3b8" />
            <Tooltip />
            <Line type="monotone" dataKey="rps" stroke="#38bdf8" strokeWidth={2} />
          </LineChart>
        </ResponsiveContainer>
      </div>

      <div style={{ background: '#0f172a', borderRadius: 12, padding: 16 }}>
        <div style={{ color: '#e2e8f0', marginBottom: 12, fontWeight: 600 }}>Success vs Failure</div>
        <ResponsiveContainer width="100%" height={280}>
          <BarChart data={history}>
            <CartesianGrid stroke="#1e293b" />
            <XAxis dataKey="time" stroke="#94a3b8" minTickGap={20} />
            <YAxis stroke="#94a3b8" />
            <Tooltip />
            <Bar dataKey="success" fill="#22c55e" radius={[3, 3, 0, 0]} />
            <Bar dataKey="failure" fill="#ef4444" radius={[3, 3, 0, 0]} />
          </BarChart>
        </ResponsiveContainer>
      </div>
    </section>
  )
})

export default ChartPanel
