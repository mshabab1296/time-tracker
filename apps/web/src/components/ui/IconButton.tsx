export function IconButton({
  label,
  icon,
  onClick,
}: {
  label: string
  icon: string
  onClick: () => void
}) {
  return (
    <button
      type="button"
      aria-label={label}
      className="icon-button"
      onClick={onClick}
      title={label}
    >
      {icon}
    </button>
  )
}
