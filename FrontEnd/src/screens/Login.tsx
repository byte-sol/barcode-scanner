import { useState } from 'react'
import type { FormEvent } from 'react'
import { api, errorMessage, setToken } from '../api'
import { saveSession } from '../session'
import type { Session } from '../session'
import { ErrorNote, Field, Page, PrimaryButton, TextInput } from '../ui'

export function Login({ onSignedIn }: { onSignedIn: (session: Session) => void }) {
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const answer = await api.login(username.trim(), password)
      setToken(answer.token)
      const session = { token: answer.token, user: answer.user }
      saveSession(session)
      onSignedIn(session)
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Page>
      <form onSubmit={submit} className="flex min-h-dvh flex-col px-6 pt-20 pb-6">
        <div className="flex-1">
          <div className="grid h-12 w-12 place-items-center rounded-2xl bg-accent text-white">
            <svg width="24" height="24" viewBox="0 0 24 24" fill="none" aria-hidden="true">
              <path
                d="M4 6v12M7.5 6v12M11 6v12M14.5 6v12M18 6v12M20.5 6v12"
                stroke="currentColor"
                strokeWidth="1.6"
                strokeLinecap="round"
              />
            </svg>
          </div>
          <h1 className="mt-6 text-2xl font-semibold">Sign in</h1>
          <p className="mt-1 text-sm text-muted">Use the username your admin gave you.</p>

          <div className="mt-8 space-y-4">
            <Field label="Username">
              <TextInput
                value={username}
                onChange={(event) => setUsername(event.target.value)}
                autoCapitalize="none"
                autoCorrect="off"
                autoComplete="username"
                placeholder="ravi"
                autoFocus
              />
            </Field>
            <Field label="Password">
              <TextInput
                type="password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                autoComplete="current-password"
                placeholder="••••••••"
              />
            </Field>
          </div>

          {error ? <div className="mt-4"><ErrorNote message={error} /></div> : null}
        </div>

        <div className="space-y-3">
          <PrimaryButton type="submit" disabled={busy || !username.trim() || !password}>
            {busy ? 'Signing in…' : 'Sign in'}
          </PrimaryButton>
          <p className="text-center text-xs text-muted">Forgot the password? Your admin can reset it.</p>
        </div>
      </form>
    </Page>
  )
}
