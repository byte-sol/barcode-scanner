import { useState } from 'react'
import type { FormEvent } from 'react'
import { api, errorMessage } from '../api'
import { ErrorNote, Field, FooterBar, Page, PrimaryButton, TextInput, TopBar } from '../ui'

// Changing your own password. The current one proves it is you; the new one is
// typed twice so a slip cannot lock you out of your own account. The answer
// carries a fresh token, so this phone stays signed in and every other device
// signed in with the old password is signed out.
export function ChangePassword({
  username,
  onBack,
  onChanged,
}: {
  username: string
  onBack: () => void
  onChanged: (token: string) => void
}) {
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [again, setAgain] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const tooShort = next !== '' && next.length < 8
  const mismatch = again !== '' && again !== next
  const ready = current !== '' && next.length >= 8 && next === again

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!ready || busy) return
    setBusy(true)
    setError('')
    try {
      const answer = await api.changePassword(current, next)
      onChanged(answer.token)
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Page>
      <TopBar title="Password" subtitle={username} onBack={onBack} />

      <form onSubmit={submit} className="flex flex-1 flex-col">
        <main className="flex-1 space-y-5 px-4 pt-5 pb-32">
          <Field label="Current password" required>
            <TextInput
              type="password"
              value={current}
              onChange={(event) => setCurrent(event.target.value)}
              autoComplete="current-password"
              placeholder="The password you sign in with"
            />
          </Field>

          <Field
            label="New password"
            required
            error={tooShort ? 'At least 8 characters.' : undefined}
            hint="At least 8 characters."
          >
            <TextInput
              type="password"
              value={next}
              onChange={(event) => setNext(event.target.value)}
              autoComplete="new-password"
            />
          </Field>

          <Field
            label="New password again"
            required
            error={mismatch ? 'The two passwords are different.' : undefined}
          >
            <TextInput
              type="password"
              value={again}
              onChange={(event) => setAgain(event.target.value)}
              autoComplete="new-password"
            />
          </Field>

          {error ? <ErrorNote message={error} /> : null}

          <p className="border-t border-line pt-3 text-label text-muted">
            Changing it signs you out everywhere else. This phone stays signed in.
          </p>
        </main>

        <FooterBar>
          <PrimaryButton type="submit" disabled={!ready || busy}>
            {busy ? 'Saving…' : 'Save password'}
          </PrimaryButton>
        </FooterBar>
      </form>
    </Page>
  )
}
