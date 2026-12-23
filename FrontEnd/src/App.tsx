import { useEffect, useState } from 'react'
import { api, errorMessage, setToken } from './api'
import type { Customer } from './api'
import { clearDraft, draftHasContent, emptyCustomer, loadDraft, newClientRef, saveDraft } from './draft'
import type { Draft, DraftItem } from './draft'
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
import { Page, PrimaryButton, SecondaryButton, Sheet } from './ui'

// One screen at a time, chosen by this state. There is no router because there
// is nothing to route to: every screen is one tap from the last.
//
// The items travel with the customer step, so going back to change a name and
// then forward again to scanning lands on the same list. On an order that
// already exists (orderId) the customer step is a detour from the scan screen
// rather than the first step of a new order.
type Route =
  | { name: 'home' }
  | { name: 'order'; id: string }
  | { name: 'customer'; clientRef: string; customer: Customer; items: DraftItem[]; orderId?: string }
  | { name: 'scan'; clientRef: string; customer: Customer; items: DraftItem[]; orderId?: string }
  | { name: 'customerDetails'; orderId: string; customer: Customer }
  | { name: 'password' }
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
    setRoute({ name: 'customer', clientRef: newClientRef(), customer: emptyCustomer(), items: [] })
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
        onEditCustomer={(order) =>
          setRoute({ name: 'customerDetails', orderId: order.id, customer: order.customer })
        }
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

  if (route.name === 'password') {
    return (
      <ChangePassword
        username={session.user.username}
        onBack={() => setRoute({ name: 'home' })}
        onChanged={(token) => {
          // The answer carries a fresh token, because the change signs out every
          // other device: this one takes the new one and stays where it is.
          const next = { token, user: session.user }
          setToken(token)
          saveSession(next)
          setSession(next)
          setNotice('Password changed')
          setRoute({ name: 'home' })
        }}
      />
    )
  }

  if (route.name === 'customerDetails') {
    return (
      <CustomerDetails
        orderId={route.orderId}
        customer={route.customer}
        onBack={() => setRoute({ name: 'order', id: route.orderId })}
        onSaved={() => {
          setRefreshKey((value) => value + 1)
          setNotice('Customer details updated')
          setRoute({ name: 'order', id: route.orderId })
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
          setRoute({ ...route, customer })
        }}
        onBack={() =>
          editingOrder
            ? setRoute({
                name: 'scan',
                clientRef: route.clientRef,
                customer: route.customer,
                items: route.items,
                orderId: route.orderId,
              })
            : setRoute({ name: 'home' })
        }
        onContinue={() =>
          setRoute({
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
        onBack={(items) =>
          route.orderId
            ? setRoute({ name: 'order', id: route.orderId })
            : setRoute({
                name: 'customer',
                clientRef: route.clientRef,
                customer: route.customer,
                items,
              })
        }
        onEditCustomer={(items) =>
          setRoute({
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
        onPassword={() => setRoute({ name: 'password' })}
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
                setRoute({ name: 'customer', clientRef: newClientRef(), customer: emptyCustomer(), items: [] })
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
