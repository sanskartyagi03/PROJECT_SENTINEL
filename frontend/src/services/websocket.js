const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080'

function toWebSocketURL(url) {
  return url.replace(/^http/, 'ws')
}

export function connectToMetrics(onMessage) {
  let retryCount = 0
  let socket = null
  let isClosed = false
  let timeoutId = null

  const connect = () => {
    if (isClosed) return

    socket = new WebSocket(`${toWebSocketURL(API_BASE_URL)}/ws`)

    socket.onopen = () => {
      retryCount = 0
    }

    socket.onmessage = (event) => {
      if (isClosed) return
      try {
        const payload = JSON.parse(event.data)
        onMessage(payload)
      } catch (error) {
        console.error('Failed to parse websocket payload:', error)
      }
    }

    socket.onerror = () => {
      console.warn('WebSocket connection error; retrying automatically...')
    }

    socket.onclose = () => {
      if (isClosed) return
      const delay = Math.min(1000 * 2 ** retryCount, 5000)
      retryCount += 1
      timeoutId = setTimeout(connect, delay)
    }
  }

  connect()

  return {
    close: () => {
      isClosed = true
      if (timeoutId) {
        clearTimeout(timeoutId)
      }
      if (socket) {
        socket.close()
      }
    }
  }
}

