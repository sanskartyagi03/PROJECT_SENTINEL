import { create } from 'zustand'

const initialState = {
  circuitState: 'CLOSED',
  rps: 0,
  activeRequests: 0,
  successCount: 0,
  failureCount: 0,
  timeoutCount: 0,
  fallbackCount: 0,
  history: [],
}

export const useDashboardStore = create((set) => ({
  ...initialState,
  setMetrics: (metrics) =>
    set((state) => {
      const timestamp = new Date().toLocaleTimeString('en-US', {
        hour12: false,
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
      })

      const lastEntry = state.history[state.history.length - 1]
      let nextHistory = state.history

      if (!lastEntry || lastEntry.time !== timestamp) {
        const entry = {
          time: timestamp,
          rps: metrics.rps ?? 0,
          success: metrics.successCount ?? 0,
          failure: metrics.failureCount ?? 0,
          active: metrics.activeRequests ?? 0,
        }
        nextHistory = state.history.length >= 60
          ? [...state.history.slice(1), entry]
          : [...state.history, entry]
      }

      return {
        ...state,
        ...metrics,
        history: nextHistory,
      }
    }),
  reset: () => set(initialState),
}))

