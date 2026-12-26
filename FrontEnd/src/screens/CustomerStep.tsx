import { useState } from 'react'
import type { Customer } from '../api'
import { GSTIN_EXAMPLE, gstinLooksValid } from '../gstin'
import { DEFAULT_STATE, STATES } from '../states'
import { Field, FooterBar, Page, PrimaryButton, TextInput, TopBar } from '../ui'

// Step one of a new order: who it is for. The phone number comes first, because
// that is what the assistant asks for first and what the bill needs; then the
// name and, for a customer who is a business, the GST number. Only the name and
// the phone are required and they carry a red star; the address is optional,
// three lines for the house, the area and the city, then the state and the PIN
// code on their own.
//
// The button stays disabled until the required fields are there and the GST
// number, if one is typed, looks like a GSTIN. The line above it says which one
// is missing, so a dead button is never a mystery.
export function CustomerStep({
  customer,
  title = 'New order',
  subtitle = 'Step 1 of 2 · Customer',
  continueLabel = 'Continue to scanning',
  error = '',
  busy = false,
  onChange,
  onBack,
  onContinue,
}: {
  customer: Customer
  title?: string
  subtitle?: string
  continueLabel?: string
  error?: string
  busy?: boolean
  onChange: (customer: Customer) => void
  onBack: () => void
  onContinue: () => void
}) {
  const nameMissing = customer.name.trim() === ''
  const phoneMissing = customer.phone.trim() === ''
  const gstin = customer.gstin.trim()
  const gstinWrong = gstin !== '' && !gstinLooksValid(gstin)
  const ready = !nameMissing && !phoneMissing && !gstinWrong

  const reason = gstinWrong
    ? `The GST number must be 15 characters, like ${GSTIN_EXAMPLE}.`
    : nameMissing && phoneMissing
      ? 'Enter the phone number and the customer name to continue.'
      : phoneMissing
        ? 'Enter the phone number to continue.'
        : nameMissing
          ? 'Enter the customer name to continue.'
          : ''

  return (
    <Page>
      <TopBar title={title} subtitle={subtitle} onBack={onBack} />

      <main className="flex-1 px-4 pt-5 pb-40">
        <div className="space-y-5">
          <Field label="Phone" required>
            <TextInput
              value={customer.phone}
              onChange={(event) => onChange({ ...customer, phone: event.target.value })}
              inputMode="tel"
              placeholder="98765 43210"
            />
          </Field>

          <Field label="Customer name" required>
            <TextInput
              value={customer.name}
              onChange={(event) => onChange({ ...customer, name: event.target.value })}
              placeholder="Ramesh Kumar"
            />
          </Field>

          <Field label="GST number" hint="Optional. Only for a customer who is registered.">
            <TextInput
              value={customer.gstin}
              onChange={(event) =>
                onChange({ ...customer, gstin: event.target.value.toUpperCase().replace(/\s+/g, '') })
              }
              maxLength={15}
              autoCapitalize="characters"
              autoCorrect="off"
              spellCheck={false}
              placeholder={GSTIN_EXAMPLE}
            />
          </Field>

          <div className="border-t border-line pt-5">
            <p className="mb-4 text-label font-medium text-muted">Address (optional)</p>

            <div className="space-y-5">
              <Field label="Address line 1">
                <TextInput
                  value={customer.address1}
                  onChange={(event) => onChange({ ...customer, address1: event.target.value })}
                  maxLength={125}
                  placeholder="House number, street"
                />
              </Field>

              <Field label="Address line 2">
                <TextInput
                  value={customer.address2}
                  onChange={(event) => onChange({ ...customer, address2: event.target.value })}
                  maxLength={125}
                  placeholder="Area or landmark"
                />
              </Field>

              <Field label="City">
                <TextInput
                  value={customer.address3}
                  onChange={(event) => onChange({ ...customer, address3: event.target.value })}
                  maxLength={125}
                  placeholder="Patiala"
                />
              </Field>

              <Field label="State">
                <StateField
                  value={customer.state}
                  onChange={(state) => onChange({ ...customer, state })}
                />
              </Field>

              <Field label="PIN code">
                <TextInput
                  value={customer.pincode}
                  onChange={(event) =>
                    onChange({ ...customer, pincode: event.target.value.replace(/[^0-9]/g, '') })
                  }
                  inputMode="numeric"
                  maxLength={6}
                  placeholder="147001"
                />
              </Field>
            </div>

            <p className="mt-4 text-label text-muted">
              {customer.state === DEFAULT_STATE
                ? 'Delhi unless another state is picked.'
                : 'The address goes on the bill if it is filled in.'}
            </p>
          </div>
        </div>
      </main>

      <FooterBar>
        {error ? <p className="mb-2 text-label text-danger">{error}</p> : null}
        {!ready && !error ? <p className="mb-2 text-label text-muted">{reason}</p> : null}
        <PrimaryButton onClick={onContinue} disabled={!ready || busy}>
          {continueLabel}
        </PrimaryButton>
      </FooterBar>
    </Page>
  )
}

// The state is a text field that searches the list as it is typed, because a
// dropdown of thirty-six names is a long scroll on a phone. Picking a name keeps
// it exactly as the list spells it; typing something the list does not have is
// kept as typed, so a state the shop adds later needs no change here.
function StateField({ value, onChange }: { value: string; onChange: (state: string) => void }) {
  const [open, setOpen] = useState(false)
  const query = value.trim().toLowerCase()
  const matches = query === '' ? STATES : STATES.filter((state) => state.toLowerCase().includes(query))
  const exact = STATES.includes(value.trim())
  const unmatched = value.trim() !== '' && matches.length === 0

  return (
    <div>
      <TextInput
        value={value}
        onChange={(event) => {
          onChange(event.target.value)
          setOpen(true)
        }}
        onFocus={(event) => {
          setOpen(true)
          // The list opens under the field, and the save button is pinned to the
          // bottom of the screen: bring the field up so the suggestions are not
          // behind it.
          event.currentTarget.scrollIntoView({ block: 'center' })
        }}
        onBlur={() => setOpen(false)}
        placeholder="Search or type a state"
        autoCapitalize="words"
        autoCorrect="off"
        spellCheck={false}
        role="combobox"
        aria-expanded={open && !exact && matches.length > 0}
        aria-autocomplete="list"
      />

      {/* The list sits in the flow, not over it: a list floating over the PIN
          code field below reads as that field being cut in half. */}
      {open && !exact && matches.length > 0 ? (
        <ul className="mt-1 max-h-56 w-full overflow-y-auto rounded-md border border-line bg-surface">
          {matches.slice(0, 8).map((state) => (
            <li key={state}>
              {/* onPointerDown, so the tap lands before the field loses focus. */}
              <button
                type="button"
                onPointerDown={(event) => {
                  event.preventDefault()
                  onChange(state)
                  setOpen(false)
                }}
                className="block w-full px-3 py-3 text-left text-[0.9375rem] text-ink active:bg-paper"
              >
                {state}
              </button>
            </li>
          ))}
        </ul>
      ) : null}

      {unmatched ? (
        <p className="mt-1.5 text-label text-muted">
          No state in the list matches that. It is kept as the state, exactly as typed.
        </p>
      ) : null}
    </div>
  )
}
