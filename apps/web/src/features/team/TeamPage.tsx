import { useTeam } from './useTeam'
import { TeamPagination } from './TeamPagination'
import { EmptyState } from '../../components/ui/EmptyState'
import { ActionsMenu } from '../../components/ui/ActionsMenu'

export function TeamPage() {
  const {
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
  } = useTeam()

  return (
    <div className="split-layout">
      {(incoming.length > 0 || !isAdmin) && (
        <section className="card">
          <h2>Your invitations</h2>
          {incoming.length ? (
            incoming.map((invitation) => (
              <div className="member-row" key={invitation.id}>
                <span>
                  <strong>{invitation.organizationName}</strong>
                  <small>
                    Expires {new Date(invitation.expiresAt).toLocaleDateString('en-GB')}
                  </small>
                </span>
                <span className="row-actions">
                  <button onClick={() => void decide(invitation, 'accept')}>Accept</button>
                  <button className="secondary" onClick={() => void decide(invitation, 'decline')}>
                    Decline
                  </button>
                </span>
              </div>
            ))
          ) : (
            <EmptyState
              title="No invitations"
              text="Organization invitations will appear here."
              compact
            />
          )}
        </section>
      )}
      {isAdmin && (
        <section className="card">
          <h2>Members</h2>
          <TeamPagination
            key={organizationID}
            items={members}
            label="Members"
            renderItem={(member) => (
              <div className="member-row" key={member.id}>
                <span className="avatar small">{member.name.slice(0, 1).toUpperCase()}</span>
                <span>
                  <strong>{member.name}</strong>
                  <small>
                    {member.email} · {member.role}
                  </small>
                </span>
                {member.role !== 'ADMIN' && (
                  <span className="row-actions">
                    <ActionsMenu
                      description={member.name}
                      title="Member actions"
                      disabled={changingRoleMemberID === member.id}
                      actions={[
                        {
                          label: member.role === 'MEMBER' ? 'Make Manager' : 'Make Member',
                          disabled: !!changingRoleMemberID,
                          onSelect: () =>
                            void changeMemberRole(
                              member,
                              member.role === 'MEMBER' ? 'MANAGER' : 'MEMBER',
                            ),
                        },
                        {
                          label: 'Remove',
                          onSelect: () => void removeMember(member),
                        },
                      ]}
                    />
                  </span>
                )}
              </div>
            )}
          />
        </section>
      )}
      {isAdmin && (
        <section className="card">
          <h2>Invite people</h2>
          <form className="stack" onSubmit={(event) => void invite(event)}>
            <label>
              Email address
              <input
                type="email"
                placeholder="member@example.com"
                required
                value={inviteEmail}
                onChange={(event) => setInviteEmail(event.target.value)}
              />
            </label>
            <button>Send invitation</button>
          </form>
          {sent.length > 0 && (
            <div className="invitation-history">
              <h3>Invitations</h3>
              <TeamPagination
                key={organizationID}
                items={sent}
                label="Sent invitations"
                renderItem={(invitation) => (
                  <div className="assignment-row" key={invitation.id}>
                    <span>
                      <strong>{invitation.email}</strong>
                      <small>{invitation.status}</small>
                    </span>
                    {(invitation.status === 'PENDING' || invitation.status === 'EXPIRED') && (
                      <span className="row-actions">
                        <button
                          className="link"
                          onClick={() => void invitationAction(invitation, 'resend')}
                        >
                          Resend
                        </button>
                        {invitation.status === 'PENDING' && (
                          <button
                            className="link"
                            onClick={() => void invitationAction(invitation, 'cancel')}
                          >
                            Cancel
                          </button>
                        )}
                      </span>
                    )}
                  </div>
                )}
              />
            </div>
          )}
        </section>
      )}
    </div>
  )
}
