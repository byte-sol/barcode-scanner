import { useEffect, useRef, useState } from 'react'
import { api, errorMessage } from '../api'
import type { Customer } from '../api'
import { Camera } from '../components/Camera'
import type { CameraDevice } from '../components/Camera'
import { clearDraft, saveDraft } from '../draft'
import type { DraftItem } from '../draft'
import { money } from '../money'
import { playScannerBeep } from '../scannerSound'
import {
  Chip,
  Field,
  FooterBar,
  GhostButton,
  Page,
  PrimaryButton,
  QuantityField,
  SecondaryButton,
  Sheet,
  TextInput,
  TopBar,
} from '../ui'

// How long the last-added strip stays under the camera before it goes away.
const STRIP_MS = 6000

// The camera the assistant picked, kept on the device so walking between the
// customer, the scan screen and the list, or starting a new order tomorrow, does
// not put it back on the default. A phone's wide lens reads a barcode that its
// normal lens cannot, and picking it again on every order is a nuisance.
const CAMERA_KEY = 'pos.camera.v1'

// A line while it is being filled in a popup. Quantity and rate stay as the
// text that was typed, the same way the draft keeps them; they become numbers
// only when the line is committed.
type LineDraft = { barcode: string; quantity: string; rate: string }

// Which of a line's three values the edit popup should open with. Tapping the
// quantity in the list selects the quantity, tapping the rate selects the rate,
// so a change is one tap and typing instead of three taps and a hunt.
type LineField = 'barcode' | 'quantity' | 'rate'

