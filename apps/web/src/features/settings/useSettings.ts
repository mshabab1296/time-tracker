import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { api } from '../../api/client'
import type { Organization } from '../../types/domain'
import { useWorkspace } from '../dashboard/WorkspaceContext'

export function useSettings() {
  const navigate = useNavigate()
  const {
    organization,
    organizationID,
    isAdmin,
    loadOrganizations,
    selectOrganization,
    setMessage,
  } = useWorkspace()
  const [organizationName, setOrganizationName] = useState('')

  const [organizationTimezone, setOrganizationTimezone] = useState('')

  const [newOrganizationName, setNewOrganizationName] = useState('')

  async function saveOrganization(event: FormEvent) {
    event.preventDefault()
    const result = await api<Organization>(`/organizations/${organizationID}`, {
      method: 'PATCH',
      body: JSON.stringify({ name: organizationName, timezone: organizationTimezone }),
    })
    if (result.error) setMessage(result.error.message, 'error')
    else {
      await loadOrganizations()
      setMessage('Organization saved.')
    }
  }

  async function createOrganization(event: FormEvent) {
    event.preventDefault()
    const wasFirstOrganization = !organization
    const result = await api<Organization>('/organizations', {
      method: 'POST',
      body: JSON.stringify({
        name: newOrganizationName,
        timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      }),
    })
    if (result.error) setMessage(result.error.message, 'error')
    else {
      setNewOrganizationName('')
      await loadOrganizations()
      selectOrganization(result.data.id)
      setMessage('Organization created.')
      if (wasFirstOrganization) navigate('/tracker')
    }
  }
  useEffect(() => {
    if (organization) {
      setOrganizationName(organization.name)
      setOrganizationTimezone(organization.timezone)
    }
  }, [organization])
  return {
    isAdmin,
    saveOrganization,
    organizationName,
    setOrganizationName,
    organizationTimezone,
    setOrganizationTimezone,
    createOrganization,
    newOrganizationName,
    setNewOrganizationName,
  }
}
