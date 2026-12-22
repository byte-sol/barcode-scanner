import { useEffect, useRef, useState } from 'react'
import { api, errorMessage } from '../api'
import type { Customer } from '../api'
import { Camera } from '../components/Camera'
import { clearDraft, saveDraft } from '../draft'
import type { DraftItem } from '../draft'
import { money } from '../money'
import { playScannerBeep } from '../scannerSound'
import { Field, FooterBar, GhostButton, Page, PrimaryButton, Sheet, TextInput, TopBar } from '../ui'

// Step two: the counter itself. The camera fills the barcode, the assistant
// confirms the quantity and the rate, and the three figures at the bottom are
// always on screen so nothing has to be scrolled to be checked.
export function ScanStep({
  customer,
  clientRef,
  items: initialItems,
  orderId,
  onBack,
  onSaved,
}: {
  customer: Customer
  clientRef: string
  items: DraftItem[]
  orderId?: string
  onBack: () => void
  onSaved: (orderNumber: number) => void
}) {
  const [items, setItems] = useState<DraftItem[]>(initialItems)
  const [barcode, setBarcode] = useState('')
  const [quantity, setQuantity] = useState('1')
  const [rate, setRate] = useState('')
  const [errors, setErrors] = useState<{ barcode?: string; quantity?: string; rate?: string }>({})
  const [editing, setEditing] = useState<string | null>(null)
  const [duplicate, setDuplicate] = useState<{ barcode: string; quantity: string } | null>(null)
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState('')
  const lastScan = useRef({ code: '', at: 0 })

  // A closed tab must not lose the customer and the items already scanned.
  useEffect(() => {
    if (orderId) return
    saveDraft({ clientRef, customer, items })
  }, [clientRef, customer, items, orderId])

  const totals = items.reduce(
    (sum, item) => {
      const itemQuantity = Number(item.quantity) || 0
      const itemRate = Number(item.rate) || 0
      return {
        count: sum.count + 1,
        quantity: sum.quantity + itemQuantity,
        value: sum.value + itemQuantity * itemRate,
      }
    },
    { count: 0, quantity: 0, value: 0 },
  )

  const broken = items.some(
    (item) => !item.barcode.trim() || !(Number(item.quantity) > 0) || Number(item.rate || 0) < 0,
  )
  const canSave = items.length > 0 && !broken && !saving

  function handleScan(raw: string) {
    const code = raw.trim()
    if (!code || duplicate) return
    const now = Date.now()
    // The detector fires several times a second; the same code twice in a row
    // is one scan, not four.
    if (lastScan.current.code === code && now - lastScan.current.at < 2000) return
    lastScan.current = { code, at: now }

    setBarcode(code)
    setErrors((current) => ({ ...current, barcode: undefined }))

    const existing = items.find((item) => item.barcode === code)
    if (existing) {
      setDuplicate({ barcode: code, quantity: existing.quantity })
      void playScannerBeep('duplicate').catch(() => {})
    } else {
      void playScannerBeep('success').catch(() => {})
    }
  }

  function addItem() {
    const code = barcode.trim()
    const nextQuantity = Number(quantity)
    const nextErrors: typeof errors = {}

    if (!code) nextErrors.barcode = 'Scan or type a barcode.'
    if (!quantity.trim() || !Number.isFinite(nextQuantity) || nextQuantity <= 0) {
      nextErrors.quantity = 'Quantity must be more than zero.'
    }
    if (rate.trim() !== '' && (!Number.isFinite(Number(rate)) || Number(rate) < 0)) {
      nextErrors.rate = 'Rate must be a number.'
    }
    setErrors(nextErrors)
    if (Object.keys(nextErrors).length > 0) return

    const existing = items.find((item) => item.barcode === code)
    if (existing) {
      setDuplicate({ barcode: code, quantity: String(Number(existing.quantity) + nextQuantity) })
      return
    }

    setItems((current) => [...current, { barcode: code, quantity: String(nextQuantity), rate: rate.trim() }])
    setBarcode('')
    setQuantity('1')
    setRate('')
    void playScannerBeep('success').catch(() => {})
  }

  function applyDuplicate() {
    if (!duplicate) return
    const nextQuantity = Number(duplicate.quantity)
    if (!Number.isFinite(nextQuantity) || nextQuantity <= 0) return
    setItems((current) =>
      current.map((item) =>
        item.barcode === duplicate.barcode ? { ...item, quantity: String(nextQuantity) } : item,
      ),
    )
    setDuplicate(null)
    setBarcode('')
    setQuantity('1')
    setRate('')
  }

  function updateItem(code: string, patch: Partial<DraftItem>) {
    setItems((current) => current.map((item) => (item.barcode === code ? { ...item, ...patch } : item)))
  }

  function removeItem(code: string) {
    setItems((current) => current.filter((item) => item.barcode !== code))
    setEditing(null)
  }

  async function save() {
    setSaving(true)
    setSaveError('')
    const body = {
      customer,
      items: items.map((item) => ({
        barcode: item.barcode.trim(),
        quantity: Number(item.quantity),
        rate: Number(item.rate || 0),
      })),
    }
    try {
      if (orderId) {
        const order = await api.updateOrder(orderId, body)
        onSaved(order.orderNumber)
      } else {
        const created = await api.createOrder(clientRef, body)
        clearDraft()
        onSaved(created.orderNumber)
      }
    } catch (problem) {
      setSaveError(errorMessage(problem))
      setSaving(false)
    }
  }

  return (
    <Page>
      <TopBar title={orderId ? 'Edit order' : 'Scan items'} subtitle={customer.name} onBack={onBack} />

      <main className="flex-1 pb-52">
        <Camera onScan={handleScan} />

        <section className="border-b border-line bg-surface px-4 py-4">
          <Field label="Barcode" error={errors.barcode}>
            <TextInput
              value={barcode}
              onChange={(event) => setBarcode(event.target.value)}
              inputMode="numeric"
              placeholder="Scan or type"
              autoComplete="off"
            />
          </Field>

          <div className="mt-3 flex items-end gap-3">
            <div className="w-20 shrink-0">
              <Field label="Qty" error={errors.quantity}>
                <TextInput
                  value={quantity}
                  onChange={(event) => setQuantity(event.target.value)}
                  inputMode="numeric"
                  big
                />
              </Field>
            </div>
            <div className="min-w-0 flex-1">
              <Field label="Rate" error={errors.rate}>
                <TextInput
                  value={rate}
                  onChange={(event) => setRate(event.target.value)}
                  inputMode="decimal"
                  placeholder="0.00"
                  big
                />
              </Field>
            </div>
            <button
              type="button"
              onClick={addItem}
              className="h-12 shrink-0 rounded-md bg-accent px-4 text-[0.9375rem] font-semibold text-surface active:bg-ink"
            >
              Add
            </button>
          </div>
          {errors.rate ? null : <p className="mt-1.5 text-label text-muted">Rate may be left blank, it counts as zero.</p>}
        </section>

        {items.length === 0 ? (
          <p className="px-4 py-6 text-meta text-muted">Scan the first item, or type its barcode above.</p>
        ) : (
          <ul className="divide-y divide-line border-b border-line bg-surface">
            {items.map((item) => {
              const open = editing === item.barcode
              const itemQuantity = Number(item.quantity) || 0
              const itemRate = Number(item.rate) || 0
              return (
                <li key={item.barcode}>
                  <button
                    type="button"
                    onClick={() => setEditing(open ? null : item.barcode)}
                    className="grid w-full grid-cols-[1fr_auto] items-baseline gap-x-3 px-4 py-3 text-left"
                  >
                    <span className="min-w-0">
                      <span className="num block truncate text-[0.9375rem]">{item.barcode}</span>
                      <span className="mt-0.5 block text-label text-muted">
                        <span className="num">{item.quantity}</span> × <span className="num">{money(itemRate)}</span>
                      </span>
                    </span>
                    <span className="num text-[1.0625rem] font-medium">{money(itemQuantity * itemRate)}</span>
                  </button>

                  {open ? (
                    <div className="border-t border-line bg-paper px-4 py-3">
                      <div className="flex items-end gap-3">
                        <div className="w-20 shrink-0">
                          <Field label="Qty">
                            <TextInput
                              value={item.quantity}
                              onChange={(event) => updateItem(item.barcode, { quantity: event.target.value })}
                              inputMode="numeric"
                              big
                            />
                          </Field>
                        </div>
                        <div className="min-w-0 flex-1">
                          <Field label="Rate">
                            <TextInput
                              value={item.rate}
                              onChange={(event) => updateItem(item.barcode, { rate: event.target.value })}
                              inputMode="decimal"
                              placeholder="0.00"
                              big
                            />
                          </Field>
                        </div>
                      </div>
                      {!(itemQuantity > 0) ? (
                        <p className="mt-2 text-label text-danger">Quantity must be more than zero.</p>
                      ) : null}
                      <div className="mt-2 flex items-center justify-between">
                        <GhostButton tone="danger" className="-ml-3" onClick={() => removeItem(item.barcode)}>
                          Remove item
                        </GhostButton>
                        <GhostButton className="-mr-3" onClick={() => setEditing(null)}>
                          Done
                        </GhostButton>
                      </div>
                    </div>
                  ) : null}
                </li>
              )
            })}
          </ul>
        )}
      </main>

      <FooterBar>
        <div className="mb-3 grid grid-cols-3 items-end gap-2">
          <div>
            <p className="text-label text-muted">Items</p>
            <p className="num text-[1.1875rem] font-semibold">{totals.count}</p>
          </div>
          <div>
            <p className="text-label text-muted">Qty</p>
            <p className="num text-[1.1875rem] font-semibold">{totals.quantity}</p>
          </div>
          <div className="text-right">
            <p className="text-label text-muted">Total</p>
            <p className="num text-[1.375rem] font-bold whitespace-nowrap">{money(totals.value)}</p>
          </div>
        </div>
        {saveError ? <p className="mb-2 text-label text-danger">{saveError}</p> : null}
        <PrimaryButton onClick={save} disabled={!canSave}>
          {saving ? 'Saving…' : orderId ? 'Save changes' : 'Save order'}
        </PrimaryButton>
      </FooterBar>

      <Sheet
        open={duplicate !== null}
        title="Already in this order"
        onClose={() => setDuplicate(null)}
        footer={
          <>
            <PrimaryButton onClick={applyDuplicate}>Update quantity</PrimaryButton>
            <GhostButton className="w-full" onClick={() => setDuplicate(null)}>
              Cancel
            </GhostButton>
          </>
        }
      >
        <p className="text-meta text-ink">
          <span className="num">{duplicate?.barcode}</span> is already in this order. Change how many, or cancel.
        </p>
        <div className="mt-4">
          <Field label="Quantity">
            <TextInput
              value={duplicate?.quantity ?? ''}
              onChange={(event) =>
                setDuplicate((current) => (current ? { ...current, quantity: event.target.value } : current))
              }
              inputMode="numeric"
              big
              autoFocus
            />
          </Field>
        </div>
      </Sheet>
    </Page>
  )
}
