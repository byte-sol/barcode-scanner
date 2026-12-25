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
  PasswordInput,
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
          <ul className="divide-y divide-line border-y border-line bg-surface">
            {users.map((user) => (
              <li key={user.id} className="px-4 py-3">
                <div className="flex items-baseline justify-between gap-3">
                  <p className="min-w-0 truncate text-row font-medium">{user.fullName}</p>
                  <p className="shrink-0 text-label text-muted">{user.role === 'admin' ? 'Admin' : 'User'}</p>
                </div>
                <p className="mt-0.5 flex items-center gap-2 text-meta text-muted">
                  <span className="min-w-0 truncate">@{user.username}</span>
                  {user.isActive ? null : <Chip tone="neutral">Deactivated</Chip>}
                </p>
                <p className="mt-0.5 text-label text-muted">
                  {user.lastLoginAt ? `Last signed in ${timeLabel(user.lastLoginAt)}` : 'Never signed in'}
                </p>
                <div className="-ml-3 mt-1 flex items-center gap-1">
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
  const [again, setAgain] = useState('')
  const [role, setRole] = useState<'user' | 'admin'>('user')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const mismatch = again !== '' && again !== password
  const ready =
    fullName.trim() !== '' && username.trim().length >= 3 && password !== '' && password === again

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
        <Field label="Password" hint="Tell them the password yourself.">
          <PasswordInput value={password} onChange={(event) => setPassword(event.target.value)} autoCapitalize="none" />
        </Field>
        <Field label="Password again" error={mismatch ? 'The two passwords are different.' : undefined}>
          <PasswordInput value={again} onChange={(event) => setAgain(event.target.value)} autoCapitalize="none" />
        </Field>
        <div>
          <p className="mb-1.5 text-label font-medium text-muted">Role</p>
          <div className="grid grid-cols-2 border border-line">
            {(['user', 'admin'] as const).map((option) => (
              <button
                key={option}
                type="button"
                onClick={() => setRole(option)}
                className={`h-11 text-meta font-medium ${
                  role === option ? 'bg-accent text-surface' : 'bg-surface text-muted'
                } ${option === 'admin' ? 'border-l border-line' : ''}`}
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
          <PrimaryButton onClick={save} disabled={password === '' || busy}>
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
          <PasswordInput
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
