// The handful of pieces every screen shares. They are plain components with no
// props beyond the obvious, so a screen reads like the thing it draws.
import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, TextareaHTMLAttributes } from 'react'

export function Page({ children }: { children: ReactNode }) {
  return <div className="mx-auto flex min-h-dvh w-full max-w-[480px] flex-col bg-paper">{children}</div>
}

export function TopBar({
  title,
  subtitle,
  onBack,
  action,
}: {
  title: string
  subtitle?: string
  onBack?: () => void
  action?: ReactNode
}) {
  return (
    <header className="sticky top-0 z-10 flex items-center gap-1 border-b border-line bg-paper/95 px-2 py-2 backdrop-blur">
      {onBack ? (
        <button
          type="button"
          onClick={onBack}
          aria-label="Back"
          className="grid h-11 w-11 shrink-0 place-items-center rounded-full text-ink active:bg-line"
        >
          <ChevronLeft />
        </button>
      ) : (
        <span className="w-2" />
      )}
      <div className="min-w-0 flex-1 px-1">
        <h1 className="truncate text-lg font-semibold leading-tight">{title}</h1>
        {subtitle ? <p className="truncate text-xs text-muted">{subtitle}</p> : null}
      </div>
      {action}
    </header>
  )
}

export function PrimaryButton({ className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      {...props}
      className={`h-14 w-full rounded-2xl bg-accent text-base font-semibold text-white transition-colors active:bg-accent-ink disabled:bg-line disabled:text-muted ${className}`}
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
      className={`h-14 w-full rounded-2xl border border-line bg-surface text-base font-semibold active:bg-paper disabled:text-muted ${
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
      className={`h-11 rounded-xl px-3 text-sm font-medium active:bg-line disabled:text-line ${tones[tone]} ${className}`}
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

export function Field({
  label,
  hint,
  error,
  children,
}: {
  label: string
  hint?: string
  error?: string
  children: ReactNode
}) {
  return (
    <label className="block">
      <span className="mb-1.5 block text-xs font-medium tracking-wide text-muted uppercase">{label}</span>
      {children}
      {error ? (
        <span className="mt-1 block text-xs text-danger">{error}</span>
      ) : hint ? (
        <span className="mt-1 block text-xs text-muted">{hint}</span>
      ) : null}
    </label>
  )
}

export function TextInput({
  className = '',
  big = false,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & { big?: boolean }) {
  return (
    <input
      {...props}
      className={`h-12 w-full rounded-xl border border-line bg-surface px-3 text-ink outline-none placeholder:text-muted/70 focus:border-accent ${
        big ? 'text-lg' : 'text-base'
      } ${className}`}
    />
  )
}

export function TextArea({ className = '', ...props }: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return (
    <textarea
      {...props}
      className={`w-full resize-none rounded-xl border border-line bg-surface px-3 py-3 text-base text-ink outline-none placeholder:text-muted/70 focus:border-accent ${className}`}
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
    <div className="fixed inset-0 z-30 flex items-end justify-center bg-black/40" onClick={onClose}>
      <div
        className="w-full max-w-[480px] rounded-t-3xl bg-paper shadow-2xl"
        onClick={(event) => event.stopPropagation()}
      >
        <div className="flex items-center justify-between gap-2 px-4 pt-4 pb-1">
          <h2 className="text-base font-semibold">{title}</h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="grid h-11 w-11 place-items-center rounded-full text-muted active:bg-line"
          >
            <CloseIcon />
          </button>
        </div>
        <div className="max-h-[62dvh] overflow-y-auto px-4 pb-4">{children}</div>
        {footer ? <div className="space-y-2 px-4 pb-[max(1rem,env(safe-area-inset-bottom))]">{footer}</div> : null}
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
            className="h-14 w-full rounded-2xl bg-danger-soft text-base font-semibold text-danger disabled:text-muted"
          >
            {busy ? 'Working…' : confirmLabel}
          </button>
          <SecondaryButton onClick={onClose} disabled={busy}>
            Cancel
          </SecondaryButton>
        </>
      }
    >
      <p className="text-sm leading-relaxed text-muted">{message}</p>
    </Sheet>
  )
}

export function Chip({ tone = 'neutral', children }: { tone?: 'neutral' | 'good' | 'warn'; children: ReactNode }) {
  const tones = {
    neutral: 'bg-paper text-muted',
    good: 'bg-accent-soft text-accent-ink',
    warn: 'bg-warn-soft text-warn',
  }
  return (
    <span className={`inline-flex items-center rounded-full px-2.5 py-1 text-xs font-medium ${tones[tone]}`}>
      {children}
    </span>
  )
}

export function EmptyState({ title, hint }: { title: string; hint: string }) {
  return (
    <div className="rounded-2xl border border-dashed border-line px-5 py-10 text-center">
      <p className="text-base font-medium">{title}</p>
      <p className="mt-1 text-sm text-muted">{hint}</p>
    </div>
  )
}

export function ErrorNote({ message }: { message: string }) {
  if (!message) return null
  return <p className="rounded-xl bg-danger-soft px-4 py-3 text-sm text-danger">{message}</p>
}

export function Loading({ label = 'Loading…' }: { label?: string }) {
  return <p className="px-1 py-8 text-center text-sm text-muted">{label}</p>
}

export function ChevronLeft() {
  return (
    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M15 5l-7 7 7 7" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

export function ChevronRight() {
  return (
    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M9 5l7 7-7 7" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

export function CloseIcon() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M6 6l12 12M18 6L6 18" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
    </svg>
  )
}

export function PlusIcon() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M12 5v14M5 12h14" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" />
    </svg>
  )
}
