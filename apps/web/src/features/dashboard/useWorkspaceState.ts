import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api } from '../../api/client'
import { useLogout } from '../auth/useLogout'
import type { Notice } from '../../types/notice'
import type {
  Invitation,
  Member,
  Organization,
  Project,
  SentInvitation,
  Tag,
  User,
} from '../../types/domain'

const emptyProjects: Project[] = []
const emptyTags: Tag[] = []
const emptyMembers: Member[] = []
const emptyInvitations: SentInvitation[] = []

export function useWorkspaceState(initialUser: User, onLogout: () => void) {
  const [user, setUser] = useState(initialUser)
  const [organizations, setOrganizations] = useState<Organization[]>([])
  const [organizationsLoaded, setOrganizationsLoaded] = useState(false)
  const [organizationID, setOrganizationID] = useState(
    localStorage.getItem('timetracker.organizationId') ?? '',
  )
  const [projects, setProjects] = useState<Project[]>([])
  const [tags, setTags] = useState<Tag[]>([])
  const [members, setMembers] = useState<Member[]>([])
  const [trackerUserID, setTrackerUserID] = useState('')
  const [incoming, setIncoming] = useState<Invitation[]>([])
  const [sent, setSent] = useState<SentInvitation[]>([])
  const [notice, setNotice] = useState<Notice | null>(null)
  const [entriesRevision, setEntriesRevision] = useState(0)
  const [ownTimerRevision, setOwnTimerRevision] = useState(0)
  const [resourceScope, setResourceScope] = useState('')
  const organizationRequest = useRef(0)
  const resourceRequest = useRef(0)

  const organization = useMemo(
    () => organizations.find((item) => item.id === organizationID),
    [organizations, organizationID],
  )
  const isAdmin = organization?.role === 'ADMIN'
  const canManageOperations = isAdmin || organization?.role === 'MANAGER'
  const currentResourceScope = `${organizationID}:${organization?.role ?? ''}`
  const activeScope = useRef(currentResourceScope)

  const setMessage = useCallback((text: string, type: 'success' | 'error' = 'success') => {
    setNotice({ text, type })
  }, [])
  const dismissNotice = useCallback(() => setNotice(null), [])
  const selectOrganization = useCallback((id: string) => {
    setOrganizationID(id)
    setTrackerUserID('')
    setProjects([])
    setTags([])
    setMembers([])
    setSent([])
    setResourceScope('')
    resourceRequest.current++
    localStorage.setItem('timetracker.organizationId', id)
  }, [])
  const loadOrganizations = useCallback(
    async (silent = false) => {
      const request = ++organizationRequest.current
      const result = await api<Organization[]>('/organizations')
      if (request !== organizationRequest.current) return
      if (result.error) {
        if (!silent) setMessage(result.error.message, 'error')
        setOrganizationsLoaded(true)
        return
      }
      setOrganizations((current) => {
        const updated = result.data.map((item) => {
          const previous = current.find((existing) => existing.id === item.id)
          return previous &&
            previous.name === item.name &&
            previous.timezone === item.timezone &&
            previous.role === item.role
            ? previous
            : item
        })
        return current.length === updated.length &&
          current.every((item, index) => item === updated[index])
          ? current
          : updated
      })
      if (!result.data.some((item) => item.id === organizationID)) {
        selectOrganization(result.data[0]?.id ?? '')
      }
      setOrganizationsLoaded(true)
    },
    [organizationID, selectOrganization, setMessage],
  )
  const loadResources = useCallback(async () => {
    if (!organizationID || activeScope.current !== currentResourceScope) return
    const request = ++resourceRequest.current
    const [projectResult, tagResult, memberResult, invitationResult] = await Promise.all([
      api<Project[]>(`/organizations/${organizationID}/projects`),
      api<Tag[]>(`/organizations/${organizationID}/tags`),
      canManageOperations ? api<Member[]>(`/organizations/${organizationID}/members`) : null,
      isAdmin ? api<SentInvitation[]>(`/organizations/${organizationID}/invitations`) : null,
    ])
    if (request !== resourceRequest.current || activeScope.current !== currentResourceScope) return
    setProjects(projectResult.error ? [] : projectResult.data)
    setTags(tagResult.error ? [] : tagResult.data)
    setMembers(memberResult && !memberResult.error ? memberResult.data : [])
    setSent(invitationResult && !invitationResult.error ? invitationResult.data : [])
    setResourceScope(currentResourceScope)
  }, [organizationID, canManageOperations, isAdmin, currentResourceScope])
  const loadIncoming = useCallback(async () => {
    const result = await api<Invitation[]>('/invitations')
    if (!result.error) setIncoming(result.data)
  }, [])
  const notifyEntriesChanged = useCallback(() => setEntriesRevision((value) => value + 1), [])
  const logoutState = useLogout({
    onLogout,
    onError: (message) => setMessage(message, 'error'),
    onTimerStopped: () => {
      notifyEntriesChanged()
      setOwnTimerRevision((value) => value + 1)
    },
  })

  useEffect(() => {
    void loadOrganizations()
  }, [loadOrganizations])
  useEffect(() => {
    // Roles are checked by the server on every request; refresh the UI when
    // returning to the app and periodically while it remains visible.
    const refresh = () => {
      if (document.visibilityState === 'visible') void loadOrganizations(true).catch(() => {})
    }
    window.addEventListener('focus', refresh)
    document.addEventListener('visibilitychange', refresh)
    const interval = window.setInterval(refresh, 60_000)
    return () => {
      window.removeEventListener('focus', refresh)
      document.removeEventListener('visibilitychange', refresh)
      window.clearInterval(interval)
    }
  }, [loadOrganizations])
  useEffect(() => {
    if (!canManageOperations) setTrackerUserID('')
  }, [canManageOperations])
  useEffect(() => {
    activeScope.current = currentResourceScope
  }, [currentResourceScope])
  useEffect(() => {
    void loadResources()
  }, [loadResources])
  useEffect(() => {
    void loadIncoming()
  }, [loadIncoming])
  useEffect(() => {
    if (!notice) return
    const id = window.setTimeout(dismissNotice, 4500)
    return () => window.clearTimeout(id)
  }, [notice, dismissNotice])

  return {
    user,
    setUser,
    organizations,
    organizationsLoaded,
    organizationID,
    organization,
    isAdmin,
    canManageOperations,
    projects: resourceScope === currentResourceScope ? projects : emptyProjects,
    tags: resourceScope === currentResourceScope ? tags : emptyTags,
    members: resourceScope === currentResourceScope && canManageOperations ? members : emptyMembers,
    trackerUserID: canManageOperations ? trackerUserID : '',
    setTrackerUserID,
    incoming,
    sent: resourceScope === currentResourceScope && isAdmin ? sent : emptyInvitations,
    notice,
    setMessage,
    dismissNotice,
    selectOrganization,
    loadOrganizations,
    loadResources,
    loadIncoming,
    entriesRevision,
    ownTimerRevision,
    notifyEntriesChanged,
    ...logoutState,
  }
}
