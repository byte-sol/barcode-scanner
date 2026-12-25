import { useState } from 'react'
import type { FormEvent } from 'react'
import { api, errorMessage, setToken } from '../api'
import { saveSession } from '../session'
import type { Session } from '../session'
import { ErrorNote, Field, Page, PasswordInput, PrimaryButton, TextInput } from '../ui'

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
          <svg width="34" height="20" viewBox="0 0 34 20" fill="none" aria-hidden="true" className="text-accent">
            <path
              d="M1 1v18M4 1v18M8.5 1v18M11 1v18M15.5 1v18M19 1v18M22 1v18M26.5 1v18M29 1v18M33 1v18"
              stroke="currentColor"
              strokeWidth="1.5"
              strokeLinecap="square"
            />
          </svg>

          <h1 className="mt-7 text-[1.75rem] leading-none">Sign in</h1>
          <p className="mt-2 text-meta text-muted">Use the username your admin gave you.</p>

          <div className="mt-9 space-y-5">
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
              <PasswordInput
                                value={password}
                onChange={(event) => setPassword(event.target.value)}
                autoComplete="current-password"
                placeholder="password"
              />
            </Field>
          </div>

          {error ? (
            <div className="mt-5">
              <ErrorNote message={error} />
            </div>
          ) : null}
        </div>

        <div className="space-y-3">
          <PrimaryButton type="submit" disabled={busy || !username.trim() || !password}>
            {busy ? 'Signing in…' : 'Sign in'}
          </PrimaryButton>
          <p className="text-center text-label text-muted">Forgot the password? Your admin can reset it.</p>
        </div>
      </form>
    </Page>
  )
}
