import { Modal } from '../../components/ui/Modal'
import { ModalFooter } from '../../components/ui/ModalFooter'
import type { ActiveTimer } from '../../types/domain'

export function LogoutTimerDialog({
  timer,
  busy,
  error,
  onConfirm,
  onClose,
}: {
  timer: ActiveTimer
  busy: boolean
  error: string
  onConfirm: (stop: boolean) => void
  onClose: () => void
}) {
  return (
    <Modal titleId="logout-timer-title" onClose={onClose}>
      <header className="modal-header">
        <h2 id="logout-timer-title">
          {timer.status === 'PAUSED'
            ? 'You have a paused timer, do you want to stop it?'
            : 'You have a timer running, do you want to stop it?'}
        </h2>
      </header>
      <p className="muted">Select No to log out without stopping the timer.</p>
      {error && (
        <p className="notice notice-error" role="alert">
          {error}
        </p>
      )}
      <ModalFooter>
        <button
          type="button"
          className="secondary"
          disabled={busy}
          onClick={() => onConfirm(false)}
        >
          No
        </button>
        <button type="button" disabled={busy} onClick={() => onConfirm(true)}>
          Yes
        </button>
      </ModalFooter>
    </Modal>
  )
}
