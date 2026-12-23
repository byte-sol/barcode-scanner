import type { Customer } from '../api'
import { DEFAULT_STATE, STATES } from '../states'
import { Field, FooterBar, Page, PrimaryButton, Select, TextInput, TopBar } from '../ui'

// Step one of a new order: who it is for. Only the name and the phone are
// required and they carry a red star; the address is optional, three lines for
// the house, the area and the city, then the state and the PIN code on their
// own. The button stays disabled until the two required fields are there, and
// the line above it says which one is missing, so a dead button is never a
// mystery.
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
  const ready = !nameMissing && !phoneMissing

  const reason =
    nameMissing && phoneMissing
      ? 'Enter the customer name and the phone number to continue.'
      : nameMissing
        ? 'Enter the customer name to continue.'
        : phoneMissing
          ? 'Add the phone number to continue.'
          : ''

  // A state saved before the list changed, or one the shop adds later, still
  // shows: it is offered next to the list instead of being silently dropped.
  const stateOptions = customer.state !== '' && !STATES.includes(customer.state)
    ? [customer.state, ...STATES]
    : STATES

  return (
    <Page>
      <TopBar title={title} subtitle={subtitle} onBack={onBack} />

      <main className="flex-1 px-4 pt-5 pb-40">
        <div className="space-y-5">
          <Field label="Customer name" required>
            <TextInput
              value={customer.name}
              onChange={(event) => onChange({ ...customer, name: event.target.value })}
              placeholder="Ramesh Kumar"
            />
          </Field>

          <Field label="Phone" required>
            <TextInput
              value={customer.phone}
              onChange={(event) => onChange({ ...customer, phone: event.target.value })}
              inputMode="tel"
              placeholder="98765 43210"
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
                <Select
                  value={customer.state}
                  onChange={(event) => onChange({ ...customer, state: event.target.value })}
                >
                  <option value="">Not set</option>
                  {stateOptions.map((state) => (
                    <option key={state} value={state}>
                      {state}
                    </option>
                  ))}
                </Select>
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
