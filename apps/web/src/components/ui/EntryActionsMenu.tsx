import { ActionsMenu } from './ActionsMenu'

export function EntryActionsMenu({
  description,
  onView,
  onEdit,
  onSplit,
}: {
  description: string
  onView: () => void
  onEdit?: () => void
  onSplit?: () => void
}) {
  return (
    <ActionsMenu
      description={description}
      title="Entry actions"
      actions={[
        { label: 'View', onSelect: onView },
        ...(onEdit ? [{ label: 'Edit', onSelect: onEdit }] : []),
        ...(onSplit ? [{ label: 'Split', onSelect: onSplit }] : []),
      ]}
    />
  )
}
