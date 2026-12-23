import type { Customer } from '../api'
import { Field, FooterBar, Page, PrimaryButton, TextInput, TopBar } from '../ui'

// Step one of a new order: who is it for. The address is three lines, so the
// house, the area and the city can sit on their own lines on the bill. Name,
// phone and address line 1 are required, so the button stays disabled until
// they are there.
export function CustomerStep({
  customer,
  title = 'New order',
  subtitle = 'Step 1 of 2 · Customer',
  continueLabel = 'Continue to scanning',
  onChange,
  onBack,
  onContinue,
}: {
  customer: Customer
  title?: string
  subtitle?: string
  continueLabel?: string
  onChange: (customer: Customer) => void
  onBack: () => void
  onContinue: () => void
}) {
  const ready =
    customer.name.trim() !== '' && customer.phone.trim() !== '' && customer.address1.trim() !== ''

  return (
    <Page>
      <TopBar title={title} subtitle={subtitle} onBack={onBack} />

      <main className="flex-1 px-4 pt-5 pb-32">
        <div className="space-y-5">
          <Field label="Customer name">
            <TextInput
              value={customer.name}
              onChange={(event) => onChange({ ...customer, name: event.target.value })}
              placeholder="Ramesh Kumar"
            />
          </Field>

          <Field label="Phone">
            <TextInput
              value={customer.phone}
              onChange={(event) => onChange({ ...customer, phone: event.target.value })}
              inputMode="tel"
              placeholder="98765 43210"
            />
          </Field>

          <Field label="Address line 1" hint="Required">
            <TextInput
              value={customer.address1}
              onChange={(event) => onChange({ ...customer, address1: event.target.value })}
              maxLength={125}
              placeholder="House number, street"
            />
          </Field>

          <Field label="Address line 2" hint="Optional">
            <TextInput
              value={customer.address2}
              onChange={(event) => onChange({ ...customer, address2: event.target.value })}
              maxLength={125}
              placeholder="Area or landmark"
            />
          </Field>

          <Field label="Address line 3" hint="Optional">
            <TextInput
              value={customer.address3}
              onChange={(event) => onChange({ ...customer, address3: event.target.value })}
              maxLength={125}
              placeholder="City and PIN"
            />
          </Field>
        </div>

        <p className="mt-6 border-t border-line pt-3 text-label text-muted">
          Name, phone and address line 1 go on the bill, so they cannot be skipped.
        </p>
      </main>

      <FooterBar>
        <PrimaryButton onClick={onContinue} disabled={!ready}>
          {continueLabel}
        </PrimaryButton>
      </FooterBar>
    </Page>
  )
}
