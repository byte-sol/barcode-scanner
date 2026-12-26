import { useEffect, useState } from 'react'
import { api, errorMessage, setToken } from './api'
import type { Customer } from './api'
import { clearDraft, draftHasContent, emptyCustomer, loadDraft, newClientRef, saveDraft } from './draft'
import type { Draft, DraftItem } from './draft'
import { useRouter } from './router'
import { clearSession, loadSession, saveSession } from './session'
import type { Session } from './session'
import { AdminUsers } from './screens/AdminUsers'
import { ChangePassword } from './screens/ChangePassword'
import { CustomerStep } from './screens/CustomerStep'
import { Home } from './screens/Home'
import { Login } from './screens/Login'
import { OrderDetail } from './screens/OrderDetail'
import { ScanStep } from './screens/ScanStep'
import { Tables } from './screens/Tables'
import { PrimaryButton, SecondaryButton, Sheet } from './ui'

// One screen at a time, and every screen has a path, so the phone's back button
// walks back through the app instead of closing it. The route carries the data a
// screen needs (the items already scanned, say); the path is what a reload or a
// shared link can say on its own, and routeFromPath rebuilds from the URL and the
// saved draft what the route object held.
//
// The items travel with the customer step, so going back to change a name and
// then forward again to scanning lands on the same list. On an order that
// already exists (orderId) the customer step is a detour from the scan screen
// rather than the first step of a new order.
type Route =
  | { name: 'home' }
  | { name: 'tables' }
  | { name: 'order'; id: string }
  | { name: 'customer'; clientRef: string; customer: Customer; items: DraftItem[]; orderId?: string }
  | { name: 'scan'; clientRef: string; customer: Customer; items: DraftItem[]; orderId?: string }
  | { name: 'customerDetails'; orderId: string; customer: Customer }
  | { name: 'password' }
  | { name: 'users' }

const HOME: Route = { name: 'home' }
const TABLES: Route = { name: 'tables' }

// The path a route lives at. Every screen has one, so a link can be sent and a
// reload lands where it was.
function pathOf(route: Route): string {
  switch (route.name) {
    case 'home':
      return '/'
    case 'tables':
      return '/tables'
    case 'order':
      return `/orders/${route.id}`
    case 'customer':
      return route.orderId ? `/orders/${route.orderId}/customer` : '/orders/new'
    case 'scan':
      return route.orderId ? `/orders/${route.orderId}/items` : '/orders/new/items'
    case 'customerDetails':
      return `/orders/${route.orderId}/customer`
    case 'password':
      return '/password'
    case 'users':
      return '/users'
  }
}

// The order being typed on this phone, from the draft. A reload on the customer
// step or the scan screen comes back to the same order.
function draftRoute(): Route {
  const draft = loadDraft()
  return {
    name: 'customer',
    clientRef: draft?.clientRef ?? newClientRef(),
    customer: draft?.customer ?? emptyCustomer(),
    items: draft?.items ?? [],
  }
}

// What a URL can say on its own. Editing an order's items or its customer is a
// detour from the order's own screen, so those two paths fall back to the order:
// a reload cannot resume a half-finished edit, and the order is the honest place
// to land.
function routeFromPath(path: string): Route | null {
  const clean = path.replace(/\/+$/, '') || '/'
  if (clean === '/') return HOME
  if (clean === '/tables') return TABLES
  if (clean === '/password') return { name: 'password' }
  if (clean === '/users') return { name: 'users' }
  if (clean === '/orders/new') return draftRoute()
  if (clean === '/orders/new/items') {
    const draft = loadDraft()
    if (draft && draftHasContent(draft)) {
      return { name: 'scan', clientRef: draft.clientRef, customer: draft.customer, items: draft.items }
    }
    return draftRoute()
  }
  const order = /^\/orders\/([^/]+)(?:\/.*)?$/.exec(clean)
  if (order) return { name: 'order', id: order[1] }
  return null
}

