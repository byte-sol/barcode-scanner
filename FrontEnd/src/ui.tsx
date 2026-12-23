// The handful of pieces every screen shares. They are plain components with no
// props beyond the obvious, so a screen reads like the thing it draws.
import type {
  ButtonHTMLAttributes,
  InputHTMLAttributes,
  ReactNode,
  Ref,
  SelectHTMLAttributes,
  TextareaHTMLAttributes,
} from 'react'

// A phone screen: one column, 480px at its widest. A screen that has a real
// desktop layout passes the extra classes it needs for the wider breakpoints.
export function Page({ children, className = '' }: { children: ReactNode; className?: string }) {
  return (
    <div className={`mx-auto flex min-h-dvh w-full max-w-[480px] flex-col bg-paper ${className}`}>{children}</div>
  )
}

export function TopBar({
  title,
  subtitle,
  onBack,
  onMenu,
  action,
}: {
  title: string
  subtitle?: string
  onBack?: () => void
  onMenu?: () => void
  action?: ReactNode
}) {
  return (
    <header className="sticky top-0 z-10 flex items-center gap-1 border-b border-line bg-paper px-2 py-2.5">
      {onBack ? (
        <button
          type="button"
          onClick={onBack}
          aria-label="Back"
          className="grid h-11 w-11 shrink-0 place-items-center rounded-md text-ink active:bg-line/40"
        >
          <ChevronLeft />
        </button>
      ) : onMenu ? (
        <button
          type="button"
          onClick={onMenu}
          aria-label="Choose a table"
          aria-haspopup="dialog"
          className="grid h-11 w-11 shrink-0 place-items-center rounded-md text-ink active:bg-line/40"
        >
          <MenuIcon />
        </button>
      ) : (
        <span className="w-2" />
      )}
      <div className="min-w-0 flex-1 px-1">
        <h1 className="truncate text-[1.1875rem] leading-tight">{title}</h1>
        {subtitle ? <p className="truncate text-label text-muted">{subtitle}</p> : null}
      </div>
      {action}
    </header>
  )
}

export function PrimaryButton({ className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      {...props}
      className={`h-14 w-full rounded-md bg-accent text-[0.9375rem] font-semibold text-surface transition-colors active:bg-ink disabled:bg-line disabled:text-muted ${className}`}
    />
  )
}

