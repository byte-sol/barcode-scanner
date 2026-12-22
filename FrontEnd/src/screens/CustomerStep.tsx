import type { Customer } from '../api'
import { Field, FooterBar, Page, PrimaryButton, TextArea, TextInput, TopBar } from '../ui'

// Step one of a new order: who is it for. All three fields are required, so the
// button stays disabled until they are there.
export function CustomerStep({
  customer,
  onChange,
  onBack,
  onContinue,
}: {
  customer: Customer
  onChange: (customer: Customer) => void
  onBack: () => void
  onContinue: () => void
}) {
  const ready = customer.name.trim() !== '' && customer.phone.trim() !== '' && customer.address.trim() !== ''

  return (
    <Page>
      <TopBar title="New order" subtitle="Step 1 of 2 · Customer" onBack={onBack} />

      <main className="flex-1 px-4 pt-5 pb-32">
        <div className="space-y-5">
          <Field label="Customer name">
            <TextInput
              value={customer.name}
              onChange={(event) => onChange({ ...customer, name: event.target.value })}
              placeholder="Ramesh Kumar"
              autoFocus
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

          <Field label="Address">
            <TextArea
              value={customer.address}
              onChange={(event) => onChange({ ...customer, address: event.target.value })}
              rows={3}
              placeholder="House number, street, area"
            />
          </Field>
        </div>

        <p className="mt-6 border-t border-line pt-3 text-label text-muted">
          All three go on the bill, so none of them can be skipped.
        </p>
      </main>

      <FooterBar>
        <PrimaryButton onClick={onContinue} disabled={!ready}>
          Continue to scanning
        </PrimaryButton>
      </FooterBar>
    </Page>
  )
}
