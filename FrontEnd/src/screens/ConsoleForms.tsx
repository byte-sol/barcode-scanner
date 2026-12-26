import { useState } from 'react'
import { api, errorMessage } from '../api'
import { ErrorNote, Field, PasswordInput, PrimaryButton, SecondaryButton, Sheet, TextInput } from '../ui'

// The console's purpose-built forms. Each one posts to an endpoint that owns the
// row: the server makes the ids and the timestamps, the counter hands out the
// order number, and a password never comes back in the answer.
//
// A sheet closes when the caller's onDone runs, so the table behind it reloads.

function Foot({
  busy,
  ready = true,
  label,
  onCancel,
  onSubmit,
}: {
  busy: boolean
  ready?: boolean
  label: string
  onCancel: () => void
  onSubmit: () => void
}) {
  return (
    <>
      <PrimaryButton onClick={onSubmit} disabled={busy || !ready}>
        {busy ? 'Saving…' : label}
      </PrimaryButton>
      <SecondaryButton onClick={onCancel} disabled={busy}>
        Cancel
      </SecondaryButton>
    </>
  )
}

export function CreateCompanySheet({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [companyKey, setCompanyKey] = useState('')
  const [name, setName] = useState('')
  const [fullName, setFullName] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const ready =
    companyKey.trim() !== '' && name.trim() !== '' && fullName.trim() !== '' &&
    username.trim().length >= 3 && password !== ''

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api.createCompany({
        companyKey: companyKey.trim(),
        name: name.trim(),
        admin: { fullName: fullName.trim(), username: username.trim(), password },
      })
      onDone()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Sheet open title="New company" onClose={onClose} footer={<Foot busy={busy} ready={ready} label="Create company" onCancel={onClose} onSubmit={save} />}>
      <div className="space-y-4">
        <Field label="Company key" hint="1 to 10 letters and digits, stored exactly as typed. It can never change.">
          <TextInput value={companyKey} onChange={(event) => setCompanyKey(event.target.value)} autoCapitalize="none" autoCorrect="off" />
        </Field>
        <Field label="Company name">
          <TextInput value={name} onChange={(event) => setName(event.target.value)} />
        </Field>
        <p className="border-t border-line pt-3 text-label text-muted">
          The first admin signs in to the shop. There is no signup, so a company needs one before it can be used.
        </p>
        <Field label="Admin full name">
          <TextInput value={fullName} onChange={(event) => setFullName(event.target.value)} />
        </Field>
        <Field label="Admin username" hint="Three or more letters, numbers, dots, dashes or underscores.">
          <TextInput value={username} onChange={(event) => setUsername(event.target.value)} autoCapitalize="none" autoCorrect="off" />
        </Field>
        <Field label="Admin password" hint="Tell them the password yourself.">
          <PasswordInput value={password} onChange={(event) => setPassword(event.target.value)} autoCapitalize="none" />
        </Field>
        {error ? <ErrorNote message={error} /> : null}
        {ready ? null : <p className="text-label text-muted">Fill every field to create the company.</p>}
      </div>
    </Sheet>
  )
}

