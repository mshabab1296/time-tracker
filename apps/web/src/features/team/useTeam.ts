import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { api } from '../../api/client'
import type { Invitation, Member, SentInvitation } from '../../types/domain'
import { useWorkspace } from '../dashboard/WorkspaceContext'

export function useTeam() {
  const navigate = useNavigate()
  const {
    organizationID,
    isAdmin,
    members,
    incoming,
    sent,
    loadResources,
    loadIncoming,
    loadOrganizations,
    selectOrganization,
    setMessage,
  } = useWorkspace()
  const [inviteEmail, setInviteEmail] = useState('')
  const [changingRoleMemberID, setChangingRoleMemberID] = useState('')

  async function invite(event: FormEvent) {
    event.preventDefault()
    const result = await api<unknown>(`/organizations/${organizationID}/invitations`, {
      method: 'POST',
      body: JSON.stringify({ email: inviteEmail }),
    })
    if (result.error) setMessage(result.error.message, 'error')
    else {
      setInviteEmail('')
      await loadResources()
      setMessage('Invitation sent.')
    }
  }

  async function invitationAction(invitation: SentInvitation, action: 'resend' | 'cancel') {
    const result = await api<unknown>(
      `/organizations/${organizationID}/invitations/${invitation.id}${action === 'resend' ? '/resend' : ''}`,
      { method: action === 'resend' ? 'POST' : 'DELETE' },
    )
    if (result.error) setMessage(result.error.message, 'error')
    else {
      await loadResources()
      setMessage(action === 'resend' ? 'Invitation resent.' : 'Invitation cancelled.')
    }
  }

  async function removeMember(member: Member) {
    if (!window.confirm(`Remove ${member.name}?`)) return
    const result = await api<unknown>(`/organizations/${organizationID}/members/${member.id}`, {
      method: 'DELETE',
    })
    if (result.error) setMessage(result.error.message, 'error')
    else {
      await loadResources()
      setMessage('Member removed.')
    }
  }

  async function changeMemberRole(member: Member, role: 'MEMBER' | 'MANAGER') {
    const roleName = role === 'MANAGER' ? 'Manager' : 'Member'
    const permissions =
      role === 'MANAGER'
        ? 'They will gain operational management access, but not team management, Jira or organization settings.'
        : 'They will lose operational management access and can only track time on assigned projects. Their existing entries and assignments will be preserved.'
    if (
      changingRoleMemberID ||
      !window.confirm(`Make ${member.name} a ${roleName}? ${permissions}`)
    )
      return
    setChangingRoleMemberID(member.id)
    try {
      const result = await api<{ id: string; role: 'MEMBER' | 'MANAGER' }>(
        `/organizations/${organizationID}/members/${member.id}/role`,
        {
          method: 'PATCH',
          body: JSON.stringify({ role }),
        },
      )
      if (result.error) setMessage(result.error.message, 'error')
      else {
        await loadResources()
        setMessage(`${member.name} is now a ${roleName}.`)
      }
    } catch {
      setMessage(
        'Unable to confirm the role change. Refresh the member list and try again.',
        'error',
      )
    } finally {
      setChangingRoleMemberID('')
    }
  }

  async function decide(invitation: Invitation, decision: 'accept' | 'decline') {
    const result = await api<{ organizationId: string }>(
      `/invitations/${invitation.id}/${decision}`,
      {
        method: 'POST',
      },
    )
    if (result.error) setMessage(result.error.message, 'error')
    else {
      await loadIncoming()
      await loadOrganizations()
      if (decision === 'accept') {
        selectOrganization(result.data.organizationId)
        navigate('/tracker')
      }
      setMessage(decision === 'accept' ? 'Invitation accepted.' : 'Invitation declined.')
    }
  }

  return {
    organizationID,
    isAdmin,
    members,
    removeMember,
    changeMemberRole,
    changingRoleMemberID,
    incoming,
    decide,
    invite,
    inviteEmail,
    setInviteEmail,
    sent,
    invitationAction,
  }
}
