import { useId, useState } from 'react'
import { SelectOptions } from './SelectOptions'

export type MultiSelectOption = { id: string; label: string; description?: string }

type Props = {
  label: string
  selected: MultiSelectOption[]
  options: MultiSelectOption[]
  query: string
  open: boolean
  onQueryChange: (query: string) => void
  onOpenChange: (open: boolean) => void
  onSelect: (id: string) => void
  onRemove: (id: string) => void
  onSelectAll: (ids: string[]) => void
  onDeselectAll: () => void
  placeholder: string
  emptyMessage: string
  disabled?: boolean
  showEmptyOnOpen?: boolean
}

export function MultiSelect({
  label,
  selected,
  options,
  query,
  open,
  onQueryChange,
  onOpenChange,
  onSelect,
  onRemove,
  onSelectAll,
  onDeselectAll,
  placeholder,
  emptyMessage,
  disabled = false,
  showEmptyOnOpen = false,
}: Props) {
  const listId = useId()
  const [activeIndex, setActiveIndex] = useState(0)
  const focusedIndex = Math.max(0, Math.min(activeIndex, options.length - 1))
  const visible = open && (options.length > 0 || query.trim().length > 0 || showEmptyOnOpen)

  function choose(id: string) {
    if (selected.some((item) => item.id === id)) onRemove(id)
    else onSelect(id)
    onQueryChange('')
  }

  return (
    <div
      className="multi-select"
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) onOpenChange(false)
      }}
    >
      <div className={`multi-select-field${selected.length ? ' has-selection' : ''}`}>
        <input
          type="search"
          aria-label={`Search ${label.toLowerCase()}; ${selected.length} selected`}
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={visible}
          aria-controls={visible ? listId : undefined}
          aria-activedescendant={
            visible && options[focusedIndex] ? `${listId}-option-${focusedIndex}` : undefined
          }
          placeholder={selected.length ? `${selected.length} selected` : placeholder}
          value={query}
          disabled={disabled}
          onFocus={() => onOpenChange(true)}
          onChange={(event) => {
            onQueryChange(event.target.value)
            setActiveIndex(0)
            onOpenChange(true)
          }}
          onKeyDown={(event) => {
            if (event.key === 'Escape' && open) {
              event.preventDefault()
              event.stopPropagation()
              onOpenChange(false)
            }
            if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
              event.preventDefault()
              onOpenChange(true)
              setActiveIndex(
                Math.max(
                  0,
                  Math.min(
                    options.length - 1,
                    visible ? focusedIndex + (event.key === 'ArrowDown' ? 1 : -1) : 0,
                  ),
                ),
              )
            }
            if (event.key === 'Enter' && visible && options[focusedIndex]) {
              event.preventDefault()
              choose(options[focusedIndex].id)
            }
          }}
        />
      </div>
      {visible && (
        <SelectOptions
          id={listId}
          label={label}
          options={options.map((item) => ({
            value: item.id,
            label: item.label,
            description: item.description,
          }))}
          value={selected.map((item) => item.id)}
          activeIndex={focusedIndex}
          onChoose={choose}
          emptyMessage={emptyMessage}
          onSelectAll={() => onSelectAll(options.map((item) => item.id))}
          onDeselectAll={onDeselectAll}
          canSelectAll={options.some((item) => !selected.some((chosen) => chosen.id === item.id))}
          canDeselectAll={selected.length > 0}
        />
      )}
    </div>
  )
}
