import { Link, Navigate, Route, Routes, useLocation } from 'react-router'
import { pages as pageDetails } from '../../app/navigation'
import { DashboardLayout } from '../../components/layout/DashboardLayout'
import { SingleSelect } from '../../components/ui/SingleSelect'
import { LogoutTimerDialog } from '../auth/LogoutTimerDialog'
import type { Page, User } from '../../types/domain'
import { EntriesPage } from '../entries/EntriesPage'
import { ImportTimesheetPage } from '../entries/ImportTimesheetPage'
import { ProfilePage } from '../profile/ProfilePage'
import { ProjectsPage } from '../projects/ProjectsPage'
import { ReportsPage } from '../reports/ReportsPage'
import { SettingsPage } from '../settings/SettingsPage'
import { TagsPage } from '../tags/TagsPage'
import { TicketsPage } from '../tickets/TicketsPage'
import { TeamPage } from '../team/TeamPage'
import { TrackerPage } from '../tracker/TrackerPage'
import { useWorkspace } from './WorkspaceContext'
import { WorkspaceProvider } from './WorkspaceProvider'
import { DashboardPage } from './DashboardPage'

const pageComponents = {
  dashboard: DashboardPage,
  tracker: TrackerPage,
  entries: EntriesPage,
  reports: ReportsPage,
  projects: ProjectsPage,
  tickets: TicketsPage,
  tags: TagsPage,
  team: TeamPage,
  settings: SettingsPage,
  profile: ProfilePage,
}

function DashboardContent() {
  const { pathname } = useLocation()
  const routeName = pathname.split('/')[1]
  const page: Page = routeName in pageDetails ? (routeName as Page) : 'tracker'
  const {
    user,
    organizations,
    organizationsLoaded,
    organizationID,
    organization,
    canManageOperations,
    members,
    trackerUserID,
    setTrackerUserID,
    incoming,
    notice,
    dismissNotice,
    selectOrganization,
    logout,
    logoutTimer,
    logoutBusy,
    logoutError,
    confirmLogout,
    cancelLogout,
  } = useWorkspace()
  const isOrganizationSetup = organizationsLoaded && !organization

  if (!organizationsLoaded) return <p>Loading workspaces…</p>

  return (
    <DashboardLayout
      user={user}
      organizations={organizations}
      organizationID={organizationID}
      page={page}
      headingAction={
        page === 'tracker' && canManageOperations && organization ? (
          <label className="tracker-member-picker">
            Member
            <SingleSelect
              label="Member"
              value={trackerUserID}
              onValueChange={setTrackerUserID}
              options={[
                { value: '', label: 'Me' },
                ...members
                  .filter((member) => member.id !== user.id)
                  .map((member) => ({ value: member.id, label: member.name })),
              ]}
            />
          </label>
        ) : undefined
      }
      headingOverride={
        pathname === '/entries/import'
          ? {
              title: 'Import timesheet',
              description: 'Preview a workbook and map its entries to your workspace.',
            }
          : undefined
      }
      isOrganizationSetup={isOrganizationSetup}
      notice={notice}
      onDismissNotice={dismissNotice}
      onOrganizationChange={selectOrganization}
      onLogout={() => void logout()}
    >
      {logoutTimer && (
        <LogoutTimerDialog
          timer={logoutTimer}
          busy={logoutBusy}
          error={logoutError}
          onConfirm={(stop) => void confirmLogout(stop)}
          onClose={cancelLogout}
        />
      )}
      {incoming.length > 0 && (
        <p className="notice" role="status">
          You have {incoming.length} pending organization{' '}
          {incoming.length === 1 ? 'invitation' : 'invitations'}.{' '}
          <Link to="/team">Review invitations</Link>
        </p>
      )}
      {organization ? (
        <Routes key={`${organizationID}:${organization.role}`}>
          <Route index element={<Navigate to="/tracker" replace />} />
          <Route path="entries/import" element={<ImportTimesheetPage />} />
          {(Object.keys(pageComponents) as Page[]).map((name) => {
            const PageComponent = pageComponents[name]
            return (
              <Route
                key={name}
                path={name}
                element={<PageComponent key={name === 'tracker' ? trackerUserID : name} />}
              />
            )
          })}
          <Route path="*" element={<Navigate to="/tracker" replace />} />
        </Routes>
      ) : (
        <>
          {pathname !== '/settings' && pathname !== '/team' && pathname !== '/profile' && (
            <Navigate to={incoming.length ? '/team' : '/settings'} replace />
          )}
          {pathname === '/team' ? (
            <TeamPage />
          ) : pathname === '/profile' ? (
            <ProfilePage />
          ) : (
            <SettingsPage setup />
          )}
        </>
      )}
    </DashboardLayout>
  )
}

export function Dashboard({ initialUser, onLogout }: { initialUser: User; onLogout: () => void }) {
  return (
    <WorkspaceProvider initialUser={initialUser} onLogout={onLogout}>
      <DashboardContent />
    </WorkspaceProvider>
  )
}
