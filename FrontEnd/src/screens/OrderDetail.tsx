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

// One order, read only. The bill is set here too, and while the order has no
// bill it can still be edited or deleted.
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

      <main className="flex-1 space-y-3 px-4 pt-3 pb-40">
        {error ? <ErrorNote message={error} /> : null}
        {loading || !order ? (
          <Loading />
        ) : (
          <>
            <section className="rounded-2xl bg-surface p-4">
              <p className="text-xl leading-tight font-semibold">{order.customer.name}</p>
              <a href={`tel:${order.customer.phone}`} className="mt-1 block text-base text-accent">
                {order.customer.phone}
              </a>
              <p className="mt-2 text-sm leading-relaxed text-muted">{order.customer.address}</p>
            </section>

            <section className="rounded-2xl bg-surface">
              <ul>
                {order.items.map((item, index) => (
                  <li
                    key={item.id}
                    className={`flex items-center gap-3 px-4 py-3 ${index > 0 ? 'border-t border-line' : ''}`}
                  >
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-base font-medium">{item.barcode}</p>
                      <p className="text-sm text-muted">
                        {item.quantity} × {money(item.rate)}
                      </p>
                    </div>
                    <p className="shrink-0 font-semibold tabular-nums">{money(item.value)}</p>
                  </li>
                ))}
              </ul>
              <div className="flex items-center justify-between border-t border-line px-4 py-4">
                <p className="text-sm text-muted">
                  {order.totals.itemCount} items · {order.totals.totalQuantity} qty
                </p>
                <p className="text-2xl font-semibold tabular-nums">{money(order.totals.totalValue)}</p>
              </div>
            </section>

            <section className="rounded-2xl bg-surface p-4">
              <p className="text-xs font-medium tracking-wide text-muted uppercase">Bill</p>
              {pending ? (
                <p className="mt-2 text-sm text-muted">
                  The bill number comes from your billing software. Set it with the button below.
                </p>
              ) : (
                <dl className="mt-3 space-y-2">
                  <div className="flex items-baseline justify-between">
                    <dt className="text-sm text-muted">Number</dt>
                    <dd className="text-base font-medium">{order.bill.number}</dd>
                  </div>
                  <div className="flex items-baseline justify-between">
                    <dt className="text-sm text-muted">Amount</dt>
                    <dd className="text-base font-medium tabular-nums">{money(order.bill.amount)}</dd>
                  </div>
                </dl>
              )}
            </section>

            <p className="px-1 text-xs text-muted">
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