// Step two: the counter itself. The camera reads a barcode and a popup asks for
// the quantity and the rate before anything goes on the order, so a misread
// never lands in the list. The figures at the bottom are always on screen.
export function ScanStep({
  customer,
  clientRef,
  items: initialItems,
  orderId,
  onBack,
  onEditCustomer,
  onSaved,
  onItems,
}: {
  customer: Customer
  clientRef: string
  items: DraftItem[]
  orderId?: string
  onBack: (items: DraftItem[]) => void
  onEditCustomer: (items: DraftItem[]) => void
  onSaved: (orderNumber: number) => void
  onItems: (count: number) => void
}) {
  const [items, setItems] = useState<DraftItem[]>(initialItems)
  const [barcode, setBarcode] = useState('')
  const [adding, setAdding] = useState<LineDraft | null>(null)
  const [addingError, setAddingError] = useState('')
  const [editing, setEditing] = useState<(LineDraft & { index: number; focus?: LineField }) | null>(null)
  const [editingError, setEditingError] = useState('')
  const [duplicate, setDuplicate] = useState<{ barcode: string; quantity: string; rate: string } | null>(null)
  const [duplicateError, setDuplicateError] = useState('')
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState('')
  const [lastAdded, setLastAdded] = useState<{ code: string; at: number } | null>(null)
  const [cameras, setCameras] = useState<CameraDevice[]>([])
  const [cameraId, setCameraId] = useState(() => localStorage.getItem(CAMERA_KEY) ?? '')
  const [choosingCamera, setChoosingCamera] = useState(false)
  const lastScan = useRef({ code: '', at: 0 })

  // A closed tab must not lose the customer and the items already scanned.
  useEffect(() => {
    if (orderId) return
    saveDraft({ clientRef, customer, items })
  }, [clientRef, customer, items, orderId])

  // How many lines are on the order, so going back can ask before it drops them.
  useEffect(() => {
    onItems(items.length)
  }, [items.length, onItems])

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

  // Opening a line in the edit popup, on the value that was tapped.
  function openLine(item: DraftItem, index: number, focus?: LineField) {
    setEditingError('')
    setEditing({ barcode: item.barcode, quantity: item.quantity, rate: item.rate, index, focus })
  }

  // What is wrong with a line, or an empty string when nothing is. A line may
  // not repeat a barcode already on the order, which is also what the server
  // enforces, so the popup says it before the save does.
  function lineProblem(line: LineDraft, index?: number): string {
    const code = line.barcode.trim()
    if (!code) return 'Enter the barcode.'
    const quantity = Number(line.quantity)
    if (!line.quantity.trim() || !Number.isFinite(quantity) || quantity <= 0) {
      return 'Quantity must be more than zero.'
    }
    if (line.rate.trim() !== '' && (!Number.isFinite(Number(line.rate)) || Number(line.rate) < 0)) {
      return 'Rate must be a number.'
    }
    if (items.some((item, at) => item.barcode === code && at !== index)) {
      return 'That barcode is already in this order.'
    }
    return ''
  }

  // A code is on the order already or it is not. A repeat goes to the duplicate
  // sheet, a new one opens the add popup; nothing is written either way.
  function startLine(code: string) {
    setBarcode('')
    const existing = items.find((item) => item.barcode === code)
    if (existing) {
      setDuplicateError('')
      setDuplicate({ barcode: code, quantity: existing.quantity, rate: existing.rate })
      return 'duplicate'
    }
    setAddingError('')
    setAdding({ barcode: code, quantity: '1', rate: '' })
    return 'new'
  }

  function handleScan(raw: string) {
    const code = raw.trim()
    if (!code) return
    const now = Date.now()
    // The detector fires several times a second; the same code twice in a row
    // is one scan, not four.
    if (lastScan.current.code === code && now - lastScan.current.at < 2000) return
    lastScan.current = { code, at: now }

    // A popup is already asking about a line, so the camera waits until it is
    // answered instead of stacking another one on top.
    if (adding || editing || duplicate) return

    const kind = startLine(code)
    void playScannerBeep(kind === 'duplicate' ? 'duplicate' : 'success').catch(() => {})
  }

  function addLine() {
    if (!adding) return
    const problem = lineProblem(adding)
    if (problem) {
      setAddingError(problem)
      return
    }
    const line = {
      barcode: adding.barcode.trim(),
      quantity: adding.quantity,
      rate: adding.rate.trim(),
    }
    setItems((current) => [...current, line])
    setLastAdded({ code: line.barcode, at: Date.now() })
    setAdding(null)
  }

  function saveLine() {
    if (!editing) return
    const problem = lineProblem(editing, editing.index)
    if (problem) {
      setEditingError(problem)
      return
    }
    const line = {
      barcode: editing.barcode.trim(),
      quantity: editing.quantity,
      rate: editing.rate.trim(),
    }
    setItems((current) => current.map((item, at) => (at === editing.index ? line : item)))
    setEditing(null)
  }

  function deleteLine() {
    if (!editing) return
    setItems((current) => current.filter((_, at) => at !== editing.index))
    setEditing(null)
  }

  // What is wrong with the duplicate sheet's two values, or an empty string when
  // nothing is. The quantity is the same rule as a new line; the rate is
  // prefilled here, so a blank one is a slip rather than a free line and it is
  // refused instead of quietly becoming zero.
  function duplicateProblem(line: { quantity: string; rate: string }): string {
    const quantity = Number(line.quantity)
    if (!line.quantity.trim() || !Number.isFinite(quantity) || quantity <= 0) {
      return 'Quantity must be more than zero.'
    }
    if (line.rate.trim() === '') return 'Enter the rate, or 0 for a free line.'
    if (!Number.isFinite(Number(line.rate)) || Number(line.rate) < 0) {
      return 'Rate must be a number, zero or more.'
    }
    return ''
  }

  function applyDuplicate() {
    if (!duplicate) return
    const problem = duplicateProblem(duplicate)
    if (problem) {
      setDuplicateError(problem)
      return
    }
    const nextQuantity = String(Number(duplicate.quantity))
    const nextRate = duplicate.rate.trim()
    setItems((current) =>
      current.map((item) =>
        item.barcode === duplicate.barcode ? { ...item, quantity: nextQuantity, rate: nextRate } : item,
      ),
    )
    setDuplicate(null)
    setDuplicateError('')
    setBarcode('')
  }

  function undoLastAdded(code: string) {
    setItems((current) => current.filter((item) => item.barcode !== code))
    setLastAdded(null)
  }

  function chooseCamera(id: string) {
    setCameraId(id)
    localStorage.setItem(CAMERA_KEY, id)
    setChoosingCamera(false)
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
      <TopBar
        title={orderId ? 'Edit order' : 'Scan items'}
        subtitle={customer.name}
        onBack={() => onBack(items)}
        action={
          orderId ? (
            <GhostButton tone="inverse" className="mr-1" onClick={() => onEditCustomer(items)}>
              Customer
            </GhostButton>
          ) : null
        }
      />

      <main className="flex-1 pb-52">
        <div className="relative">
          <Camera
            onScan={handleScan}
            onDevices={setCameras}
            deviceId={cameraId || undefined}
            hideHint={lastAddedItem !== undefined}
          />

          {/* One camera needs no picker; a phone with a wide and a normal lens
              does, because a small barcode only reads on one of them. */}
          {cameras.length > 1 ? (
            <button
              type="button"
              onClick={() => setChoosingCamera(true)}
              aria-haspopup="dialog"
              className="absolute top-2 right-2 max-w-[60%] truncate rounded bg-black/60 px-2 py-1.5 text-label font-medium text-white active:bg-black/80"
            >
              {cameras.find((camera) => camera.id === cameraId)?.label ?? 'Camera'}
            </button>
          ) : null}

          {/* Over the camera rather than under it in the flow, so the fields
              below never move while the assistant is working. */}
          {lastAddedItem ? (
            <div
              role="status"
              aria-live="polite"
              className="absolute inset-x-0 bottom-0 flex items-center gap-3 border-t border-surface/25 bg-ink px-4 py-1 text-surface"
            >
              <span className="flex min-w-0 flex-1 items-center gap-2">
                <Chip tone="good">Added</Chip>
                <span className="num min-w-0 truncate text-label text-surface/75">{lastAddedItem.barcode}</span>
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
          <Field label="Barcode">
            <TextInput
              value={barcode}
              onChange={(event) => setBarcode(event.target.value)}
              onKeyDown={(event) => {
                if (event.key !== 'Enter') return
                event.preventDefault()
                if (barcode.trim()) startLine(barcode.trim())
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
        </section>

        {items.length === 0 ? (
          <p className="px-4 py-6 text-meta text-muted">Scan the first item, or type its barcode above.</p>
        ) : (
          <ul className="divide-y divide-line border-b border-line bg-surface">
            {items.map((item, index) => {
              const itemQuantity = Number(item.quantity) || 0
              const itemRate = Number(item.rate) || 0
              return (
                <li key={index} className="grid grid-cols-[1fr_auto] items-baseline gap-x-3 px-4 py-2">
                  <div className="min-w-0">
                    <button
                      type="button"
                      onClick={() => openLine(item, index)}
                      className="block w-full truncate text-left"
                    >
                      <span className="num block truncate py-1 text-[0.9375rem]">{item.barcode}</span>
                    </button>
                    <span className="mt-0.5 flex items-baseline gap-1 text-label text-muted">
                      <button
                        type="button"
                        onClick={() => openLine(item, index, 'quantity')}
                        aria-label={`Quantity ${item.quantity}, change it`}
                        className="num -my-1 -ml-1 rounded px-1 py-1 active:bg-line/40"
                      >
                        {item.quantity}
                      </button>
                      <span aria-hidden="true">×</span>
                      <button
                        type="button"
                        onClick={() => openLine(item, index, 'rate')}
                        aria-label={`Rate ${money(itemRate)}, change it`}
                        className="num -my-1 rounded px-1 py-1 active:bg-line/40"
                      >
                        {money(itemRate)}
                      </button>
                    </span>
                  </div>
                  <button
                    type="button"
                    onClick={() => openLine(item, index)}
                    className="num py-1 text-[1.0625rem] font-medium active:opacity-60"
                  >
                    {money(itemQuantity * itemRate)}
                  </button>
                </li>
              )
            })}
          </ul>
        )}
      </main>

      <FooterBar>
        <div className="mb-3 grid grid-cols-3 items-end gap-2">
          <div>
            <p className="text-label text-muted">{totals.count === 1 ? 'Item' : 'Items'}</p>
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
        open={choosingCamera}
        title="Camera"
        onClose={() => setChoosingCamera(false)}
      >
        <ul className="divide-y divide-line">
          {cameras.map((camera) => (
            <li key={camera.id}>
              <button
                type="button"
                onClick={() => chooseCamera(camera.id)}
                className="flex w-full items-center justify-between gap-3 py-3.5 text-left active:bg-paper"
              >
                <span className="min-w-0 truncate text-[0.9375rem]">{camera.label}</span>
                {camera.id === cameraId ? <Chip tone="good">In use</Chip> : null}
              </button>
            </li>
          ))}
        </ul>
      </Sheet>

      <Sheet
        open={adding !== null}
        title="Add item"
        onClose={() => setAdding(null)}
        footer={
          <>
            <PrimaryButton onClick={addLine}>Add</PrimaryButton>
            <SecondaryButton onClick={() => setAdding(null)}>Cancel</SecondaryButton>
          </>
        }
      >
        {adding ? (
          <>
            <LineFields line={adding} onChange={setAdding} />
            {addingError ? <p className="mt-3 text-label text-danger">{addingError}</p> : null}
          </>
        ) : null}
      </Sheet>

      <Sheet
        open={editing !== null}
        title="Edit item"
        onClose={() => setEditing(null)}
        footer={
          <>
            <PrimaryButton onClick={saveLine}>Save</PrimaryButton>
            <div className="flex gap-3">
              <SecondaryButton className="flex-1" tone="danger" onClick={deleteLine}>
                Delete
              </SecondaryButton>
              <SecondaryButton className="flex-1" onClick={() => setEditing(null)}>
                Cancel
              </SecondaryButton>
            </div>
          </>
        }
      >
        {editing ? (
          <>
            <LineFields
              line={editing}
              focus={editing.focus}
              onChange={(line) => setEditing({ ...line, index: editing.index, focus: editing.focus })}
            />
            {editingError ? <p className="mt-3 text-label text-danger">{editingError}</p> : null}
          </>
        ) : null}
      </Sheet>

      <Sheet
        open={duplicate !== null}
        title="Already in this order"
        onClose={() => setDuplicate(null)}
        footer={
          <>
            <PrimaryButton onClick={applyDuplicate}>Update the line</PrimaryButton>
            <GhostButton className="w-full" onClick={() => setDuplicate(null)}>
              Cancel
            </GhostButton>
          </>
        }
      >
        <Chip tone="warn">Duplicate</Chip>
        <p className="mt-2 text-meta text-ink">
          <span className="num">{duplicate?.barcode}</span> is already in this order. Change how many, the
          rate, or cancel.
        </p>
        <div className="mt-4">
          <QuantityField
            label="Quantity"
            value={duplicate?.quantity ?? ''}
            onChange={(quantity) =>
              setDuplicate((current) => (current ? { ...current, quantity } : current))
            }
          />
        </div>
        <div className="mt-4">
          <Field label="Rate" hint="Tap it and the whole value is selected, so typing replaces it.">
            <TextInput
              value={duplicate?.rate ?? ''}
              onChange={(event) =>
                setDuplicate((current) => (current ? { ...current, rate: event.target.value } : current))
              }
              inputMode="decimal"
              selectOnFocus
              placeholder="0.00"
              big
            />
          </Field>
        </div>
        <div className="mt-4 flex items-baseline justify-between border-t border-line pt-3">
          <span className="text-label text-muted">Line total</span>
          <span className="num text-[1.0625rem] font-semibold">
            {money((Number(duplicate?.quantity) || 0) * (Number(duplicate?.rate) || 0))}
          </span>
        </div>
        {duplicateError ? <p className="mt-3 text-label text-danger">{duplicateError}</p> : null}
      </Sheet>
    </Page>
  )
}

// The three things a line is: the code, how many, and the rate. The add popup
// and the edit popup ask for exactly the same three, so they share this.
//
// focus is the value the popup was opened on: that field takes the cursor and
// its text is selected, so typing replaces it. Only a tap opens it this way, so
// nothing here ever pulls the keyboard up on its own.
function LineFields({
  line,
  focus,
  onChange,
}: {
  line: LineDraft
  focus?: LineField
  onChange: (line: LineDraft) => void
}) {
  const barcodeRef = useRef<HTMLInputElement>(null)
  const quantityRef = useRef<HTMLInputElement>(null)
  const rateRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (!focus) return
    const field =
      focus === 'barcode' ? barcodeRef.current : focus === 'quantity' ? quantityRef.current : rateRef.current
    if (!field) return
    field.focus()
    field.select()
  }, [focus])

  return (
    <>
      <Field label="Barcode">
        <TextInput
          ref={barcodeRef}
          value={line.barcode}
          onChange={(event) => onChange({ ...line, barcode: event.target.value })}
          selectOnFocus
          type="text"
          autoComplete="off"
          autoCorrect="off"
          autoCapitalize="off"
          spellCheck={false}
        />
      </Field>
      <div className="mt-4">
        <QuantityField
          label="Quantity"
          value={line.quantity}
          inputRef={quantityRef}
          onChange={(quantity) => onChange({ ...line, quantity })}
        />
      </div>
      <div className="mt-4">
        <Field label="Rate" hint="May be left blank, it counts as zero.">
          <TextInput
            ref={rateRef}
            value={line.rate}
            onChange={(event) => onChange({ ...line, rate: event.target.value })}
            inputMode="decimal"
            selectOnFocus
            placeholder="0.00"
            big
          />
        </Field>
      </div>
    </>
  )
}
