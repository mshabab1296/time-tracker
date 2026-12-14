import { useState } from 'react'
import { MultiSelect } from '../../components/ui/MultiSelect'

type Item = { id: string; name: string }

type Props = {
  label: string
  items: Item[]
  selectedIds: string[]
  onChange: (ids: string[]) => void
  disabled?: boolean
}

export function ReportEntityFilter({
  label,
  items,
  selectedIds,
  onChange,
  disabled = false,
}: Props) {
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const selected = selectedIds
    .map((id) => items.find((item) => item.id === id))
    .filter((item): item is Item => Boolean(item))
    .map((item) => ({ id: item.id, label: item.name }))
  const options = items
    .filter((item) => item.name.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()))
    .map((item) => ({ id: item.id, label: item.name }))

  return (
    <MultiSelect
      label={label}
      selected={selected}
      options={options}
      query={query}
      open={open}
      onQueryChange={setQuery}
      onOpenChange={setOpen}
      onSelect={(id) => onChange([...selectedIds, id])}
      onRemove={(id) => onChange(selectedIds.filter((selectedId) => selectedId !== id))}
      onSelectAll={(ids) => onChange([...new Set([...selectedIds, ...ids])])}
      onDeselectAll={() => onChange([])}
      placeholder={
        selectedIds.length ? `Add ${label.toLowerCase()}…` : `All ${label.toLowerCase()}s`
      }
      emptyMessage={`No matching ${label.toLowerCase()}s`}
      showEmptyOnOpen
      disabled={disabled}
    />
  )
}
