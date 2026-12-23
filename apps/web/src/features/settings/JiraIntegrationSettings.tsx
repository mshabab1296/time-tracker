import { useEffect, useState, type FormEvent } from 'react'
import { api } from '../../api/client'
import { Modal } from '../../components/ui/Modal'
import { ModalFooter } from '../../components/ui/ModalFooter'
import { ModalHeader } from '../../components/ui/ModalHeader'
import { useWorkspace } from '../dashboard/WorkspaceContext'

type Connection = { id: string; organizationId: string; siteUrl: string; webhookSecret: string }

function webhookOrigin() {
  const configured = import.meta.env.VITE_PUBLIC_API_ORIGIN
  if (!configured) return window.location.origin

  try {
    const url = new URL(configured)
    return url.protocol === 'https:' ? url.origin : window.location.origin
  } catch {
    return window.location.origin
  }
}

export function JiraIntegrationSettings() {
  const { organizationID, setMessage } = useWorkspace()
  const [connection, setConnection] = useState<Connection | null>(null)
  const [siteUrl, setSiteUrl] = useState('')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [confirmDisconnect, setConfirmDisconnect] = useState(false)

  useEffect(() => {
    let active = true
    setConnection(null)
    setLoading(true)
    api<Connection | null>(`/organizations/${organizationID}/jira-connection`)
      .then((result) => {
        if (!active) return
        if (result.error) setMessage(result.error.message, 'error')
        else setConnection(result.data)
      })
      .catch(() => {
        if (active) setMessage('Unable to load Jira connection.', 'error')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [organizationID, setMessage])

  async function connect(event: FormEvent) {
    event.preventDefault()
    let origin: string
    try {
      origin = new URL(siteUrl.trim()).origin
    } catch {
      setMessage('Enter a valid Jira Cloud URL.', 'error')
      return
    }
    setBusy(true)
    try {
      const result = await api<Connection>(`/organizations/${organizationID}/jira-connection`, {
        method: 'POST',
        body: JSON.stringify({ siteUrl: origin }),
      })
      if (result.error) setMessage(result.error.message, 'error')
      else {
        setConnection(result.data)
        setMessage('Jira connection created.')
      }
    } catch {
      setMessage('Unable to connect Jira.', 'error')
    } finally {
      setBusy(false)
    }
  }

  async function disconnect() {
    setBusy(true)
    try {
      const result = await api<{ disconnected: boolean }>(
        `/organizations/${organizationID}/jira-connection`,
        { method: 'DELETE' },
      )
      if (result.error) setMessage(result.error.message, 'error')
      else {
        setConnection(null)
        setSiteUrl('')
        setConfirmDisconnect(false)
        setMessage('Jira disconnected. Existing tickets remain.')
      }
    } catch {
      setMessage('Unable to disconnect Jira.', 'error')
    } finally {
      setBusy(false)
    }
  }

  async function copyValue(label: string, value: string) {
    try {
      await navigator.clipboard.writeText(value)
      setMessage(`${label} copied.`)
    } catch {
      setMessage(
        `Unable to copy ${label.toLowerCase()}. Select the field and copy it manually.`,
        'error',
      )
    }
  }

  const webhookPath = connection && `/api/v1/integrations/jira/webhooks/${connection.id}`
  const origin = webhookOrigin()
  const webhookURL = webhookPath ? `${origin}${webhookPath}` : ''
  return (
    <section className="card jira-settings">
      <h2>Jira Cloud integration</h2>
      <p className="muted">
        New Jira issues become tickets in this organization. Existing issues and later edits are not
        imported.
      </p>
      {loading ? (
        <p className="muted">Loading connection…</p>
      ) : connection ? (
        <div className="stack">
          <p>
            Connected to <strong>{connection.siteUrl}</strong>
          </p>
          <p className="muted">
            In Jira, open Settings → System → Webhooks. Add a webhook for{' '}
            <strong>Issue Created</strong>, include the issue body, and set this URL and secret. The
            webhook requires a publicly reachable HTTPS address.
          </p>
          {origin === window.location.origin && window.location.protocol !== 'https:' && (
            <p className="muted">
              This URL uses the current local address. Replace its origin with your public HTTPS API
              address when configuring Jira.
            </p>
          )}
          <div className="jira-copy-control">
            <label htmlFor="jira-webhook-url">Webhook URL</label>
            <div className="jira-copy-field">
              <input
                id="jira-webhook-url"
                readOnly
                value={webhookURL}
                onFocus={(event) => event.target.select()}
              />
              <button
                type="button"
                className="secondary"
                onClick={() => void copyValue('Webhook URL', webhookURL)}
              >
                Copy
              </button>
            </div>
          </div>
          <div className="jira-copy-control">
            <label htmlFor="jira-webhook-secret">Webhook secret</label>
            <div className="jira-copy-field">
              <input
                id="jira-webhook-secret"
                readOnly
                value={connection.webhookSecret}
                onFocus={(event) => event.target.select()}
              />
              <button
                type="button"
                className="secondary"
                onClick={() => void copyValue('Webhook secret', connection.webhookSecret)}
              >
                Copy
              </button>
            </div>
          </div>
          <button type="button" className="secondary" onClick={() => setConfirmDisconnect(true)}>
            Disconnect Jira
          </button>
        </div>
      ) : (
        <form className="stack" onSubmit={(event) => void connect(event)}>
          <label>
            Jira site URL
            <input
              type="url"
              value={siteUrl}
              onChange={(event) => setSiteUrl(event.target.value)}
              placeholder="https://your-company.atlassian.net"
              required
            />
          </label>
          <button type="submit" disabled={busy || !siteUrl.trim()} aria-busy={busy}>
            Connect Jira
          </button>
        </form>
      )}
      {confirmDisconnect && (
        <Modal
          titleId="disconnect-jira-title"
          onClose={() => {
            if (!busy) setConfirmDisconnect(false)
          }}
        >
          <ModalHeader
            id="disconnect-jira-title"
            title="Disconnect Jira?"
            subtitle="New Jira issues will stop importing. Existing tickets and time entries remain."
            onClose={() => {
              if (!busy) setConfirmDisconnect(false)
            }}
          />
          <ModalFooter>
            <button
              type="button"
              className="secondary"
              onClick={() => setConfirmDisconnect(false)}
              disabled={busy}
            >
              Cancel
            </button>
            <button
              type="button"
              onClick={() => void disconnect()}
              disabled={busy}
              aria-busy={busy}
            >
              Disconnect
            </button>
          </ModalFooter>
        </Modal>
      )}
    </section>
  )
}
