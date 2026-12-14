import { useEffect, useRef, useState } from 'react'

export type ReportDownloadFormat = 'excel' | 'csv' | 'pdf' | 'json'

export function ReportDownloadMenu({
  disabled,
  loading = false,
  onDownload,
}: {
  disabled: boolean
  loading?: boolean
  onDownload: (format: ReportDownloadFormat) => void
}) {
  const [open, setOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (disabled) setOpen(false)
  }, [disabled])

  useEffect(() => {
    if (!open) return
    function onPointerDown(event: PointerEvent) {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false)
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [open])

  return (
    <div className="report-download" ref={rootRef}>
      <button
        type="button"
        className="icon-button"
        aria-label="Download report"
        title="Download report"
        aria-expanded={open}
        aria-haspopup="menu"
        aria-busy={loading}
        disabled={disabled}
        onClick={() => setOpen((value) => !value)}
      >
        <svg viewBox="0 0 24 24" fill="none" aria-hidden="true">
          <path
            d="M12 3v12m0 0 4-4m-4 4-4-4M4 17v3h16v-3"
            stroke="currentColor"
            strokeWidth="1.8"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      </button>
      {open && (
        <div className="report-download-options" role="menu" aria-label="Download format">
          {(['excel', 'csv', 'pdf', 'json'] as const).map((format) => (
            <button
              key={format}
              type="button"
              role="menuitem"
              onClick={() => {
                setOpen(false)
                onDownload(format)
              }}
            >
              {format === 'excel' ? 'Excel (.xlsx)' : format.toUpperCase()}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
