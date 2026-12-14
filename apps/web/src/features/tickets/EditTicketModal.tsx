import type { FormEvent } from 'react'
import { Modal } from '../../components/ui/Modal'
import { ModalFooter } from '../../components/ui/ModalFooter'
import { ModalHeader } from '../../components/ui/ModalHeader'

export function EditTicketModal({
  reference,
  title,
  onReferenceChange,
  onTitleChange,
  onClose,
  onSubmit,
  busy,
}: {
  reference: string
  title: string
  onReferenceChange: (value: string) => void
  onTitleChange: (value: string) => void
  onClose: () => void
  onSubmit: (event: FormEvent) => void
  busy: boolean
}) {
  return (
    <Modal titleId="edit-ticket-title" onClose={onClose}>
      <ModalHeader
        id="edit-ticket-title"
        title="Edit ticket"
        subtitle="Update the ticket reference or title."
        onClose={onClose}
      />
      <form className="stack" onSubmit={onSubmit}>
        <label>
          Reference
          <input
            autoFocus
            value={reference}
            onChange={(event) => onReferenceChange(event.target.value)}
            maxLength={100}
            required
          />
        </label>
        <label>
          Title
          <input
            value={title}
            onChange={(event) => onTitleChange(event.target.value)}
            maxLength={200}
            required
          />
        </label>
        <ModalFooter>
          <button type="button" className="secondary" onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button
            type="submit"
            disabled={busy || !reference.trim() || !title.trim()}
            aria-busy={busy}
          >
            Save changes
          </button>
        </ModalFooter>
      </form>
    </Modal>
  )
}
