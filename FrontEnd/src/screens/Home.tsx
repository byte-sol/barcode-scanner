import { useEffect, useState } from 'react'
import { api, errorMessage } from '../api'
import type { OrderRow } from '../api'
import { BillSheet } from '../components/BillSheet'
import { dateLabel, shiftDays, todayISO } from '../dates'
import { money } from '../money'
import type { Session } from '../session'
import {
  ChevronLeft,
  ChevronRight,
  EmptyState,
  ErrorNote,
  FooterBar,
  GhostButton,
  Loading,
  Page,
  PrimaryButton,
  SecondaryButton,
} from '../ui'

// The shop's day as a ledger: one line per order, newest first, the number in
// its own gutter so the names line up and the money forms a column.
export function Home({
  session,
  notice,
  refreshKey,
  onOpenOrder,
  onNewOrder,
  onUsers,
  onSignOut,
}: {
  session: Session
  notice: string
  refreshKey: number
  onOpenOrder: (id: string) => void
  onNewOrder: () => void
  onUsers: () => void
  onSignOut: () => void
}) {
  const isAdmin = session.user.role === 'admin'
  const [date, setDate] = useState(todayISO())
  const [loaded, setLoaded] = useState<{ key: string; orders: OrderRow[] } | null>(null)
  const [failure, setFailure] = useState<{ key: string; message: string } | null>(null)
  const [picking, setPicking] = useState(false)
  const [billTarget, setBillTarget] = useState<OrderRow | null>(null)
  const [version, setVersion] = useState(0)

  // What is on screen is keyed by the day it was loaded for, so moving to
  // another date can never show the previous day's orders for a moment.
  const key = `${date}|${version}|${refreshKey}`
  const loading = loaded?.key !== key
  const error = failure?.key === key ? failure.message : ''
  const orders = loaded?.key === key ? loaded.orders : []

  useEffect(() => {
    let live = true
    // An admin sees the whole shop; a user sees only what they took.
    const request = isAdmin
      ? api.adminOrders(date).then((page) => page.orders)
      : api.dayOrders(date).then((day) => day.orders)
    request
      .then((rows) => {
        if (live) setLoaded({ key, orders: rows })
      })
      .catch((problem) => {
        if (live) setFailure({ key, message: errorMessage(problem) })
      })
    return () => {
      live = false
    }
  }, [key, isAdmin, date])

  const total = orders.reduce((sum, order) => sum + Number(order.totalValue), 0)

  return (
    <Page>
      <header className="sticky top-0 z-10 border-b border-line bg-paper">
        <div className="flex items-start justify-between gap-3 px-4 pt-4">
          <div className="min-w-0">
            <p className="truncate text-label text-muted">{session.user.companyName || 'Platform'}</p>
            <h1 className="mt-0.5 text-title">Orders</h1>
          </div>
          <GhostButton onClick={onSignOut}>Sign out</GhostButton>
        </div>

        <div className="flex items-center gap-1 pt-1 pl-2 pr-4">
            <button
              type="button"
              onClick={() => setDate(shiftDays(date, -1))}
              aria-label="Earlier day"
              className="grid h-11 w-11 place-items-center rounded-md active:bg-line/40"
            >
              <ChevronLeft />
            </button>
            <button
              type="button"
              onClick={() => setPicking((open) => !open)}
              className="h-11 px-1 text-[0.9375rem] font-medium active:bg-line/30"
            >
              {dateLabel(date)}
            </button>
            <button
              type="button"
              onClick={() => setDate(shiftDays(date, 1))}
              disabled={date >= todayISO()}
              aria-label="Later day"
              className="grid h-11 w-11 place-items-center rounded-md active:bg-line/40 disabled:text-line"
            >
              <ChevronRight />
            </button>
        </div>

        <p className="px-4 pt-1 pb-3 text-meta text-muted">
          <span className="num text-ink">{orders.length}</span> {orders.length === 1 ? 'order' : 'orders'} ·{' '}
          <span className="num text-ink">{money(total)}</span>
        </p>

        {picking ? (
          <div className="px-4 pb-3">
            <input
              type="date"
              value={date}
              max={todayISO()}
              onChange={(event) => {
                if (event.target.value) {
                  setDate(event.target.value)
                  setPicking(false)
                }
              }}
              className="h-11 w-full rounded-md border border-line bg-surface px-3 text-[0.9375rem]"
            />
          </div>
        ) : null}
      </header>

      <main className="flex-1 pb-32">
        {notice || error ? (
          <div className="space-y-2 px-4 pt-3">
            {notice ? <p className="border-l-2 border-accent py-1 pl-3 text-meta text-accent">{notice}</p> : null}
            {error ? <ErrorNote message={error} /> : null}
          </div>
        ) : null}

        {loading ? (
          <Loading />
        ) : orders.length === 0 ? (
          <div className="px-4 pt-3">
            <EmptyState
              title="No orders here yet"
              hint={date === todayISO() ? 'Start one with the button below.' : 'Nothing was billed on this day.'}
            />
          </div>
        ) : (
          <ul className="divide-y divide-line border-b border-line bg-surface">
            {orders.map((order) => (
              <li key={order.id}>
                <OrderLine
                  order={order}
                  showCreator={isAdmin}
                  onOpen={() => onOpenOrder(order.id)}
                  onBill={() => setBillTarget(order)}
                />
              </li>
            ))}
          </ul>
        )}
      </main>

      <FooterBar>
        <div className="flex gap-3">
          {isAdmin ? (
            <div className="w-24 shrink-0">
              <SecondaryButton className="px-0" onClick={onUsers}>
                Team
              </SecondaryButton>
            </div>
          ) : null}
          <PrimaryButton onClick={onNewOrder}>New order</PrimaryButton>
        </div>
      </FooterBar>

      {billTarget ? (
        <BillSheet
          key={billTarget.id}
          target={billTarget}
          onClose={() => setBillTarget(null)}
          onSaved={() => {
            setBillTarget(null)
            setVersion((value) => value + 1)
          }}
        />
      ) : null}
    </Page>
  )
}

function OrderLine({
  order,
  showCreator,
  onOpen,
  onBill,
}: {
  order: OrderRow
  showCreator: boolean
  onOpen: () => void
  onBill: () => void
}) {
  const pending = order.billStatus === 'pending'
  return (
    <div className="grid grid-cols-[1.5rem_1fr_auto] items-start gap-x-3 px-4 py-3">
      <span className="num pt-0.5 text-right text-label text-muted">{order.orderNumber}</span>

      <button type="button" onClick={onOpen} className="min-w-0 text-left">
        <span className="block truncate text-row font-medium">{order.customerName}</span>
        <span className="mt-0.5 block text-meta text-muted">
          <span className="num">{order.itemCount}</span> {order.itemCount === 1 ? 'item' : 'items'} ·{' '}
          <span className="num">{order.totalQuantity}</span> qty
          {showCreator && order.createdBy ? ` · ${order.createdBy.fullName}` : ''}
        </span>
      </button>

      <button
        type="button"
        onClick={onBill}
        aria-label={`${pending ? 'Set bill for' : 'Update bill for'} order ${order.orderNumber}`}
        className="flex min-h-11 flex-col items-end justify-center rounded-md pl-1 text-right active:bg-line/30"
      >
        <span className="num text-[1.0625rem] font-semibold">{money(order.totalValue)}</span>
        <span className={`mt-0.5 text-label ${pending ? 'text-accent' : 'text-ink'}`}>
          {pending ? 'Set bill' : `Bill ${order.billNumber}`}
        </span>
      </button>
    </div>
  )
}