export function SecondaryButton({
  className = '',
  tone = 'default',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { tone?: 'default' | 'danger' }) {
  return (
    <button
      {...props}
      className={`h-14 w-full rounded-md border border-line bg-surface text-[0.9375rem] font-medium active:bg-paper disabled:text-muted ${
        tone === 'danger' ? 'text-danger' : 'text-ink'
      } ${className}`}
    />
  )
}

export function GhostButton({
  className = '',
  tone = 'default',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { tone?: 'default' | 'danger' | 'accent' }) {
  const tones = { default: 'text-muted', danger: 'text-danger', accent: 'text-accent' }
  return (
    <button
      {...props}
      className={`h-11 rounded-md px-3 text-meta font-medium active:bg-line/40 disabled:text-line ${tones[tone]} ${className}`}
    />
  )
}

export function FooterBar({ children }: { children: ReactNode }) {
  return (
    <div className="fixed inset-x-0 bottom-0 z-20 mx-auto w-full max-w-[480px] border-t border-line bg-surface px-4 pt-3 pb-[max(1rem,env(safe-area-inset-bottom))]">
      {children}
    </div>
  )
}

// A field's label, and a red star when the field cannot be left empty. The star
// is drawn, not spoken, so the label carries "(required)" for a screen reader.
export function Field({
  label,
  hint,
  error,
  required = false,
  children,
}: {
  label: string
  hint?: string
  error?: string
  required?: boolean
  children: ReactNode
}) {
  return (
    <label className="block">
      <span className="mb-1.5 block text-label font-medium text-muted">
        {label}
        {required ? (
          <>
            <span aria-hidden="true" className="ml-0.5 text-danger">
              *
            </span>
            <span className="sr-only"> (required)</span>
          </>
        ) : null}
      </span>
      {children}
      {error ? (
        <span className="mt-1 block text-label text-danger">{error}</span>
      ) : hint ? (
        <span className="mt-1 block text-label text-muted">{hint}</span>
      ) : null}
    </label>
  )
}

export function TextInput({
  className = '',
  big = false,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & { big?: boolean; ref?: Ref<HTMLInputElement> }) {
  return (
    <input
      {...props}
      className={`h-12 w-full rounded-md border border-line bg-surface px-3 text-ink outline-none placeholder:text-muted/60 focus:border-accent focus:outline-none ${
        big ? 'num text-[1.125rem]' : 'text-[0.9375rem]'
      } ${className}`}
    />
  )
}

// A native select, because the phone's own picker is the one a shop assistant
// already knows how to use. The chevron is drawn over it; appearance-none takes
// the browser's own arrow away.
export function Select({ className = '', children, ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <span className="relative block">
      <select
        {...props}
        className={`h-12 w-full appearance-none rounded-md border border-line bg-surface pr-9 pl-3 text-[0.9375rem] text-ink outline-none focus:border-accent ${className}`}
      >
        {children}
      </select>
      <span className="pointer-events-none absolute inset-y-0 right-2.5 grid place-items-center text-muted">
        <ChevronDown />
      </span>
    </span>
  )
}

export function QuantityField({
  label,
  value,
  onChange,
  inputRef,
}: {
  label: string
  value: string
  onChange: (value: string) => void
  inputRef?: Ref<HTMLInputElement>
}) {
  function step(by: number) {
    const current = Number(value)
    const next = (Number.isFinite(current) && value.trim() !== '' ? current : 1) + by
    onChange(String(Math.max(1, next)))
  }

  return (
    <div>
      <span className="mb-1.5 block text-label font-medium text-muted">{label}</span>
      <div className="flex items-center gap-1.5">
        <StepButton label="One less" disabled={!(Number(value) > 1)} onClick={() => step(-1)}>
          <MinusIcon />
        </StepButton>
        <div className="w-14 shrink-0">
          <TextInput
            ref={inputRef}
            value={value}
            onChange={(event) => onChange(event.target.value)}
            inputMode="numeric"
            aria-label={label}
            big
            className="px-0 text-center"
          />
        </div>
        <StepButton label="One more" onClick={() => step(1)}>
          <PlusIcon />
        </StepButton>
      </div>
    </div>
  )
}

function StepButton({
  label,
  disabled = false,
  onClick,
  children,
}: {
  label: string
  disabled?: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      aria-label={label}
      disabled={disabled}
      onClick={onClick}
      className="grid h-12 w-12 shrink-0 place-items-center rounded-md border border-line bg-surface text-ink active:bg-paper disabled:text-line"
    >
      {children}
    </button>
  )
}

export function TextArea({ className = '', ...props }: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return (
    <textarea
      {...props}
      className={`w-full resize-none rounded-md border border-line bg-surface px-3 py-3 text-[0.9375rem] text-ink outline-none placeholder:text-muted/60 focus:border-accent focus:outline-none ${className}`}
    />
  )
}

export function Sheet({
  open,
  title,
  onClose,
  children,
  footer,
}: {
  open: boolean
  title: string
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
}) {
  if (!open) return null
  return (
    <div className="fixed inset-0 z-30 flex items-end justify-center bg-ink/45" onClick={onClose}>
      <div
        className="w-full max-w-[480px] rounded-t-xl border-t border-line bg-surface"
        onClick={(event) => event.stopPropagation()}
      >
        <div className="flex items-center justify-between gap-2 border-b border-line px-4 py-2.5">
          <h2 className="text-[1.0625rem] leading-tight">{title}</h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="grid h-11 w-11 place-items-center rounded-md text-muted active:bg-line/40"
          >
            <CloseIcon />
          </button>
        </div>
        <div className="max-h-[58dvh] overflow-y-auto px-4 py-4">{children}</div>
        {footer ? (
          <div className="space-y-2 border-t border-line px-4 pt-3 pb-[max(1rem,env(safe-area-inset-bottom))]">
            {footer}
          </div>
        ) : null}
      </div>
    </div>
  )
}

export function Confirm({
  open,
  title,
  message,
  confirmLabel,
  busy,
  onConfirm,
  onClose,
}: {
  open: boolean
  title: string
  message: string
  confirmLabel: string
  busy?: boolean
  onConfirm: () => void
  onClose: () => void
}) {
  return (
    <Sheet
      open={open}
      title={title}
      onClose={onClose}
      footer={
        <>
          <button
            type="button"
            onClick={onConfirm}
            disabled={busy}
            className="h-14 w-full rounded-md bg-danger text-[0.9375rem] font-semibold text-surface disabled:bg-line disabled:text-muted"
          >
            {busy ? 'Working…' : confirmLabel}
          </button>
          <SecondaryButton onClick={onClose} disabled={busy}>
            Cancel
          </SecondaryButton>
        </>
      }
    >
      <p className="text-meta text-ink">{message}</p>
    </Sheet>
  )
}

export function Chip({ tone = 'neutral', children }: { tone?: 'neutral' | 'good' | 'warn'; children: ReactNode }) {
  const tones = {
    neutral: 'border-line text-muted',
    good: 'border-accent text-accent',
    warn: 'border-ink/40 text-ink',
  }
  return (
    <span
      className={`inline-flex items-center rounded border px-2 py-0.5 text-label font-medium whitespace-nowrap ${tones[tone]}`}
    >
      {children}
    </span>
  )
}

export function EmptyState({ title, hint }: { title: string; hint: string }) {
  return (
    <div className="border-t border-line px-1 py-12">
      <p className="text-row text-ink">{title}</p>
      <p className="mt-1 text-meta text-muted">{hint}</p>
    </div>
  )
}

export function ErrorNote({ message }: { message: string }) {
  if (!message) return null
  return <p className="border-l-2 border-danger py-1 pl-3 text-meta text-danger">{message}</p>
}

export function Loading({ label = 'Loading…' }: { label?: string }) {
  return <p className="py-10 text-center text-meta text-muted">{label}</p>
}

export function ChevronLeft() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M15 5l-7 7 7 7" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

export function ChevronRight() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M7 5l7 7-7 7" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

export function ChevronDown() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M5 9l7 7 7-7" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

export function MenuIcon() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M4 7h16M4 12h16M4 17h16" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" />
    </svg>
  )
}

export function CloseIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M6 6l12 12M18 6L6 18" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" />
    </svg>
  )
}

export function PlusIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M12 5v14M5 12h14" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
    </svg>
  )
}

export function MinusIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M5 12h14" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
    </svg>
  )
}