export default function App() {
  const [session, setSession] = useState<Session | null>(() => {
    const stored = loadSession()
    if (stored) setToken(stored.token)
    return stored
  })
  const router = useRouter<Route>({ pathOf, fromPath: routeFromPath, fallback: HOME })
  const route = router.route
  const [notice, setNotice] = useState('')
  const [refreshKey, setRefreshKey] = useState(0)
  const [restoring, setRestoring] = useState<Draft | null>(null)
  // How many lines the scan screen is holding, so going back can ask before it
  // drops them.
  const [scanItems, setScanItems] = useState(0)

  function signOut() {
    clearDraft()
    clearSession()
    setToken(null)
    setSession(null)
    setNotice('')
    router.navigate(HOME, 'replace')
  }

  // A stored token can die while the app is closed, so the first request after
  // opening it decides whether the session is still good.
  useEffect(() => {
    if (!session) return
    api
      .me()
      .then((answer) => {
        const next = { token: session.token, user: answer.user }
        saveSession(next)
        setSession(next)
      })
      .catch(() => {})
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    const handler = () => signOut()
    window.addEventListener('pos:unauthorized', handler)
    return () => window.removeEventListener('pos:unauthorized', handler)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(''), 4000)
    return () => window.clearTimeout(timer)
  }, [notice])

  // A back that would leave the scan screen with lines on it asks first. The
  // question is a guard, not a rule: nothing is thrown away, and the draft on
  // the phone still has the order if the answer is yes.
  useEffect(() => {
    router.setLeaveGuard(() => route.name === 'scan' && scanItems > 0)
  }, [router, route.name, scanItems])

  // A screen the signed-in role cannot open goes back to the one it can.
  useEffect(() => {
    if (!session) return
    if (session.user.role === 'superadmin') {
      if (route.name !== 'tables') router.navigate(TABLES, 'replace')
      return
    }
    if (route.name === 'tables' || (route.name === 'users' && session.user.role !== 'admin')) {
      router.navigate(HOME, 'replace')
    }
  }, [router, route.name, session])

  if (!session) {
    return (
      <Login
        onSignedIn={(next) => {
          setToken(next.token)
          setSession(next)
          router.navigate(next.user.role === 'superadmin' ? TABLES : HOME, 'replace')
        }}
      />
    )
  }

  function startNewOrder() {
    const draft = loadDraft()
    if (draft && draftHasContent(draft)) {
      setRestoring(draft)
      return
    }
    clearDraft()
    router.navigate({ name: 'customer', clientRef: newClientRef(), customer: emptyCustomer(), items: [] })
  }

  function orderSaved(orderNumber: number) {
    setRefreshKey((value) => value + 1)
    setNotice(`Order ${orderNumber} saved`)
    router.navigate(HOME, 'replace')
  }

  // The screen for the route, and the sheets that belong to the app rather than
  // to one screen.
  function screen() {
    if (session!.user.role === 'superadmin') {
      return <Tables onSignOut={signOut} />
    }

    if (route.name === 'order') {
      return (
        <OrderDetail
          orderId={route.id}
          refreshKey={refreshKey}
          onBack={() => router.navigate(HOME, 'replace')}
          onChanged={(message) => {
            setRefreshKey((value) => value + 1)
            if (message) setNotice(message)
            router.navigate(HOME, 'replace')
          }}
          onEditCustomer={(order) =>
            router.navigate({ name: 'customerDetails', orderId: order.id, customer: order.customer })
          }
          onEdit={(order) =>
            router.navigate({
              name: 'scan',
              clientRef: order.clientRef,
              customer: order.customer,
              items: order.items.map((item) => ({
                barcode: item.barcode,
                quantity: String(item.quantity),
                rate: item.rate,
              })),
              orderId: order.id,
            })
          }
        />
      )
    }

    if (route.name === 'users') {
      return <AdminUsers onBack={() => router.navigate(HOME, 'replace')} />
    }

    if (route.name === 'password') {
      return (
        <ChangePassword
          username={session!.user.username}
          onBack={() => router.navigate(HOME, 'replace')}
          onChanged={(token) => {
            // The answer carries a fresh token, because the change signs out every
            // other device: this one takes the new one and stays where it is.
            const next = { token, user: session!.user }
            setToken(token)
            saveSession(next)
            setSession(next)
            setNotice('Password changed')
            router.navigate(HOME, 'replace')
          }}
        />
      )
    }

    if (route.name === 'customerDetails') {
      return (
        <CustomerDetails
          orderId={route.orderId}
          customer={route.customer}
          onBack={() => router.navigate({ name: 'order', id: route.orderId }, 'replace')}
          onSaved={() => {
            setRefreshKey((value) => value + 1)
            setNotice('Customer details updated')
            router.navigate({ name: 'order', id: route.orderId }, 'replace')
          }}
        />
      )
    }

    if (route.name === 'customer') {
      // Editing an existing order: the same fields, reached from the scan screen
      // and going back to it, because the order is only saved from there.
      const editingOrder = route.orderId !== undefined
      return (
        <CustomerStep
          customer={route.customer}
          title={editingOrder ? 'Customer' : 'New order'}
          subtitle={editingOrder ? 'Order details' : 'Step 1 of 2 · Customer'}
          continueLabel={editingOrder ? 'Back to items' : 'Continue to scanning'}
          onChange={(customer) => {
            // A draft only exists for a new order; an edit keeps its items in the
            // route instead, so nothing is written over them here.
            if (!editingOrder) saveDraft({ clientRef: route.clientRef, customer, items: route.items })
            router.navigate({ ...route, customer }, 'replace')
          }}
          onBack={() => {
            if (editingOrder) {
              router.navigate({
                name: 'scan',
                clientRef: route.clientRef,
                customer: route.customer,
                items: route.items,
                orderId: route.orderId,
              })
              return
            }
            router.leave(HOME)
          }}
          onContinue={() =>
            router.navigate({
              name: 'scan',
              clientRef: route.clientRef,
              customer: route.customer,
              items: route.items,
              orderId: route.orderId,
            })
          }
        />
      )
    }

    if (route.name === 'scan') {
      return (
        <ScanStep
          customer={route.customer}
          clientRef={route.clientRef}
          items={route.items}
          orderId={route.orderId}
          onItems={setScanItems}
          onBack={(items) =>
            route.orderId
              ? router.leave({ name: 'order', id: route.orderId })
              : router.leave({
                  name: 'customer',
                  clientRef: route.clientRef,
                  customer: route.customer,
                  items,
                })
          }
          onEditCustomer={(items) =>
            router.navigate({
              name: 'customer',
              clientRef: route.clientRef,
              customer: route.customer,
              items,
              orderId: route.orderId,
            })
          }
          onSaved={(orderNumber) => {
            // An edit came from the order's own screen, so it goes back there; a
            // new order goes back to the day's list.
            if (route.orderId) {
              setRefreshKey((value) => value + 1)
              setNotice(`Order ${orderNumber} updated`)
              router.navigate({ name: 'order', id: route.orderId }, 'replace')
              return
            }
            orderSaved(orderNumber)
          }}
        />
      )
    }

    return (
      <Home
        session={session!}
        notice={notice}
        refreshKey={refreshKey}
        onOpenOrder={(id) => router.navigate({ name: 'order', id })}
        onNewOrder={startNewOrder}
        onUsers={() => router.navigate({ name: 'users' })}
        onPassword={() => router.navigate({ name: 'password' })}
        onSignOut={signOut}
      />
    )
  }

  return (
    <>
      {screen()}

      <Sheet
        open={restoring !== null}
        title="You have an unsaved order"
        onClose={() => setRestoring(null)}
        footer={
          <>
            <PrimaryButton
              onClick={() => {
                const draft = restoring
                setRestoring(null)
                if (!draft) return
                router.navigate({
                  name: 'scan',
                  clientRef: draft.clientRef,
                  customer: draft.customer,
                  items: draft.items,
                })
              }}
            >
              Restore it
            </PrimaryButton>
            <SecondaryButton
              onClick={() => {
                clearDraft()
                setRestoring(null)
                router.navigate({ name: 'customer', clientRef: newClientRef(), customer: emptyCustomer(), items: [] })
              }}
            >
              Discard and start fresh
            </SecondaryButton>
          </>
        }
      >
        <p className="text-sm leading-relaxed text-muted">
          {restoring && restoring.customer.name.trim() !== ''
            ? `${restoring.customer.name} · ${restoring.items.length} item${restoring.items.length === 1 ? '' : 's'} scanned`
            : 'An order was started on this phone and never saved.'}
        </p>
      </Sheet>

      {/* The back guard: leaving the scan screen with lines on it asks first. */}
      <Sheet
        open={router.pending !== null}
        title="Leave this order?"
        onClose={router.cancelLeave}
        footer={
          <>
            <PrimaryButton onClick={router.confirmLeave}>Go back</PrimaryButton>
            <SecondaryButton onClick={router.cancelLeave}>Stay on the items</SecondaryButton>
          </>
        }
      >
        <p className="text-sm leading-relaxed text-muted">
          The <span className="num">{scanItems}</span> {scanItems === 1 ? 'item' : 'items'} you have added
          will be lost if you go back now.
        </p>
      </Sheet>
    </>
  )
}

// Changing who an order is for, from the order's own screen. It saves through
// the customer endpoint, which leaves the items and the bill alone, so it works
// on an order that already has a bill as well as on a pending one.
function CustomerDetails({
  orderId,
  customer: initial,
  onBack,
  onSaved,
}: {
  orderId: string
  customer: Customer
  onBack: () => void
  onSaved: () => void
}) {
  const [customer, setCustomer] = useState<Customer>(initial)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  async function save() {
    setSaving(true)
    setError('')
    try {
      await api.updateCustomer(orderId, customer)
      onSaved()
    } catch (problem) {
      setError(errorMessage(problem))
      setSaving(false)
    }
  }

  return (
    <CustomerStep
      customer={customer}
      title="Customer"
      subtitle="Order details"
      continueLabel={saving ? 'Saving…' : 'Save details'}
      error={error}
      busy={saving}
      onChange={setCustomer}
      onBack={onBack}
      onContinue={save}
    />
  )
}
