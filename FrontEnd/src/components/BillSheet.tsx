import { useState } from 'react'
import { api, errorMessage } from '../api'
import { ErrorNote, Field, PrimaryButton, SecondaryButton, Sheet, TextInput } from '../ui'

export interface BillTarget {
  id: string
  orderNumber: number
  billNumber: string | null
  billAmount: string | null
  totalValue: string
}

// One sheet sets and later corrects the bill number and amount. The number
// comes from the shop's billing software, so nothing here invents or checks it.
export function BillSheet({
  target,
  onClose,
  onSaved,
}: {
  target: BillTarget | null
  onClose: () => void
  onSaved: () => void
}) {
  const [number, setNumber] = useState(target?.billNumber ?? '')
  const [amount, setAmount] = useState(target?.billAmount ?? target?.totalValue ?? '')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function save() {
    if (!target) return
    if (!number.trim()) {
      setError('Enter the bill number.')
      return
    }
    if (amount.trim() !== '' && !/^\d+(\.\d+)?$/.test(amount.trim())) {
      setError('Amount must be a number.')
      return
    }
    setBusy(true)
    setError('')
    try {
      await api.setBill(target.id, number.trim(), amount.trim())
      onSaved()
    } catch (problem) {
      setError(errorMessage(problem))
      setBusy(false)
    }
  }

  return (
    <Sheet
      open={target !== null}
      title={target ? `Bill for order ${target.orderNumber}` : 'Bill'}
      onClose={onClose}
      footer={
        <>
          <PrimaryButton onClick={save} disabled={busy}>
            {busy ? 'Saving…' : 'Save bill'}
          </PrimaryButton>
          <SecondaryButton onClick={onClose} disabled={busy}>
            Cancel
          </SecondaryButton>
        </>
      }
    >
      <div className="space-y-4">
        <Field label="Bill number" hint="Whatever your billing software gave this sale.">
          <TextInput
            value={number}
            onChange={(event) => setNumber(event.target.value)}
            inputMode="numeric"
            placeholder="e.g. 1042"
            autoFocus
          />
        </Field>
        <Field label="Bill amount">
          <TextInput
            value={amount}
            onChange={(event) => setAmount(event.target.value)}
            inputMode="decimal"
            placeholder="0.00"
          />
        </Field>
        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}
