import { useEffect, useState } from 'react'
import { api, errorMessage } from '../api'
import type { AdminUser } from '../api'
import { timeLabel } from '../dates'
import {
  Chip,
  Confirm,
  ErrorNote,
  Field,
  FooterBar,
  GhostButton,
  Loading,
  Page,
  PrimaryButton,
  SecondaryButton,
  Sheet,
  TextInput,
  TopBar,
} from '../ui'

// The company's people. There is no email anywhere, so an admin creates a login
// and resets its password.
export function AdminUsers({ onBack }: { onBack: () => void }) {
  const [loaded, setLoaded] = useState<{ key: string; users: AdminUser[] } | null>(null)
  const [failure, setFailure] = useState<{ key: string; message: string } | null>(null)
  const [version, setVersion] = useState(0)
  const [creating, setCreating] = useState(false)
  const [resetting, setResetting] = useState<AdminUser | null>(null)
  const [deactivating, setDeactivating] = useState<AdminUser | null>(null)
  const [busy, setBusy] = useState(false)

  const key = String(version)
  const loading = loaded?.key !== key
  const error = failure?.key === key ? failure.message : ''
  const users = loaded?.key === key ? loaded.users : []

  useEffect(() => {
    let live = true
    api
      .users()
      .then((answer) => {
        if (live) setLoaded({ key, users: answer.users })
      })
      .catch((problem) => {
        if (live) setFailure({ key, message: errorMessage(problem) })
      })
    return () => {
      live = false
    }
  }, [key])

  async function toggleActive(user: AdminUser) {
    if (user.isActive) {
      setDeactivating(user)
      return
    }
    setBusy(true)
    try {
      await api.updateUser(user.id, { isActive: true })
      setVersion((value) => value + 1)
    } catch (problem) {
      setFailure({ key, message: errorMessage(problem) })
    } finally {
      setBusy(false)
    }
  }

  async function confirmDeactivate() {
    if (!deactivating) return
    setBusy(true)
    try {
      await api.updateUser(deactivating.id, { isActive: false })
      setDeactivating(null)
      setVersion((value) => value + 1)
    } catch (problem) {
      setFailure({ key, message: errorMessage(problem) })
    } finally {
      setBusy(false)
    }
  }

  return (
    <Page>
      <TopBar title="Team" subtitle="Logins for this shop" onBack={onBack} />

      <main className="flex-1 space-y-3 px-4 pt-3 pb-32">
        {error ? <ErrorNote message={error} /> : null}
        {loading ? (
          <Loading />
        ) : (
          <ul className="space-y-3">
            {users.map((user) => (
              <li key={user.id} className="rounded-2xl bg-surface p-4">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <p className="truncate text-base font-semibold">{user.fullName}</p>
                    <p className="truncate text-sm text-muted">@{user.username}</p>
                  </div>
                  <div className="flex shrink-0 items-center gap-2">
                    <Chip tone={user.role === 'admin' ? 'good' : 'neutral'}>
                      {user.role === 'admin' ? 'Admin' : 'User'}
                    </Chip>
                    {user.isActive ? null : <Chip tone="warn">Off</Chip>}
                  </div>
                </div>
                <p className="mt-2 text-xs text-muted">
                  {user.lastLoginAt ? `Last signed in ${timeLabel(user.lastLoginAt)}` : 'Never signed in'}
                </p>
                <div className="mt-2 flex items-center justify-between">
                  <GhostButton onClick={() => setResetting(user)}>Reset password</GhostButton>
                  <GhostButton
                    tone={user.isActive ? 'danger' : 'accent'}
                    disabled={busy}
                    onClick={() => toggleActive(user)}
                  >
                    {user.isActive ? 'Deactivate' : 'Activate'}
                  </GhostButton>
                </div>
              </li>
            ))}
          </ul>
        )}
      </main>

      <FooterBar>
        <PrimaryButton onClick={() => setCreating(true)}>New user</PrimaryButton>
      </FooterBar>

      {creating ? (
        <NewUserSheet
          onClose={() => setCreating(false)}
          onCreated={() => {
            setCreating(false)
            setVersion((value) => value + 1)
          }}
        />
      ) : null}

      {resetting ? (
        <ResetSheet
          user={resetting}
          onClose={() => setResetting(null)}
          onDone={() => {
            setResetting(null)
            setVersion((value) => value + 1)
          }}
        />
      ) : null}

      <Confirm
        open={deactivating !== null}
        title={`Deactivate ${deactivating?.fullName ?? ''}?`}
        message="They are signed out on their next request and cannot sign in again until you activate them."
        confirmLabel="Deactivate"
        busy={busy}
        onConfirm={confirmDeactivate}
        onClose={() => setDeactivating(null)}
      />
    </Page>
  )
}

function NewUserSheet({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const [fullName, setFullName] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [role, setRole] = useState<'user' | 'admin'>('user')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const ready = fullName.trim() !== '' && username.trim().length >= 3 && password.length >= 8

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api.createUser({ fullName: fullName.trim(), username: username.trim(), password, role })
      onCreated()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Sheet
      open
      title="New user"
      onClose={onClose}
      footer={
        <>
          <PrimaryButton onClick={save} disabled={!ready || busy}>
            {busy ? 'Creating…' : 'Create login'}
          </PrimaryButton>
          <SecondaryButton onClick={onClose} disabled={busy}>
            Cancel
          </SecondaryButton>
        </>
      }
    >
      <div className="space-y-4">
        <Field label="Full name">
          <TextInput value={fullName} onChange={(event) => setFullName(event.target.value)} placeholder="Meena Sharma" />
        </Field>
        <Field label="Username" hint="Three or more letters, numbers, dots, dashes or underscores.">
          <TextInput
            value={username}
            onChange={(event) => setUsername(event.target.value)}
            autoCapitalize="none"
            autoCorrect="off"
            placeholder="meena"
          />
        </Field>
        <Field label="Password" hint="At least eight characters. Tell them the password yourself.">
          <TextInput value={password} onChange={(event) => setPassword(event.target.value)} autoCapitalize="none" />
        </Field>
        <div>
          <p className="mb-1.5 text-xs font-medium tracking-wide text-muted uppercase">Role</p>
          <div className="flex rounded-xl bg-surface p-1">
            {(['user', 'admin'] as const).map((option) => (
              <button
                key={option}
                type="button"
                onClick={() => setRole(option)}
                className={`h-11 flex-1 rounded-lg text-sm font-medium ${
                  role === option ? 'bg-ink text-white' : 'text-muted'
                }`}
              >
                {option === 'user' ? 'Shop user' : 'Admin'}
              </button>
            ))}
          </div>
        </div>
        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}

function ResetSheet({ user, onClose, onDone }: { user: AdminUser; onClose: () => void; onDone: () => void }) {
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api.resetPassword(user.id, password)
      onDone()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Sheet
      open
      title={`New password for ${user.fullName}`}
      onClose={onClose}
      footer={
        <>
          <PrimaryButton onClick={save} disabled={password.length < 8 || busy}>
            {busy ? 'Saving…' : 'Set password'}
          </PrimaryButton>
          <SecondaryButton onClick={onClose} disabled={busy}>
            Cancel
          </SecondaryButton>
        </>
      }
    >
      <div className="space-y-4">
        <Field label="New password" hint="They are signed out everywhere as soon as you save.">
          <TextInput
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            autoCapitalize="none"
            autoFocus
          />
        </Field>
        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}
