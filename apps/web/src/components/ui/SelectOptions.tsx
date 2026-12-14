export type SelectOption = { value: string; label: string; description?: string }

export function SelectOptions({
  id,
  label,
  options,
  value,
  activeIndex,
  onChoose,
  emptyMessage,
  onSelectAll,
  onDeselectAll,
  canSelectAll,
  canDeselectAll,
}: {
  id: string
  label: string
  options: SelectOption[]
  value?: string | string[]
  activeIndex?: number
  onChoose: (value: string) => void
  emptyMessage?: string
  onSelectAll?: () => void
  onDeselectAll?: () => void
  canSelectAll?: boolean
  canDeselectAll?: boolean
}) {
  return (
    <div className="select-options">
      {onSelectAll && onDeselectAll && (
        <div className="select-options-actions">
          <button
            type="button"
            disabled={!canSelectAll}
            onMouseDown={(event) => event.preventDefault()}
            onClick={onSelectAll}
          >
            Select all shown
          </button>
          <button
            type="button"
            disabled={!canDeselectAll}
            onMouseDown={(event) => event.preventDefault()}
            onClick={onDeselectAll}
          >
            Deselect all
          </button>
        </div>
      )}
      <div
        className="select-option-list"
        id={id}
        role="listbox"
        aria-label={label}
        aria-multiselectable={Array.isArray(value) || undefined}
      >
        {options.length ? (
          options.map((option, index) => (
            <button
              key={option.value}
              id={`${id}-option-${index}`}
              tabIndex={-1}
              type="button"
              role="option"
              aria-selected={
                Array.isArray(value) ? value.includes(option.value) : value === option.value
              }
              className={activeIndex === index ? 'active' : undefined}
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => onChoose(option.value)}
            >
              <span className="select-option-content">
                <span>{option.label}</span>
                {option.description && <small>{option.description}</small>}
              </span>
              {Array.isArray(value) && value.includes(option.value) && (
                <svg
                  className="select-option-check"
                  viewBox="0 0 20 20"
                  fill="none"
                  aria-hidden="true"
                >
                  <path
                    d="m4 10 4 4 8-8"
                    stroke="currentColor"
                    strokeWidth="2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              )}
            </button>
          ))
        ) : (
          <span className="muted">{emptyMessage ?? 'No options'}</span>
        )}
      </div>
    </div>
  )
}
