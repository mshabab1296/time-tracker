import { useState, type DragEvent } from 'react'
import { MultiSelect } from '../../components/ui/MultiSelect'
import type { SummaryValue } from '../../types/domain'

type Dimension = SummaryValue['dimension']

export function ReportGroupByFilter({
  options,
  value,
  onChange,
}: {
  options: Dimension[]
  value: Dimension[]
  onChange: (value: Dimension[]) => void
}) {
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const matches = options.filter((option) => option.includes(query.trim().toLowerCase()))

  return (
    <fieldset className="report-group-filter">
      <legend>Group by</legend>
      <MultiSelect
        label="Group by"
        selected={value.map((dimension) => ({ id: dimension, label: dimension }))}
        options={matches.map((dimension) => ({ id: dimension, label: dimension }))}
        query={query}
        open={open}
        onQueryChange={setQuery}
        onOpenChange={setOpen}
        onSelect={(dimension) => onChange([...value, dimension as Dimension])}
        onRemove={(dimension) => onChange(value.filter((item) => item !== dimension))}
        onSelectAll={(dimensions) =>
          onChange([
            ...value,
            ...(dimensions as Dimension[]).filter((item) => !value.includes(item)),
          ])
        }
        onDeselectAll={() => onChange([])}
        placeholder="No grouping"
        emptyMessage="No matching group fields"
        showEmptyOnOpen
      />
    </fieldset>
  )
}

export function ReportGroupOrder({
  value,
  onChange,
}: {
  value: Dimension[]
  onChange: (value: Dimension[]) => void
}) {
  const [dragging, setDragging] = useState<Dimension | null>(null)
  const [dragTarget, setDragTarget] = useState<Dimension | null>(null)

  function reorder(source: Dimension, target: Dimension) {
    if (source === target) return
    const targetIndex = value.indexOf(target)
    const next = value.filter((item) => item !== source)
    next.splice(targetIndex, 0, source)
    onChange(next)
  }

  function startDrag(event: DragEvent<HTMLButtonElement>, dimension: Dimension) {
    setDragging(dimension)
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', dimension)
  }

  return (
    <div className="report-group-order-panel">
      <div className="report-group-order" aria-label="Group order">
        {value.map((dimension, index) => (
          <button
            key={dimension}
            type="button"
            draggable
            className={`report-group-chip${dragging === dimension ? ' dragging' : ''}${dragTarget === dimension ? ' drop-target' : ''}`}
            aria-label={`${dimension}, group ${index + 1} of ${value.length}. Drag to reorder, or press Alt and Left or Right arrow.`}
            title="Drag left or right to reorder. Alt+Arrow also works."
            onDragStart={(event) => startDrag(event, dimension)}
            onDragOver={(event) => {
              event.preventDefault()
              event.dataTransfer.dropEffect = 'move'
              setDragTarget(dimension)
            }}
            onDrop={(event) => {
              event.preventDefault()
              const source = event.dataTransfer.getData('text/plain') as Dimension
              if (value.includes(source)) reorder(source, dimension)
              setDragging(null)
              setDragTarget(null)
            }}
            onDragEnd={() => {
              setDragging(null)
              setDragTarget(null)
            }}
            onKeyDown={(event) => {
              if (event.altKey && (event.key === 'ArrowLeft' || event.key === 'ArrowRight')) {
                event.preventDefault()
                const target = value[index + (event.key === 'ArrowLeft' ? -1 : 1)]
                if (target) reorder(dimension, target)
              }
            }}
          >
            <span aria-hidden="true">⋮⋮</span> {index + 1}. {dimension}
          </button>
        ))}
      </div>
    </div>
  )
}
