import { useEffect, useState, type FormEvent } from 'react'
import { api } from '../../api/client'
import { SingleSelect } from '../../components/ui/SingleSelect'
import type { User } from '../../types/domain'
import { useWorkspace } from '../dashboard/WorkspaceContext'
import { timezoneOptions } from '../settings/timezoneOptions'

export function ProfilePage() {
  const { user, setUser, setMessage, loadResources } = useWorkspace()
  const [name, setName] = useState(user.name)
  const [timezone, setTimezone] = useState(user.timezone)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    setName(user.name)
    setTimezone(user.timezone)
  }, [user.name, user.timezone])

  async function saveProfile(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const trimmedName = name.trim()
    if (!trimmedName || saving) return
    setSaving(true)
    try {
      const result = await api<User>('/profile', {
        method: 'PATCH',
        body: JSON.stringify({ name: trimmedName, timezone }),
      })
      if (result.error) setMessage(result.error.message, 'error')
      else {
        setUser(result.data)
        setMessage('Profile saved.')
        // The member list also shows this name.
        void loadResources().catch(() => {})
      }
    } catch {
      setMessage('Unable to save your profile. Please try again.', 'error')
    } finally {
      setSaving(false)
    }
  }

  return (
    <section className="card profile-card">
      <h2>Your profile</h2>
      <form className="stack" onSubmit={(event) => void saveProfile(event)}>
        <label>
          Name
          <input
            autoComplete="name"
            value={name}
            maxLength={100}
            required
            onChange={(event) => setName(event.target.value)}
          />
        </label>
        <label>
          Email
          <input type="email" value={user.email} readOnly />
        </label>
        <label>
          Timezone
          <SingleSelect
            label="Profile timezone"
            value={timezone}
            options={timezoneOptions(timezone)}
            onValueChange={setTimezone}
            required
          />
        </label>
        <button
          disabled={
            saving || !name.trim() || (name.trim() === user.name && timezone === user.timezone)
          }
          aria-busy={saving}
        >
          {saving ? 'Saving…' : 'Save profile'}
        </button>
      </form>
    </section>
  )
}
