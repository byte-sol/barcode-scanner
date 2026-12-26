import { useEffect, useState } from 'react'
import { api, errorMessage } from '../api'
import type { OrderRow } from '../api'
import { dateLabel, shiftDays, timeLabel, todayISO } from '../dates'
import { money } from '../money'
import type { Session } from '../session'
import {
  ChevronLeft,
  ChevronRight,
  Chip,
  EmptyState,
  ErrorNote,
  FooterBar,
  GhostButton,
  Loading,
  Page,
  PrimaryButton,
  SecondaryButton,
} from '../ui'

// How many orders one request brings back for an admin. The API caps a page at
// 200; 100 keeps the first paint light on a cheap phone.
const PAGE_SIZE = 100

interface Loaded {
  key: string
  orders: OrderRow[]
  count: number
  totalQuantity: number
  totalValue: string
}

// The shop's day as a ledger: one line per order, newest first, the number in
// its own gutter so the names line up and the money forms a column. The bill is
// written by the shop's billing system, so it is shown here but never set here.
export function Home({
  session,
  notice,
  refreshKey,
  onOpenOrder,
  onNewOrder,
  onUsers,
  onPassword,
  onSignOut,
}: {
  session: Session
  notice: string
  refreshKey: number
  onOpenOrder: (id: string) => void
  onNewOrder: () => void
  onUsers: () => void
  onPassword: () => void
  onSignOut: () => void
}) {
  const isAdmin = session.user.role === 'admin'
  const [date, setDate] = useState(todayISO())
  const [loaded, setLoaded] = useState<Loaded | null>(null)
  const [failure, setFailure] = useState<{ key: string; message: string } | null>(null)
  const [picking, setPicking] = useState(false)
  const [more, setMore] = useState<{ key: string; busy: boolean; error: string }>({
    key: '',
    busy: false,
    error: '',
  })

  // What is on screen is keyed by the day it was loaded for, so moving to
  // another date can never show the previous day's orders for a moment.
  const key = `${date}|${refreshKey}`
  const loading = loaded?.key !== key
  const error = failure?.key === key ? failure.message : ''
  const orders = loaded?.key === key ? loaded.orders : []
  const count = loaded?.key === key ? loaded.count : 0
  const totalQuantity = loaded?.key === key ? loaded.totalQuantity : 0
  const totalValue = loaded?.key === key ? loaded.totalValue : '0.00'

  useEffect(() => {
    let live = true
    // An admin sees the whole shop a page at a time; a user sees only what they
    // took. Both answers carry the day's own count, quantity and value, so the
    // strip under the date is the same for either of them.
    const request = isAdmin
      ? api.adminOrders(date, 1, PAGE_SIZE).then((page) => ({
          orders: page.orders,
          count: page.total,
          totalQuantity: page.totals.totalQuantity,
          totalValue: page.totals.totalValue,
        }))
      : api.dayOrders(date).then((day) => ({
          orders: day.orders,
          count: day.totals.orders,
          totalQuantity: day.totals.totalQuantity,
          totalValue: day.totals.totalValue,
        }))
    request
      .then((page) => {
        if (live) {
          setLoaded({ key, ...page })
          setMore({ key, busy: false, error: '' })
        }
      })
      .catch((problem) => {
        if (live) setFailure({ key, message: errorMessage(problem) })
      })
    return () => {
      live = false
    }
  }, [key, isAdmin, date])

  async function loadMore() {
    if (!isAdmin || loading) return
    const next = Math.floor(orders.length / PAGE_SIZE) + 1
    setMore({ key, busy: true, error: '' })
    try {
      const page = await api.adminOrders(date, next, PAGE_SIZE)
      setLoaded((current) =>
        current && current.key === key
          ? {
              ...current,
              orders: [...current.orders, ...page.orders],
              count: page.total,
              totalQuantity: page.totals.totalQuantity,
              totalValue: page.totals.totalValue,
            }
          : current,
      )
      setMore({ key, busy: false, error: '' })
    } catch (problem) {
      setMore({ key, busy: false, error: errorMessage(problem) })
    }
  }

  const remaining = count - orders.length
  const moreError = more.key === key ? more.error : ''
  const loadingMore = more.key === key && more.busy

  return (
    <Page>
      <header className="sticky top-0 z-10 border-b border-accent bg-accent text-surface">
        <div className="flex items-start justify-between gap-3 px-4 pt-4">
          <div className="min-w-0">
            <p className="truncate text-[0.9375rem] leading-tight font-medium text-surface/80">
              {session.user.companyName || 'Platform'}
            </p>
            <h1 className="mt-1 text-title">Orders</h1>
          </div>
          <div className="flex shrink-0 items-center gap-1">
            <GhostButton tone="inverse" onClick={onPassword}>
              Password
            </GhostButton>
            <GhostButton tone="inverse" onClick={onSignOut}>
              Sign out
            </GhostButton>
          </div>
        </div>

        <div className="flex items-center gap-1 pt-1 pl-2 pr-4">
          <button
            type="button"
            onClick={() => setDate(shiftDays(date, -1))}
            aria-label="Earlier day"
            className="grid h-11 w-11 place-items-center rounded-md text-surface active:bg-surface/15"
          >
            <ChevronLeft />
          </button>
          <button
            type="button"
            onClick={() => setPicking((open) => !open)}
            className="h-11 rounded-md px-1 text-[0.9375rem] font-medium text-surface active:bg-surface/15"
          >
            {dateLabel(date)}
          </button>
          <button
            type="button"
            onClick={() => setDate(shiftDays(date, 1))}
            disabled={date >= todayISO()}
            aria-label="Later day"
            className="grid h-11 w-11 place-items-center rounded-md text-surface active:bg-surface/15 disabled:text-surface/40"
          >
            <ChevronRight />
          </button>
        </div>

        <p className="px-4 pt-1 pb-3 text-meta text-surface/80">
          {loading ? (
            'Loading…'
          ) : (
            <>
              <span className="num text-surface">{count}</span> {count === 1 ? 'order' : 'orders'}
              {' · '}
              <span className="num text-surface">{totalQuantity}</span> {totalQuantity === 1 ? 'item' : 'items'}
              {' · '}
              <span className="num text-surface">{money(totalValue)}</span>
            </>
          )}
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
              className="h-11 w-full rounded-md border border-accent/30 bg-surface px-3 text-[0.9375rem] text-ink"
            />
          </div>
        ) : null}
      </header>

      <main className="flex-1 pb-32">
        {notice || error ? (
          <div className="space-y-2 px-4 pt-3">
            {notice ? (
              <p className="border-l-2 border-accent bg-accent-soft py-1.5 pr-2 pl-3 text-meta text-accent">{notice}</p>
            ) : null}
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
          <>
            {/* The columns have names, so a number is never read as a quantity.
                The order number and the amount have a width of their own: 56px
                holds a six-figure order number, 128px holds an amount up to
                about a crore. The customer's name and the line under it take
                what is left and shorten with an ellipsis, so no name and no
                quantity can move the money or wrap the row. */}
            <div className="grid grid-cols-[3.5rem_1fr_8rem] items-baseline gap-x-3 border-b border-line px-4 pt-3 pb-1.5 text-label text-muted">
              <span className="text-right">Order</span>
              <span>Customer</span>
              <span className="text-right">Amount</span>
            </div>
            <ul className="divide-y divide-line border-b border-line bg-surface">
              {orders.map((order) => (
                <li key={order.id}>
                  {/* Who took the order only matters when it was somebody else:
                      in a one-person shop every row would repeat the same name
                      and take room the customer's name needs. */}
                  <OrderLine
                    order={order}
                    showCreator={isAdmin && order.createdBy?.id !== session.user.id}
                    onOpen={() => onOpenOrder(order.id)}
                  />
                </li>
              ))}
            </ul>
          </>
        )}

        {!loading && remaining > 0 ? (
          <div className="border-b border-line bg-surface px-4 py-3">
            <button
              type="button"
              onClick={loadMore}
              disabled={loadingMore}
              className="h-12 w-full rounded-md border border-line text-[0.9375rem] font-medium disabled:text-muted"
            >
              {loadingMore ? 'Loading…' : `Load ${Math.min(remaining, PAGE_SIZE)} more`}
            </button>
            <p className="mt-2 text-center text-label text-muted">
              Showing <span className="num text-ink">{orders.length}</span> of{' '}
              <span className="num text-ink">{count}</span>
            </p>
            {moreError ? <ErrorNote message={moreError} /> : null}
          </div>
        ) : null}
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
    </Page>
  )
}