export function CreateUserSheet({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [companyKey, setCompanyKey] = useState('')
  const [fullName, setFullName] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [role, setRole] = useState<'user' | 'admin'>('user')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const ready = companyKey.trim() !== '' && fullName.trim() !== '' && username.trim().length >= 3 && password !== ''

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api.consoleCreateUser({
        companyKey: companyKey.trim(),
        fullName: fullName.trim(),
        username: username.trim(),
        password,
        role,
      })
      onDone()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Sheet open title="New user" onClose={onClose} footer={<Foot busy={busy} ready={ready} label="Create login" onCancel={onClose} onSubmit={save} />}>
      <div className="space-y-4">
        <Field label="Company key" hint="Stored exactly as typed, case and all.">
          <TextInput value={companyKey} onChange={(event) => setCompanyKey(event.target.value)} autoCapitalize="none" autoCorrect="off" />
        </Field>
        <Field label="Full name">
          <TextInput value={fullName} onChange={(event) => setFullName(event.target.value)} />
        </Field>
        <Field label="Username" hint="Three or more letters, numbers, dots, dashes or underscores.">
          <TextInput value={username} onChange={(event) => setUsername(event.target.value)} autoCapitalize="none" autoCorrect="off" />
        </Field>
        <Field label="Password" hint="Tell them the password yourself.">
          <PasswordInput value={password} onChange={(event) => setPassword(event.target.value)} autoCapitalize="none" />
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

export function CreateSuperadminSheet({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api.consoleCreateSuperadmin({ username: username.trim(), password })
      onDone()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Sheet open title="New platform account" onClose={onClose} footer={<Foot busy={busy} label="Create account" onCancel={onClose} onSubmit={save} />}>
      <div className="space-y-4">
        <Field label="Username" hint="Three or more letters, numbers, dots, dashes or underscores.">
          <TextInput value={username} onChange={(event) => setUsername(event.target.value)} autoCapitalize="none" autoCorrect="off" />
        </Field>
        <Field label="Password">
          <PasswordInput value={password} onChange={(event) => setPassword(event.target.value)} autoCapitalize="none" />
        </Field>
        <p className="border-t border-line pt-3 text-label text-muted">
          A platform account runs this console and can reach every company.
        </p>
        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}

export function CreateCounterSheet({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [companyKey, setCompanyKey] = useState('')
  const [kind, setKind] = useState('order')
  const [lastValue, setLastValue] = useState('0')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api.insertRow('counters', {
        company_key: companyKey.trim(),
        kind: kind.trim(),
        last_value: lastValue.trim(),
      })
      onDone()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Sheet open title="New counter" onClose={onClose} footer={<Foot busy={busy} label="Create counter" onCancel={onClose} onSubmit={save} />}>
      <div className="space-y-4">
        <Field label="Company key">
          <TextInput value={companyKey} onChange={(event) => setCompanyKey(event.target.value)} autoCapitalize="none" autoCorrect="off" />
        </Field>
        <Field label="Kind" hint="A company has one counter of each kind. The shop uses order.">
          <TextInput value={kind} onChange={(event) => setKind(event.target.value)} autoCapitalize="none" />
        </Field>
        <Field label="Last value" hint="The last number handed out. The next order takes this plus one.">
          <TextInput value={lastValue} onChange={(event) => setLastValue(event.target.value)} inputMode="numeric" />
        </Field>
        <p className="border-t border-line pt-3 text-label text-warn">
          Changing this changes the numbering: a value lower than the highest order number makes the next order
          collide with an existing one, and the database refuses it.
        </p>
        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}

export function ResetPasswordSheet({
  title,
  hint,
  onClose,
  onSubmit,
}: {
  title: string
  hint?: string
  onClose: () => void
  onSubmit: (password: string) => Promise<void>
}) {
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function save() {
    setBusy(true)
    setError('')
    try {
      await onSubmit(password)
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Sheet
      open
      title={title}
      onClose={onClose}
      footer={<Foot busy={busy} label="Set password" onCancel={onClose} onSubmit={save} />}
    >
      <div className="space-y-4">
        <Field label="New password" hint={hint}>
          <PasswordInput value={password} onChange={(event) => setPassword(event.target.value)} autoCapitalize="none" />
        </Field>
        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}

type Line = { barcode: string; quantity: string; rate: string }

export function CreateOrderSheet({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [companyKey, setCompanyKey] = useState('')
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  const [address1, setAddress1] = useState('')
  const [address2, setAddress2] = useState('')
  const [state, setState] = useState('')
  const [pincode, setPincode] = useState('')
  const [lines, setLines] = useState<Line[]>([{ barcode: '', quantity: '1', rate: '' }])
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const items = lines.filter((line) => line.barcode.trim() !== '')
  const ready = companyKey.trim() !== '' && name.trim() !== '' && phone.trim() !== '' && items.length > 0

  function setLine(index: number, patch: Partial<Line>) {
    setLines((current) => current.map((line, i) => (i === index ? { ...line, ...patch } : line)))
  }

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api.consoleCreateOrder({
        companyKey: companyKey.trim(),
        customer: {
          name: name.trim(),
          phone: phone.trim(),
          address1: address1.trim(),
          address2: address2.trim(),
          address3: '',
          state: state.trim(),
          pincode: pincode.trim(),
          gstin: '',
        },
        items: items.map((line) => ({
          barcode: line.barcode.trim(),
          quantity: line.quantity.trim() || '1',
          rate: line.rate.trim() || '0',
        })),
      })
      onDone()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Sheet open title="New order" onClose={onClose} footer={<Foot busy={busy} ready={ready} label="Take order" onCancel={onClose} onSubmit={save} />}>
      <div className="space-y-4">
        <Field label="Company key" hint="The order number comes from this company's counter.">
          <TextInput value={companyKey} onChange={(event) => setCompanyKey(event.target.value)} autoCapitalize="none" autoCorrect="off" />
        </Field>
        <Field label="Customer name">
          <TextInput value={name} onChange={(event) => setName(event.target.value)} />
        </Field>
        <Field label="Phone">
          <TextInput value={phone} onChange={(event) => setPhone(event.target.value)} inputMode="tel" />
        </Field>
        <Field label="Address" hint="Optional.">
          <TextInput value={address1} onChange={(event) => setAddress1(event.target.value)} />
        </Field>
        <Field label="Address line 2" hint="Optional.">
          <TextInput value={address2} onChange={(event) => setAddress2(event.target.value)} />
        </Field>
        <Field label="State" hint="Optional.">
          <TextInput value={state} onChange={(event) => setState(event.target.value)} />
        </Field>
        <Field label="PIN code" hint="Optional.">
          <TextInput value={pincode} onChange={(event) => setPincode(event.target.value)} inputMode="numeric" />
        </Field>

        <div className="border-t border-line pt-3">
          <p className="mb-2 text-label font-medium text-muted">Items</p>
          <div className="space-y-3">
            {lines.map((line, index) => (
              <div key={index} className="space-y-2 border border-line p-3">
                <Field label="Barcode">
                  <TextInput
                    value={line.barcode}
                    onChange={(event) => setLine(index, { barcode: event.target.value })}
                    autoCapitalize="none"
                    inputMode="numeric"
                  />
                </Field>
                <div className="grid grid-cols-2 gap-2">
                  <Field label="Quantity">
                    <TextInput
                      value={line.quantity}
                      onChange={(event) => setLine(index, { quantity: event.target.value })}
                      inputMode="numeric"
                    />
                  </Field>
                  <Field label="Rate">
                    <TextInput
                      value={line.rate}
                      onChange={(event) => setLine(index, { rate: event.target.value })}
                      inputMode="decimal"
                    />
                  </Field>
                </div>
                {lines.length > 1 ? (
                  <SecondaryButton onClick={() => setLines((current) => current.filter((_, i) => i !== index))}>
                    Remove line
                  </SecondaryButton>
                ) : null}
              </div>
            ))}
          </div>
          <div className="mt-3">
            <SecondaryButton onClick={() => setLines((current) => [...current, { barcode: '', quantity: '1', rate: '' }])}>
              Add line
            </SecondaryButton>
          </div>
        </div>

        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}

// Editing the things a form knows how to change. A row from the grid arrives as
// strings, so each sheet takes exactly the fields it edits.
export function EditCompanySheet({
  companyKey,
  name,
  isActive,
  onClose,
  onDone,
}: {
  companyKey: string
  name: string
  isActive: boolean
  onClose: () => void
  onDone: () => void
}) {
  const [nextName, setNextName] = useState(name)
  const [active, setActive] = useState(isActive)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api.updateCompany(companyKey, { name: nextName.trim(), isActive: active })
      onDone()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Sheet
      open
      title="Edit company"
      onClose={onClose}
      footer={<Foot busy={busy} ready={nextName.trim() !== ''} label="Save changes" onCancel={onClose} onSubmit={save} />}
    >
      <div className="space-y-4">
        <Field label="Company key" hint="The key never changes.">
          <TextInput value={companyKey} readOnly disabled />
        </Field>
        <Field label="Company name">
          <TextInput value={nextName} onChange={(event) => setNextName(event.target.value)} />
        </Field>
        <ActiveToggle active={active} onChange={setActive} />
        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}

export function EditUserSheet({
  id,
  companyKey,
  fullName,
  username,
  role,
  isActive,
  onClose,
  onDone,
}: {
  id: string
  companyKey: string
  fullName: string
  username: string
  role: 'admin' | 'user'
  isActive: boolean
  onClose: () => void
  onDone: () => void
}) {
  const [name, setName] = useState(fullName)
  const [user, setUser] = useState(username)
  const [nextRole, setNextRole] = useState<'admin' | 'user'>(role)
  const [active, setActive] = useState(isActive)
  const [resetting, setResetting] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api.consoleUpdateUser(id, {
        fullName: name.trim(),
        username: user.trim(),
        role: nextRole,
        isActive: active,
      })
      onDone()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  if (resetting) {
    return (
      <ResetPasswordSheet
        title={`New password for ${fullName}`}
        hint="They are signed out everywhere as soon as you save."
        onClose={() => setResetting(false)}
        onSubmit={async (password) => {
          await api.consoleResetUserPassword(id, password)
          onDone()
        }}
      />
    )
  }

  return (
    <Sheet
      open
      title="Edit user"
      onClose={onClose}
      footer={<Foot busy={busy} ready={name.trim() !== ''} label="Save changes" onCancel={onClose} onSubmit={save} />}
    >
      <div className="space-y-4">
        <Field label="Company key" hint="A user belongs to one company.">
          <TextInput value={companyKey} readOnly disabled />
        </Field>
        <Field label="Full name">
          <TextInput value={name} onChange={(event) => setName(event.target.value)} />
        </Field>
        <Field label="Username" hint="Three or more letters, numbers, dots, dashes or underscores.">
          <TextInput value={user} onChange={(event) => setUser(event.target.value)} autoCapitalize="none" autoCorrect="off" />
        </Field>
        <div>
          <p className="mb-1.5 text-label font-medium text-muted">Role</p>
          <div className="grid grid-cols-2 border border-line">
            {(['user', 'admin'] as const).map((option) => (
              <button
                key={option}
                type="button"
                onClick={() => setNextRole(option)}
                className={`h-11 text-meta font-medium ${
                  nextRole === option ? 'bg-accent text-surface' : 'bg-surface text-muted'
                } ${option === 'admin' ? 'border-l border-line' : ''}`}
              >
                {option === 'user' ? 'Shop user' : 'Admin'}
              </button>
            ))}
          </div>
        </div>
        <ActiveToggle active={active} onChange={setActive} />
        <div className="border-t border-line pt-3">
          <SecondaryButton onClick={() => setResetting(true)}>Reset password</SecondaryButton>
        </div>
        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}

export function EditSuperadminSheet({
  id,
  username,
  isActive,
  onClose,
  onDone,
}: {
  id: string
  username: string
  isActive: boolean
  onClose: () => void
  onDone: () => void
}) {
  const [name, setName] = useState(username)
  const [active, setActive] = useState(isActive)
  const [resetting, setResetting] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api.consoleUpdateSuperadmin(id, { username: name.trim(), isActive: active })
      onDone()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  if (resetting) {
    return (
      <ResetPasswordSheet
        title={`New password for ${username}`}
        hint="The account is signed out everywhere as soon as you save."
        onClose={() => setResetting(false)}
        onSubmit={async (password) => {
          await api.consoleResetSuperadminPassword(id, password)
          onDone()
        }}
      />
    )
  }

  return (
    <Sheet
      open
      title="Edit platform account"
      onClose={onClose}
      footer={<Foot busy={busy} ready={name.trim() !== ''} label="Save changes" onCancel={onClose} onSubmit={save} />}
    >
      <div className="space-y-4">
        <Field label="Username" hint="Three or more letters, numbers, dots, dashes or underscores.">
          <TextInput value={name} onChange={(event) => setName(event.target.value)} autoCapitalize="none" autoCorrect="off" />
        </Field>
        <ActiveToggle active={active} onChange={setActive} />
        <div className="border-t border-line pt-3">
          <SecondaryButton onClick={() => setResetting(true)}>Reset password</SecondaryButton>
        </div>
        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}

function ActiveToggle({ active, onChange }: { active: boolean; onChange: (value: boolean) => void }) {
  return (
    <div>
      <p className="mb-1.5 text-label font-medium text-muted">Active</p>
      <div className="grid grid-cols-2 border border-line">
        {[true, false].map((option) => (
          <button
            key={String(option)}
            type="button"
            onClick={() => onChange(option)}
            className={`h-11 text-meta font-medium ${
              active === option ? 'bg-accent text-surface' : 'bg-surface text-muted'
            } ${option === false ? 'border-l border-line' : ''}`}
          >
            {option ? 'Active' : 'Deactivated'}
          </button>
        ))}
      </div>
    </div>
  )
}
