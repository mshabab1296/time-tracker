import { useId, useState } from 'react'
import { suggestTaskDescriptions } from '../../utils/taskDescriptions'
import { SelectOptions } from './SelectOptions'

type Props = {
  value: string
  onValueChange: (value: string) => void
  label?: string
  placeholder?: string
  required?: boolean
  disabled?: boolean
  autoFocus?: boolean
}

export function TaskDescriptionInput({
  value,
  onValueChange,
  label = 'Task description',
  placeholder = 'Ticket analysis',
  required = false,
  disabled = false,
  autoFocus = false,
}: Props) {
  const inputId = useId()
  const listId = `${inputId}-suggestions`
  const [open, setOpen] = useState(false)
  const [activeIndex, setActiveIndex] = useState(-1)
  const suggestions = suggestTaskDescriptions(value)
  const expanded = open && !disabled && suggestions.length > 0
  const focusedIndex = Math.min(activeIndex, suggestions.length - 1)

  function close() {
    setOpen(false)
    setActiveIndex(-1)
  }

  function choose(description: string) {
    onValueChange(description)
    close()
  }

  return (
    <div className="task-description-field">
      <label htmlFor={inputId}>{label}</label>
      <div
        className="single-select"
        onBlur={(event) => {
          if (!event.currentTarget.contains(event.relatedTarget)) close()
        }}
      >
        <input
          id={inputId}
          value={value}
          onChange={(event) => {
            onValueChange(event.target.value)
            setActiveIndex(-1)
            setOpen(true)
          }}
          onFocus={() => setOpen(true)}
          onClick={() => setOpen(true)}
          onKeyDown={(event) => {
            if (event.nativeEvent.isComposing) return
            if (event.key === 'Escape' && expanded) {
              event.preventDefault()
              event.stopPropagation()
              close()
            } else if (
              suggestions.length &&
              (event.key === 'ArrowDown' || event.key === 'ArrowUp')
            ) {
              event.preventDefault()
              setOpen(true)
              setActiveIndex(
                event.key === 'ArrowDown'
                  ? Math.min(focusedIndex + 1, suggestions.length - 1)
                  : focusedIndex < 0
                    ? suggestions.length - 1
                    : Math.max(0, focusedIndex - 1),
              )
            } else if (event.key === 'Enter' && expanded && focusedIndex >= 0) {
              event.preventDefault()
              choose(suggestions[focusedIndex])
            }
          }}
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={expanded}
          aria-controls={expanded ? listId : undefined}
          aria-activedescendant={
            expanded && focusedIndex >= 0 ? `${listId}-option-${focusedIndex}` : undefined
          }
          autoComplete="off"
          maxLength={200}
          placeholder={placeholder}
          required={required}
          disabled={disabled}
          autoFocus={autoFocus}
        />
        {expanded && (
          <SelectOptions
            id={listId}
            label={`${label} suggestions`}
            options={suggestions.map((description) => ({ value: description, label: description }))}
            activeIndex={focusedIndex}
            onChoose={choose}
          />
        )}
      </div>
    </div>
  )
}