function OrderLine({
  order,
  showCreator,
  onOpen,
}: {
  order: OrderRow
  showCreator: boolean
  onOpen: () => void
}) {
  const pending = order.billStatus === 'pending'
  return (
    <button
      type="button"
      onClick={onOpen}
      className="grid w-full grid-cols-[3.5rem_1fr_8rem] items-start gap-x-3 px-4 py-3 text-left active:bg-line/30"
    >
      <span className="num overflow-hidden pt-0.5 text-right text-label text-ellipsis whitespace-nowrap text-muted">
        {order.orderNumber}
      </span>

      <span className="min-w-0">
        <span className="block truncate text-row font-medium">{order.customerName}</span>
        {/* One line, always. A long name or a long creator name shortens with
            an ellipsis here rather than growing the row or pushing the money. */}
        <span className="mt-0.5 block truncate text-meta text-muted">
          <span className="num">{timeLabel(order.createdAt)}</span> ·{' '}
          <span className="num">{order.itemCount}</span> {order.itemCount === 1 ? 'item' : 'items'}
          {showCreator && order.createdBy ? ` · ${order.createdBy.fullName}` : ''}
        </span>
      </span>

      <span className="flex min-w-0 flex-col items-end text-right">
        <span className="num w-full overflow-hidden text-[1rem] font-semibold text-ellipsis whitespace-nowrap">
          {money(order.totalValue)}
        </span>
        <span className="mt-1 flex w-full justify-end overflow-hidden">
          <Chip tone={pending ? 'warn' : 'good'}>{pending ? 'Bill pending' : `Bill ${order.billNumber}`}</Chip>
        </span>
      </span>
    </button>
  )
}
