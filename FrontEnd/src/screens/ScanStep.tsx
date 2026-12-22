import { useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { api, errorMessage } from '../api'
import type { Customer } from '../api'
import { Camera } from '../components/Camera'
import { clearDraft, saveDraft } from '../draft'
import type { DraftItem } from '../draft'
import { money } from '../money'
import { playScannerBeep } from '../scannerSound'
import {
  Field,
  FooterBar,
  GhostButton,
  MinusIcon,
  Page,
  PlusIcon,
  PrimaryButton,
  Sheet,
  TextInput,
  TopBar,
} from '../ui'

// How long the last-added strip stays under the camera before it goes away.
const STRIP_MS = 6000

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
  const [lastAdded, setLastAdded] = useState<{ code: string; at: number } | null>(null)
  const lastScan = useRef({ code: '', at: 0 })
  const rateRef = useRef<HTMLInputElement>(null)

  // A closed tab must not lose the customer and the items already scanned.
  useEffect(() => {
    if (orderId) return
    saveDraft({ clientRef, customer, items })
  }, [clientRef, customer, items, orderId])

  // The strip is a receipt, not a panel: it says what just went in and then
  // gets out of the way.
  useEffect(() => {
    if (!lastAdded) return
    const timer = window.setTimeout(() => setLastAdded(null), STRIP_MS)
    return () => window.clearTimeout(timer)
  }, [lastAdded])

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
  const lastAddedItem = lastAdded ? items.find((item) => item.barcode === lastAdded.code) : undefined

  // While the barcode field is empty the Qty and Rate fields are editing the
  // line that was just added, so the price lands on that line as it is typed.
  // Typing a code in that field starts a new line instead.
  function changeQuantity(value: string) {
    setQuantity(value)
    if (!barcode && lastAdded) updateItem(lastAdded.code, { quantity: value })
  }

  function changeRate(value: string) {
    setRate(value)
    if (!barcode && lastAdded) updateItem(lastAdded.code, { rate: value })
  }

  // Every code that gets into the order goes through here: a scan, Enter in the
  // barcode field, or the Add button.
  function addLine(code: string, nextQuantity: number, nextRate: string) {
    setItems((current) => [...current, { barcode: code, quantity: String(nextQuantity), rate: nextRate }])
    setBarcode('')
    setQuantity('1')
    setRate('')
    setErrors((current) => ({ ...current, barcode: undefined }))
    setLastAdded({ code, at: Date.now() })
  }

  function handleScan(raw: string) {
    const code = raw.trim()
    if (!code || duplicate) return
    const now = Date.now()
    // The detector fires several times a second; the same code twice in a row
    // is one scan, not four.
    if (lastScan.current.code === code && now - lastScan.current.at < 2000) return
    lastScan.current = { code, at: now }

    const existing = items.find((item) => item.barcode === code)
    if (existing) {
      setBarcode(code)
      setErrors((current) => ({ ...current, barcode: undefined }))
      setDuplicate({ barcode: code, quantity: existing.quantity })
      void playScannerBeep('duplicate').catch(() => {})
      return
    }

    // A code that is not in the order yet goes straight in at one, and the
    // cursor lands in Rate so the only thing left to type is the price.
    void playScannerBeep('success').catch(() => {})
    addLine(code, 1, '')
    rateRef.current?.focus()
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

    addLine(code, nextQuantity, rate.trim())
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

  function undoLastAdded(code: string) {
    removeItem(code)
    setLastAdded(null)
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
        <div className="relative">
          <Camera onScan={handleScan} hideHint={lastAddedItem !== undefined} />

          {/* Over the camera rather than under it in the flow, so the fields
              below never move while the assistant is working. */}
          {lastAddedItem ? (
            <div
              role="status"
              aria-live="polite"
              className="absolute inset-x-0 bottom-0 flex items-center gap-3 border-t border-surface/25 bg-ink px-4 py-1 text-surface"
            >
              <span className="min-w-0 flex-1 truncate text-label text-surface/75">
                Added <span className="num text-surface">{lastAddedItem.barcode}</span>
              </span>
              <span className="num shrink-0 text-meta font-semibold">
                {money((Number(lastAddedItem.quantity) || 0) * (Number(lastAddedItem.rate) || 0))}
              </span>
              <button
                type="button"
                onClick={() => undoLastAdded(lastAddedItem.barcode)}
                className="-mr-3 h-11 shrink-0 rounded-md px-3 text-meta font-semibold text-surface active:bg-surface/15"
              >
                Undo
              </button>
            </div>
          ) : null}
        </div>

        <section className="border-b border-line bg-surface px-4 py-4">
          <Field label="Barcode" error={errors.barcode}>
            <TextInput
              value={barcode}
              onChange={(event) => {
                const next = event.target.value
                setBarcode(next)
                // A typed code is a new line, so the rate field stops writing to
                // the line that was just added and starts clean.
                if (next) setRate('')
              }}
              onKeyDown={(event) => {
                if (event.key === 'Enter') {
                  event.preventDefault()
                  handleScan(barcode)
                }
              }}
              type="text"
              enterKeyHint="go"
              autoComplete="off"
              autoCorrect="off"
              autoCapitalize="off"
              spellCheck={false}
              placeholder="Scan or type"
            />
          </Field>

          <div className="mt-3 flex items-end gap-3">
            <div className="shrink-0">
              <QuantityField
                label="Qty"
                value={quantity}
                error={errors.quantity}
                onChange={changeQuantity}
              />
            </div>
            <div className="min-w-0 flex-1">
              <Field label="Rate" error={errors.rate}>
                <TextInput
                  ref={rateRef}
                  value={rate}
                  onChange={(event) => changeRate(event.target.value)}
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
                        <div className="shrink-0">
                          <QuantityField
                            label="Qty"
                            value={item.quantity}
                            onChange={(value) => updateItem(item.barcode, { quantity: value })}
                          />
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

// A quantity at the counter is one, two, three of the same packet, so it gets a
// minus and a plus a thumb can hit. The field stays typable for the odd larger
// number, and the count never goes below one.
function QuantityField({
  label,
  value,
  error,
  onChange,
}: {
  label: string
  value: string
  error?: string
  onChange: (value: string) => void
}) {
  function step(by: number) {
    const current = Number(value)
    const next = (Number.isFinite(current) && value.trim() !== '' ? current : 1) + by
    onChange(String(Math.max(1, next)))
  }

  return (
    <div>
      <span className="mb-1.5 block text-label font-medium text-muted">{label}</span>
      <div className="flex items-center gap-1.5">
        <StepButton label="One less" disabled={!(Number(value) > 1)} onClick={() => step(-1)}>
          <MinusIcon />
        </StepButton>
        <div className="w-12 shrink-0">
          <TextInput
            value={value}
            onChange={(event) => onChange(event.target.value)}
            inputMode="numeric"
            aria-label={label}
            big
            className="px-0 text-center"
          />
        </div>
        <StepButton label="One more" onClick={() => step(1)}>
          <PlusIcon />
        </StepButton>
      </div>
      {error ? <span className="mt-1 block text-label text-danger">{error}</span> : null}
    </div>
  )
}

function StepButton({
  label,
  disabled = false,
  onClick,
  children,
}: {
  label: string
  disabled?: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      aria-label={label}
      disabled={disabled}
      onClick={onClick}
      className="grid h-12 w-11 shrink-0 place-items-center rounded-md border border-line bg-surface text-ink active:bg-paper disabled:text-line"
    >
      {children}
    </button>
  )
}
