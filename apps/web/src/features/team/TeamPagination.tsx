import { useEffect, useState, type ReactNode } from 'react'

const PAGE_SIZE = 10

export function TeamPagination<T>({
  items,
  label,
  renderItem,
}: {
  items: T[]
  label: string
  renderItem: (item: T) => ReactNode
}) {
  const [offset, setOffset] = useState(0)
  const lastOffset = Math.max(0, Math.ceil(items.length / PAGE_SIZE) - 1) * PAGE_SIZE
  const currentOffset = Math.min(offset, lastOffset)

  useEffect(() => {
    setOffset((value) => Math.min(value, lastOffset))
  }, [lastOffset])

  return (
    <>
      {items.slice(currentOffset, currentOffset + PAGE_SIZE).map(renderItem)}
      {items.length > PAGE_SIZE && (
        <nav className="pagination" aria-label={`${label} pagination`}>
          <button
            type="button"
            className="secondary"
            disabled={currentOffset === 0}
            onClick={() => setOffset(Math.max(0, currentOffset - PAGE_SIZE))}
          >
            Previous
          </button>
          <span aria-live="polite">
            {currentOffset + 1}-{Math.min(currentOffset + PAGE_SIZE, items.length)} of{' '}
            {items.length}
          </span>
          <button
            type="button"
            className="secondary"
            disabled={currentOffset >= lastOffset}
            onClick={() => setOffset(currentOffset + PAGE_SIZE)}
          >
            Next
          </button>
        </nav>
      )}
    </>
  )
}
