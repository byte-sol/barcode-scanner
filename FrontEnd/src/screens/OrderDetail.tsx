import { useEffect, useState } from 'react'
import { api, errorMessage } from '../api'
import type { Customer, OrderDetail as Order } from '../api'
import { timeLabel } from '../dates'
import { money } from '../money'
import {
  Chip,
  Confirm,
  ErrorNote,
  FooterBar,
  GhostButton,
  Loading,
  Page,
  SecondaryButton,
  TopBar,
} from '../ui'

// The address is stored as three lines plus the state and the PIN; the empty
// parts are left out when it is shown, so a one-line address still reads as one
// line, and the state and PIN share the last line the way they are written.
function addressLines(customer: Customer): string[] {
  const lines = [customer.address1, customer.address2, customer.address3]
    .map((line) => line.trim())
    .filter((line) => line !== '')
  const region = [customer.state.trim(), customer.pincode.trim()].filter((part) => part !== '').join(' ')
  if (region !== '') lines.push(region)
  return lines
}

// One order, read like a receipt: who it is for, what is on it, what it comes
// to, and the bill the shop's billing system wrote. The bill is never set from
// here. While it is pending the order can still be edited or deleted; once a
// bill exists the order is closed.
export function OrderDetail({
  orderId,
  refreshKey,
  onBack,
  onChanged,
  onEdit,
  onEditCustomer,
}: {
  orderId: string
  refreshKey: number
  onBack: () => void
  onChanged: (message: string) => void
  onEdit: (order: Order) => void
  onEditCustomer: (order: Order) => void
}) {
  const [loaded, setLoaded] = useState<{ key: string; order: Order } | null>(null)
  const [failure, setFailure] = useState<{ key: string; message: string } | null>(null)
  const [confirming, setConfirming] = useState(false)
  const [busy, setBusy] = useState(false)

  const key = `${orderId}|${refreshKey}`
  const loading = loaded?.key !== key
  const error = failure?.key === key ? failure.message : ''
  const order = loaded?.key === key ? loaded.order : null

  useEffect(() => {
    let live = true
    api
      .order(orderId)
      .then((detail) => {
        if (live) setLoaded({ key, order: detail })
      })
      .catch((problem) => {
        if (live) setFailure({ key, message: errorMessage(problem) })
      })
    return () => {
      live = false
    }
  }, [orderId, key])

  async function remove() {
    setBusy(true)
    try {
      await api.deleteOrder(orderId)
      onChanged('Order deleted')
    } catch (problem) {
      setFailure({ key, message: errorMessage(problem) })
      setBusy(false)
      setConfirming(false)
    }
  }

  const pending = order?.bill.status !== 'generated'

  return (
    <Page>
      <TopBar
        title={order ? `Order ${order.orderNumber}` : 'Order'}
        subtitle={order?.createdBy ? `Taken by ${order.createdBy.fullName}` : undefined}
        onBack={onBack}
      />

      <main className="flex-1 pb-28">
        {error ? (
          <div className="px-4 pt-3">
            <ErrorNote message={error} />
          </div>
        ) : null}

        {loading || !order ? (
          <Loading />
        ) : (
          <>
            <section className="px-4 pt-4">
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <p className="text-title break-words">{order.customer.name}</p>
                  <a
                    href={`tel:${order.customer.phone}`}
                    className="num mt-1 inline-block text-[1.0625rem] break-all text-accent"
                  >
                    {order.customer.phone}
                  </a>
                </div>
                {/* A bill freezes the order, customer details included, so the
                    edit is only offered while the order is still pending. */}
                {order.bill.status === 'pending' ? (
                  <GhostButton className="shrink-0" onClick={() => onEditCustomer(order)}>
                    Edit customer
                  </GhostButton>
                ) : null}
              </div>
              <div className="mt-2 max-w-[34ch] space-y-0.5 text-meta leading-relaxed text-muted">
                {addressLines(order.customer).map((line, index) => (
                  <p key={index}>{line}</p>
                ))}
                {order.customer.gstin ? (
                  <p>
                    GST <span className="num">{order.customer.gstin}</span>
                  </p>
                ) : null}
              </div>
            </section>

            <section className="mt-5 border-y border-line bg-surface">
              <ul className="divide-y divide-line">
                {order.items.map((item) => (
                  <li key={item.id} className="grid grid-cols-[1fr_auto] items-baseline gap-x-3 px-4 py-2.5">
                    <div className="min-w-0">
                      <p className="num truncate text-[0.9375rem]">{item.barcode}</p>
                      <p className="mt-0.5 text-label text-muted">
                        <span className="num">{item.quantity}</span> × <span className="num">{money(item.rate)}</span>
                      </p>
                    </div>
                    <p className="num text-[1.0625rem]">{money(item.value)}</p>
                  </li>
                ))}
              </ul>

              <div className="flex items-baseline justify-between gap-3 border-t border-line px-4 py-3.5">
                <p className="text-label text-muted">
                  <span className="num text-ink">{order.totals.itemCount}</span>{' '}
                  {order.totals.itemCount === 1 ? 'item' : 'items'} ·{' '}
                  <span className="num text-ink">{order.totals.totalQuantity}</span>{' '}
                  {order.totals.totalQuantity === 1 ? 'unit' : 'units'}
                </p>
                <p className="num text-figure font-bold">{money(order.totals.totalValue)}</p>
              </div>
            </section>

            <section className="px-4 pt-4">
              <div className="flex items-center gap-2">
                <p className="text-label text-muted">Bill</p>
                <Chip tone={pending ? 'warn' : 'good'}>{pending ? 'Pending' : 'Billed'}</Chip>
              </div>

              {pending ? (
                <p className="mt-2 max-w-[34ch] text-meta leading-relaxed text-muted">
                  The bill is written by the shop's billing software, not here.
                </p>
              ) : (
                <dl className="mt-2 divide-y divide-line border-t border-line">
                  <div className="flex items-baseline justify-between py-2.5">
                    <dt className="text-meta text-muted">Number</dt>
                    <dd className="num text-[1.0625rem]">{order.bill.number}</dd>
                  </div>
                  <div className="flex items-baseline justify-between py-2.5">
                    <dt className="text-meta text-muted">Amount</dt>
                    <dd className="num text-[1.0625rem]">{money(order.bill.amount)}</dd>
                  </div>
                </dl>
              )}
            </section>

            <p className="mt-5 px-4 text-label text-muted">
              Opened {timeLabel(order.createdAt)}
              {order.updatedAt !== order.createdAt ? ` · changed ${timeLabel(order.updatedAt)}` : ''}
            </p>
          </>
        )}
      </main>

      {order && pending ? (
        <FooterBar>
          <div className="flex gap-3">
            <SecondaryButton className="flex-1" onClick={() => onEdit(order)}>
              Edit
            </SecondaryButton>
            <SecondaryButton className="flex-1" tone="danger" onClick={() => setConfirming(true)}>
              Delete
            </SecondaryButton>
          </div>
        </FooterBar>
      ) : null}

      <Confirm
        open={confirming}
        title={`Delete order ${order?.orderNumber ?? ''}?`}
        message="The order and its items are removed for good. This cannot be undone."
        confirmLabel="Delete order"
        busy={busy}
        onConfirm={remove}
        onClose={() => setConfirming(false)}
      />
    </Page>
  )
}
