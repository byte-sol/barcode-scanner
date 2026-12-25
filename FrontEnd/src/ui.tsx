// The handful of pieces every screen shares. They are plain components with no
// props beyond the obvious, so a screen reads like the thing it draws.
import { useRef, useState } from 'react'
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
    <header className="sticky top-0 z-10 flex items-center gap-1 border-b border-accent bg-accent px-2 py-2.5 text-surface">
      {onBack ? (
        <button
          type="button"
          onClick={onBack}
          aria-label="Back"
          className="grid h-11 w-11 shrink-0 place-items-center rounded-md text-surface active:bg-surface/15"
        >
          <ChevronLeft />
        </button>
      ) : onMenu ? (
        <button
          type="button"
          onClick={onMenu}
          aria-label="Choose a table"
          aria-haspopup="dialog"
          className="grid h-11 w-11 shrink-0 place-items-center rounded-md text-surface active:bg-surface/15"
        >
          <MenuIcon />
        </button>
      ) : (
        <span className="w-2" />
      )}
      <div className="min-w-0 flex-1 px-1">
        <h1 className="truncate text-[1.1875rem] leading-tight">{title}</h1>
        {subtitle ? <p className="truncate text-label text-surface/75">{subtitle}</p> : null}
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
      className={`h-14 w-full rounded-md border text-[0.9375rem] font-medium disabled:text-muted ${
        tone === 'danger'
          ? 'border-danger/30 bg-danger-soft text-danger active:bg-danger/15'
          : 'border-line bg-surface text-ink active:bg-paper'
      } ${className}`}
    />
  )
}

export function GhostButton({
  className = '',
  tone = 'default',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { tone?: 'default' | 'danger' | 'accent' | 'inverse' }) {
  // inverse is for the accent header, where a muted label would disappear.
  const tones = {
    default: 'text-muted active:bg-line/40 disabled:text-line',
    danger: 'text-danger active:bg-danger-soft',
    accent: 'text-accent active:bg-accent-soft',
    inverse: 'text-surface active:bg-surface/15 disabled:text-surface/40',
  }
  return (
    <button
      {...props}
      className={`h-11 rounded-md px-3 text-meta font-medium ${tones[tone]} ${className}`}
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
  selectOnFocus = false,
  onFocus,
  onClick,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & {
  big?: boolean
  ref?: Ref<HTMLInputElement>
  // A field the counter changes more often than it reads: the first tap takes
  // the whole value so the next key replaces it instead of landing beside it.
  // A second tap, with the field already open, puts the caret where it was
  // tapped, so a single digit can still be corrected.
  selectOnFocus?: boolean
}) {
  const justFocused = useRef(false)
  return (
    <input
      {...props}
      onFocus={(event) => {
        if (selectOnFocus) justFocused.current = true
        onFocus?.(event)
      }}
      onClick={(event) => {
        if (selectOnFocus && justFocused.current) {
          justFocused.current = false
          event.currentTarget.select()
        }
        onClick?.(event)
      }}
      className={`h-12 w-full rounded-md border border-line bg-surface px-3 text-ink outline-none placeholder:text-muted/60 focus:border-accent focus:outline-none ${
        big ? 'num text-[1.125rem]' : 'text-[0.9375rem]'
      } ${className}`}
    />
  )
}

// A password field with its own eye. The value is masked until somebody asks to
// see it, and the button belongs to this field only: two password fields on one
// screen are revealed one at a time. Nothing about validation changes here.
export function PasswordInput({
  className = '',
  ...props
}: InputHTMLAttributes<HTMLInputElement> & { big?: boolean; ref?: Ref<HTMLInputElement> }) {
  const [shown, setShown] = useState(false)
  return (
    <span className="relative block">
      <TextInput {...props} type={shown ? 'text' : 'password'} className={`pr-12 ${className}`} />
      <button
        type="button"
        onClick={() => setShown((value) => !value)}
        aria-label={shown ? 'Hide password' : 'Show password'}
        aria-pressed={shown}
        title={shown ? 'Hide password' : 'Show password'}
        className="absolute inset-y-0 right-0 flex w-12 items-center justify-center text-muted focus-visible:text-ink focus-visible:outline-none"
      >
        {shown ? (
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
            <path d="M3 3l18 18" strokeLinecap="round" />
            <path d="M10.6 6.3A9.9 9.9 0 0 1 12 6.2c5 0 8.5 4 9.5 5.8-.4.7-1.2 1.8-2.4 2.8M6.3 8.1C4.6 9.2 3.5 10.8 2.5 12c1 1.8 4.5 5.8 9.5 5.8 1.3 0 2.5-.3 3.6-.7" strokeLinecap="round" />
          </svg>
        ) : (
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
            <path d="M2.5 12c1-1.8 4.5-5.8 9.5-5.8s8.5 4 9.5 5.8c-1 1.8-4.5 5.8-9.5 5.8S3.5 13.8 2.5 12Z" />
            <circle cx="12" cy="12" r="2.8" />
          </svg>
        )}
      </button>
    </span>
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
            selectOnFocus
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

// A state, said in one word and coloured: green for done, amber for waiting,
// red for what was refused or went wrong, grey for everything else. The tint
// keeps it quiet enough to sit in a list of thirty rows.
export function Chip({
  tone = 'neutral',
  className = '',
  children,
}: {
  tone?: 'neutral' | 'good' | 'warn' | 'bad'
  className?: string
  children: ReactNode
}) {
  const tones = {
    neutral: 'border-line bg-paper text-muted',
    good: 'border-accent/30 bg-accent-soft text-accent',
    warn: 'border-warn/30 bg-warn-soft text-warn',
    bad: 'border-danger/30 bg-danger-soft text-danger',
  }
  return (
    <span
      className={`inline-flex max-w-full items-center rounded border px-2 py-0.5 text-label font-medium ${tones[tone]} ${className}`}
    >
      <span className="truncate">{children}</span>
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
  return (
    <p className="border-l-2 border-danger bg-danger-soft py-1.5 pr-2 pl-3 text-meta text-danger">{message}</p>
  )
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
