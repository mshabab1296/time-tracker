import { useRef, useState } from 'react'
import { api } from '../../api/client'
import type { ActiveTimer } from '../../types/domain'

export function useLogout({
  onLogout,
  onError,
  onTimerStopped,
}: {
  onLogout: () => void
  onError: (message: string) => void
  onTimerStopped?: () => void
}) {
  const [timer, setTimer] = useState<ActiveTimer | null>(null)
  const [busy, setBusy] = useState(false)
  const [promptError, setPromptError] = useState('')
  const inFlight = useRef(false)

  async function signOut() {
    const result = await api<unknown>('/auth/logout', { method: 'POST' })
    if (result.error && result.error.code !== 'UNAUTHENTICATED') {
      throw new Error(result.error.message)
    }
    onLogout()
  }

  function startRequest() {
    if (inFlight.current) return false
    inFlight.current = true
    setBusy(true)
    return true
  }

  function finishRequest() {
    inFlight.current = false
    setBusy(false)
  }

  async function logout() {
    if (timer || !startRequest()) return
    try {
      const result = await api<ActiveTimer | null>('/timer/active/self')
      if (result.error?.code === 'UNAUTHENTICATED') {
        onLogout()
      } else if (result.error) {
        onError(result.error.message)
      } else if (result.data) {
        setPromptError('')
        setTimer(result.data)
      } else {
        await signOut()
      }
    } catch {
      onError('Unable to sign out. Please try again.')
    } finally {
      finishRequest()
    }
  }

  async function confirmLogout(stop: boolean) {
    if (!timer || !startRequest()) return
    setPromptError('')
    try {
      if (stop) {
        try {
          const result = await api<unknown>('/timer/stop', {
            method: 'POST',
            body: JSON.stringify({ entryId: timer.id }),
          })
          if (result.error) {
            setPromptError(result.error.message)
            return
          }
          onTimerStopped?.()
        } catch {
          setPromptError('Unable to stop the timer. Please try again.')
          return
        }
      }
      await signOut()
      setTimer(null)
    } catch {
      setTimer(null)
      onError('Unable to sign out. Please try again.')
    } finally {
      finishRequest()
    }
  }

  function cancelLogout() {
    if (inFlight.current) return
    setTimer(null)
    setPromptError('')
  }

  return {
    logout,
    logoutTimer: timer,
    logoutBusy: busy,
    logoutError: promptError,
    confirmLogout,
    cancelLogout,
  }
}
