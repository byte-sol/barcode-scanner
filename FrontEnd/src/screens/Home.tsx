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

// The shop's day: every order taken on the chosen date, newest first, with the
// two things the counter needs at a glance, the total and the bill state.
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
  const [scope, setScope] = useState<'all' | 'mine'>('all')
  const [loaded, setLoaded] = useState<{ key: string; orders: OrderRow[] } | null>(null)
  const [failure, setFailure] = useState<{ key: string; message: string } | null>(null)
  const [picking, setPicking] = useState(false)
  const [billTarget, setBillTarget] = useState<OrderRow | null>(null)
  const [version, setVersion] = useState(0)

  // What is on screen is keyed by the day it was loaded for, so moving to
  // another date can never show the previous day's orders for a moment.
  const key = `${date}|${scope}|${version}|${refreshKey}`
  const loading = loaded?.key !== key
  const error = failure?.key === key ? failure.message : ''
  const orders = loaded?.key === key ? loaded.orders : []

  useEffect(() => {
    let live = true
    const request =
      isAdmin && scope === 'all'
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
  }, [key, isAdmin, date, scope])

  const total = orders.reduce((sum, order) => sum + Number(order.totalValue), 0)

  return (
    <Page>
      <header className="sticky top-0 z-10 border-b border-line bg-paper/95 backdrop-blur">
        <div className="flex items-center justify-between gap-2 px-4 pt-3">
          <div className="min-w-0">
            <p className="truncate text-xs font-medium tracking-wide text-muted uppercase">
              {session.user.companyName || 'Platform'}
            </p>
            <h1 className="text-xl leading-tight font-semibold">Orders</h1>
          </div>
          <GhostButton onClick={onSignOut}>Sign out</GhostButton>
        </div>

        <div className="flex items-center gap-1 px-2 pt-1">
          <button
            type="button"
            onClick={() => setDate(shiftDays(date, -1))}
            aria-label="Earlier day"
            className="grid h-11 w-11 place-items-center rounded-full active:bg-line"
          >
            <ChevronLeft />
          </button>
          <button
            type="button"
            onClick={() => setPicking((open) => !open)}
            className="h-11 flex-1 rounded-xl text-base font-medium active:bg-line"
          >
            {dateLabel(date)}
          </button>
          <button
            type="button"
            onClick={() => setDate(shiftDays(date, 1))}
            disabled={date >= todayISO()}
            aria-label="Later day"
            className="grid h-11 w-11 place-items-center rounded-full text-ink active:bg-line disabled:text-line"
          >
            <ChevronRight />
          </button>
        </div>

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
              className="h-12 w-full rounded-xl border border-line bg-surface px-3 text-base"
            />
          </div>
        ) : null}

        <div className="flex items-center justify-between gap-3 px-4 pb-3">
          <p className="text-sm text-muted">
            {orders.length} {orders.length === 1 ? 'order' : 'orders'} · {money(total)}
          </p>
          {isAdmin ? (
            <div className="flex rounded-full bg-surface p-1">
              {(['all', 'mine'] as const).map((option) => (
                <button
                  key={option}
                  type="button"
                  onClick={() => setScope(option)}
                  className={`h-9 rounded-full px-3 text-xs font-medium ${
                    scope === option ? 'bg-ink text-white' : 'text-muted'
                  }`}
                >
                  {option === 'all' ? 'Everyone' : 'Mine'}
                </button>
              ))}
            </div>
          ) : null}
        </div>
      </header>

      <main className="flex-1 space-y-3 px-4 pt-3 pb-36">
        {notice ? (
          <p className="rounded-xl bg-accent-soft px-4 py-3 text-sm font-medium text-accent-ink">{notice}</p>
        ) : null}
        {error ? <ErrorNote message={error} /> : null}

        {loading ? (
          <Loading />
        ) : orders.length === 0 ? (
          <EmptyState
            title="No orders here yet"
            hint={date === todayISO() ? 'Start one with the button below.' : 'Nothing was billed on this day.'}
          />
        ) : (
          <ul className="space-y-3">
            {orders.map((order) => (
              <li key={order.id}>
                <OrderCard
                  order={order}
                  showCreator={isAdmin && scope === 'all'}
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

function OrderCard({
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
    <div className="rounded-2xl bg-surface">
      <div className="flex items-start gap-2 p-4">
        <button type="button" onClick={onOpen} className="min-w-0 flex-1 text-left">
          <p className="truncate text-xs font-medium text-muted">
            Order {order.orderNumber}
            {showCreator && order.createdBy ? ` · ${order.createdBy.fullName}` : ''}
          </p>
          <p className="mt-0.5 truncate text-lg leading-tight font-semibold">{order.customerName}</p>
          <p className="mt-1 text-sm text-muted">
            {order.itemCount} {order.itemCount === 1 ? 'item' : 'items'} · {order.totalQuantity} qty
          </p>
        </button>
        <div className="flex shrink-0 flex-col items-end gap-2">
          <p className="text-xl font-semibold tabular-nums">{money(order.totalValue)}</p>
          <button
            type="button"
            onClick={onBill}
            className={`min-h-11 rounded-full px-3 text-xs font-medium ${
              pending ? 'bg-warn-soft text-warn' : 'bg-accent-soft text-accent-ink'
            }`}
          >
            {pending ? 'Set bill' : `Bill ${order.billNumber}`}
          </button>
        </div>
      </div>
    </div>
  )
}
