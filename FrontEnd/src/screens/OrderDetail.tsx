import { useEffect, useState } from 'react'
import { api, errorMessage } from '../api'
import type { OrderDetail as Order } from '../api'
import { BillSheet } from '../components/BillSheet'
import { timeLabel } from '../dates'
import { money } from '../money'
import {
  Chip,
  Confirm,
  ErrorNote,
  FooterBar,
  Loading,
  Page,
  PrimaryButton,
  SecondaryButton,
  TopBar,
} from '../ui'

// One order, read like a receipt: who it is for, what is on it, what it comes
// to, and the bill. While the bill is pending it can still be edited or
// deleted; once billed only the bill number and amount change.
export function OrderDetail({
  orderId,
  refreshKey,
  onBack,
  onChanged,
  onEdit,
}: {
  orderId: string
  refreshKey: number
  onBack: () => void
  onChanged: (message: string) => void
  onEdit: (order: Order) => void
}) {
  const [loaded, setLoaded] = useState<{ key: string; order: Order } | null>(null)
  const [failure, setFailure] = useState<{ key: string; message: string } | null>(null)
  const [version, setVersion] = useState(0)
  const [billing, setBilling] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [busy, setBusy] = useState(false)

  const key = `${orderId}|${version}|${refreshKey}`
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
        action={
          order ? (
            <div className="pr-2">{pending ? <Chip tone="warn">Pending</Chip> : <Chip tone="good">Billed</Chip>}</div>
          ) : null
        }
      />

      <main className="flex-1 pb-40">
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
              <p className="text-title">{order.customer.name}</p>
              <a href={`tel:${order.customer.phone}`} className="num mt-1 inline-block text-[1.0625rem] text-accent">
                {order.customer.phone}
              </a>
              <p className="mt-2 max-w-[34ch] text-meta leading-relaxed text-muted">{order.customer.address}</p>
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
                  <span className="num text-ink">{order.totals.itemCount}</span> items ·{' '}
                  <span className="num text-ink">{order.totals.totalQuantity}</span> qty
                </p>
                <p className="num text-figure font-bold">{money(order.totals.totalValue)}</p>
              </div>
            </section>

            <section className="px-4 pt-4">
              <p className="text-label text-muted">Bill</p>

              {pending ? (
                <p className="mt-2 text-meta text-muted">
                  The bill number comes from your billing software. Set it with the button below.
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

      {order ? (
        <FooterBar>
          <PrimaryButton onClick={() => setBilling(true)}>{pending ? 'Set bill' : 'Update bill'}</PrimaryButton>
          {pending ? (
            <div className="mt-2 flex gap-3">
              <SecondaryButton className="flex-1" onClick={() => onEdit(order)}>
                Edit
              </SecondaryButton>
              <SecondaryButton className="flex-1" tone="danger" onClick={() => setConfirming(true)}>
                Delete
              </SecondaryButton>
            </div>
          ) : null}
        </FooterBar>
      ) : null}

      {billing && order ? (
        <BillSheet
          target={{
            id: order.id,
            orderNumber: order.orderNumber,
            billNumber: order.bill.number,
            billAmount: order.bill.amount,
            totalValue: order.totals.totalValue,
          }}
          onClose={() => setBilling(false)}
          onSaved={() => {
            setBilling(false)
            setVersion((value) => value + 1)
          }}
        />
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
