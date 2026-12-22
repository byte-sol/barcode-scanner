import { useEffect, useState } from 'react'
import { api, setToken } from './api'
import type { Customer } from './api'
import { clearDraft, draftHasContent, emptyCustomer, loadDraft, newClientRef, saveDraft } from './draft'
import type { Draft, DraftItem } from './draft'
import { clearSession, loadSession, saveSession } from './session'
import type { Session } from './session'
import { AdminUsers } from './screens/AdminUsers'
import { CustomerStep } from './screens/CustomerStep'
import { Home } from './screens/Home'
import { Login } from './screens/Login'
import { OrderDetail } from './screens/OrderDetail'
import { ScanStep } from './screens/ScanStep'
import { Tables } from './screens/Tables'
import { Page, PrimaryButton, SecondaryButton, Sheet } from './ui'

// One screen at a time, chosen by this state. There is no router because there
// is nothing to route to: every screen is one tap from the last.
type Route =
  | { name: 'home' }
  | { name: 'order'; id: string }
  | { name: 'customer'; clientRef: string; customer: Customer }
  | { name: 'scan'; clientRef: string; customer: Customer; items: DraftItem[]; orderId?: string }
  | { name: 'users' }

export default function App() {
  const [session, setSession] = useState<Session | null>(() => {
    const stored = loadSession()
    if (stored) setToken(stored.token)
    return stored
  })
  const [route, setRoute] = useState<Route>({ name: 'home' })
  const [notice, setNotice] = useState('')
  const [refreshKey, setRefreshKey] = useState(0)
  const [restoring, setRestoring] = useState<Draft | null>(null)

  function signOut() {
    clearDraft()
    clearSession()
    setToken(null)
    setSession(null)
    setNotice('')
    setRoute({ name: 'home' })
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
  }, [])

  useEffect(() => {
    if (!notice) return
    const timer = window.setTimeout(() => setNotice(''), 4000)
    return () => window.clearTimeout(timer)
  }, [notice])

  if (!session) {
    return (
      <Login
        onSignedIn={(next) => {
          setToken(next.token)
          setSession(next)
          setRoute({ name: 'home' })
        }}
      />
    )
  }

  if (session.user.role === 'superadmin') {
    return <Tables onSignOut={signOut} />
  }

  function startNewOrder() {
    const draft = loadDraft()
    if (draft && draftHasContent(draft)) {
      setRestoring(draft)
      return
    }
    clearDraft()
    setRoute({ name: 'customer', clientRef: newClientRef(), customer: emptyCustomer() })
  }

  function orderSaved(orderNumber: number) {
    setRefreshKey((value) => value + 1)
    setNotice(`Order ${orderNumber} saved`)
    setRoute({ name: 'home' })
  }

  if (route.name === 'order') {
    return (
      <OrderDetail
        orderId={route.id}
        refreshKey={refreshKey}
        onBack={() => setRoute({ name: 'home' })}
        onChanged={(message) => {
          setRefreshKey((value) => value + 1)
          if (message) setNotice(message)
          setRoute({ name: 'home' })
        }}
        onEdit={(order) =>
          setRoute({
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
    return <AdminUsers onBack={() => setRoute({ name: 'home' })} />
  }

  if (route.name === 'customer') {
    return (
      <CustomerStep
        customer={route.customer}
        onChange={(customer) => {
          saveDraft({ clientRef: route.clientRef, customer, items: [] })
          setRoute({ ...route, customer })
        }}
        onBack={() => setRoute({ name: 'home' })}
        onContinue={() => setRoute({ name: 'scan', clientRef: route.clientRef, customer: route.customer, items: [] })}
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
        onBack={() =>
          setRoute(route.orderId ? { name: 'order', id: route.orderId } : { name: 'customer', clientRef: route.clientRef, customer: route.customer })
        }
        onSaved={(orderNumber) => {
          // An edit came from the order's own screen, so it goes back there; a
          // new order goes back to the day's list.
          if (route.orderId) {
            setRefreshKey((value) => value + 1)
            setNotice(`Order ${orderNumber} updated`)
            setRoute({ name: 'order', id: route.orderId })
            return
          }
          orderSaved(orderNumber)
        }}
      />
    )
  }

  return (
    <Page>
      <Home
        session={session}
        notice={notice}
        refreshKey={refreshKey}
        onOpenOrder={(id) => setRoute({ name: 'order', id })}
        onNewOrder={startNewOrder}
        onUsers={() => setRoute({ name: 'users' })}
        onSignOut={signOut}
      />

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
                setRoute({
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
                setRoute({ name: 'customer', clientRef: newClientRef(), customer: emptyCustomer() })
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
    </Page>
  )
}
