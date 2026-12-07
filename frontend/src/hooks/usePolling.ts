import { useEffect, useRef } from 'react'

// Вызывает callback каждые intervalMs, пока вкладка видима, и сразу при возврате на вкладку.
export const usePolling = (callback: () => void | Promise<void>, intervalMs = 15000, enabled = true) => {
  const saved = useRef(callback)
  saved.current = callback

  useEffect(() => {
    if (!enabled) return
    const tick = () => {
      if (document.visibilityState === 'visible') void saved.current()
    }
    const timer = setInterval(tick, intervalMs)
    document.addEventListener('visibilitychange', tick)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', tick)
    }
  }, [intervalMs, enabled])
}