// The typed client for the Go API: one small function per endpoint the screens
// use. Nothing here holds state except the token the session sets.

export type Role = 'user' | 'admin' | 'superadmin'

export interface User {
  id: string
  fullName: string
  username: string
  role: Role
  companyKey?: string
  companyName?: string
  isActive: boolean
  lastLoginAt?: string
}

// Only the name and the phone are required. The address is optional: three
// lines of at most 125 characters each, then the state and the PIN code.
export interface Customer {
  name: string
  phone: string
  address1: string
  address2: string
  address3: string
  state: string
  pincode: string
  // A customer's GSTIN, fifteen characters, or blank for one who is not
  // registered. The API checks the shape and stores it in capitals.
  gstin: string
}

export interface Totals {
  itemCount: number
  totalQuantity: number
  totalValue: string
}

export interface OrderRow {
  id: string
  orderNumber: number
  customerName: string
  billStatus: 'pending' | 'generated'
  billNumber: string | null
  billAmount: string | null
  itemCount: number
  totalQuantity: number
  totalValue: string
  createdBy?: { id: string; fullName: string }
  createdAt: string
  updatedAt: string
}

export interface OrderItem {
  id: string
  barcode: string
  quantity: number
  rate: string
  value: string
}

export interface OrderDetail {
  id: string
  orderNumber: number
  clientRef: string
  customer: Customer
  bill: { status: 'pending' | 'generated'; number: string | null; amount: string | null }
  items: OrderItem[]
  totals: Totals
  createdBy: { id: string; fullName: string } | null
  createdAt: string
  updatedAt: string
}

export interface DayTotals {
  orders: number
  totalQuantity: number
  totalValue: string
}

export interface DayOrders {
  date: string
  totals: DayTotals
  orders: OrderRow[]
}

// One page of the shop's whole order book. `total` counts every order in the
// range, not just this page.
export interface AdminOrdersPage {
  totals: DayTotals
  page: number
  pageSize: number
  total: number
  orders: OrderRow[]
}

export interface AdminUser {
  id: string
  fullName: string
  username: string
  role: 'user' | 'admin'
  isActive: boolean
  lastLoginAt?: string
}

export interface ColumnInfo {
  name: string
  type: string
  nullable: boolean
  editable: boolean
  // Set by the server: an id, a timestamp, the order number from the counter.
  // Hidden from the add form and never typed by hand.
  generated: boolean
}

export interface TableInfo {
  name: string
  primaryKey: string[]
  columns: ColumnInfo[]
}

export type Row = Record<string, string | null>

export interface TablePage {
  table: string
  page: number
  pageSize: number
  total: number
  // Every row in the table, whatever the filter kept. total is the filtered
  // count, so the screen can say how many rows the filter hid.
  tableTotal: number
  rows: Row[]
}

export interface OrderBody {
  customer: Customer
  items: { barcode: string; quantity: number; rate: number }[]
}

export class ApiError extends Error {
  status: number
  code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

// Empty in development: the Vite proxy forwards /api to the Go service. In
// production it is the API origin.
const BASE = (import.meta.env.VITE_API_BASE_URL ?? '').replace(/\/+$/, '')

let token: string | null = null

export function setToken(value: string | null) {
  token = value
}

// A second identical GET while the first is still on its way joins that one
// instead of opening another. Nothing is cached: once the answer arrives the
// entry is gone, so the next call is a real request.
const inFlight = new Map<string, Promise<unknown>>()

function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const key = `${method} ${path}`
  const running = method === 'GET' ? inFlight.get(key) : undefined
  if (running) return running as Promise<T>

  const promise = send<T>(method, path, body)
  if (method === 'GET') {
    inFlight.set(key, promise)
    const forget = () => inFlight.delete(key)
    promise.then(forget, forget)
  }
  return promise
}

async function send<T>(method: string, path: string, body?: unknown): Promise<T> {
  const response = await fetch(BASE + path, {
    method,
    headers: {
      ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  })

  if (response.status === 204) {
    return undefined as T
  }

  const text = await response.text()
  let data: { error?: { code?: string; message?: string } } | null
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    throw new ApiError(response.status, 'BAD_RESPONSE', 'The server sent an answer the app cannot read.')
  }

  if (!response.ok) {
    // A dead token means the session is over, wherever the request came from.
    if (response.status === 401) {
      window.dispatchEvent(new Event('pos:unauthorized'))
    }
    throw new ApiError(
      response.status,
      data?.error?.code ?? 'ERROR',
      data?.error?.message ?? 'Something went wrong.',
    )
  }

  return data as T
}

export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) return error.message
  return 'Could not reach the server. Check the connection and try again.'
}

export const api = {
  login: (username: string, password: string) =>
    request<{ token: string; expiresAt: string; user: User }>('POST', '/api/auth/login', { username, password }),

  me: () => request<{ user: User }>('GET', '/api/auth/me'),

  // The answer carries a fresh token: changing the password moves the token
  // version on, which signs every other device out.
  changePassword: (currentPassword: string, newPassword: string) =>
    request<{ token: string; expiresAt: string }>('POST', '/api/auth/password', {
      currentPassword,
      newPassword,
    }),

  dayOrders: (date: string) => request<DayOrders>('GET', `/api/orders?date=${date}`),

  adminOrders: (date: string, page: number, pageSize: number) =>
    request<AdminOrdersPage>('GET', `/api/admin/orders?date=${date}&page=${page}&pageSize=${pageSize}`),

  order: (id: string) => request<OrderDetail>('GET', `/api/orders/${id}`),

  createOrder: (clientRef: string, body: OrderBody) =>
    request<{ id: string; orderNumber: number; totals: Totals }>('POST', '/api/orders', { clientRef, ...body }),

  updateOrder: (id: string, body: OrderBody) => request<OrderDetail>('PUT', `/api/orders/${id}`, body),

  // The customer alone, which is the one part of an order that stays editable
  // after its bill was written.
  updateCustomer: (id: string, customer: Customer) =>
    request<OrderDetail>('PATCH', `/api/orders/${id}/customer`, { customer }),

  deleteOrder: (id: string) => request<void>('DELETE', `/api/orders/${id}`),

  users: () => request<{ users: AdminUser[] }>('GET', '/api/admin/users'),

  createUser: (body: { fullName: string; username: string; password: string; role: 'user' | 'admin' }) =>
    request<{ user: AdminUser }>('POST', '/api/admin/users', body),

  updateUser: (id: string, body: { fullName?: string; role?: 'user' | 'admin'; isActive?: boolean }) =>
    request<{ user: AdminUser }>('PATCH', `/api/admin/users/${id}`, body),

  resetPassword: (id: string, newPassword: string) =>
    request<void>('POST', `/api/admin/users/${id}/reset-password`, { newPassword }),

  // The console's own forms. Each one replaces typing a row by hand: the server
  // makes the ids, the timestamps and the order number.
  createCompany: (payload: {
    companyKey: string
    name: string
    admin: { fullName: string; username: string; password: string }
  }) => request<{ company: { companyKey: string; name: string } }>('POST', '/api/superadmin/companies', payload),
  consoleCreateUser: (payload: {
    companyKey: string
    fullName: string
    username: string
    password: string
    role: 'admin' | 'user'
  }) => request<{ user: { id: string; username: string } }>('POST', '/api/superadmin/users', payload),
  consoleUpdateUser: (id: string, changes: { fullName?: string; username?: string; role?: 'admin' | 'user'; isActive?: boolean }) =>
    request<{ user: { id: string; username: string } }>('PATCH', `/api/superadmin/users/${id}`, changes),
  updateCompany: (key: string, changes: { name?: string; isActive?: boolean }) =>
    request<{ company: { companyKey: string; name: string } }>(
      'PATCH',
      `/api/superadmin/companies/${encodeURIComponent(key)}`,
      changes,
    ),
  consoleUpdateSuperadmin: (id: string, changes: { username?: string; isActive?: boolean }) =>
    request<{ superadmin: { id: string; username: string } }>('PATCH', `/api/superadmin/superadmins/${id}`, changes),
  consoleResetUserPassword: (id: string, newPassword: string) =>
    request<void>('POST', `/api/superadmin/users/${id}/reset-password`, { newPassword }),
  consoleCreateSuperadmin: (payload: { username: string; password: string }) =>
    request<{ superadmin: { id: string; username: string } }>('POST', '/api/superadmin/superadmins', payload),
  consoleResetSuperadminPassword: (id: string, newPassword: string) =>
    request<void>('POST', `/api/superadmin/superadmins/${id}/reset-password`, { newPassword }),
  consoleCreateOrder: (payload: {
    companyKey: string
    customer: Customer
    items: { barcode: string; quantity: string; rate: string }[]
  }) => request<{ id: string; orderNumber: number }>('POST', '/api/superadmin/orders', payload),
  tables: () => request<{ tables: TableInfo[] }>('GET', '/api/superadmin/tables'),

  // filters is already a query string, built by the filter bar: f.<column>=...
  tablePage: (name: string, page: number, search: string, filters = '') =>
    request<TablePage>(
      'GET',
      `/api/superadmin/tables/${name}?page=${page}&pageSize=50${search ? `&q=${encodeURIComponent(search)}` : ''}${
        filters ? `&${filters}` : ''
      }`,
    ),

  insertRow: (name: string, values: Record<string, string>) =>
    request<{ row: Row }>('POST', `/api/superadmin/tables/${name}`, { values }),

  updateRow: (name: string, key: Record<string, string>, changes: Record<string, string | null>) =>
    request<{ row: Row }>('PATCH', `/api/superadmin/tables/${name}`, { key, changes }),

  deleteRow: (name: string, key: Record<string, string>) =>
    request<void>('DELETE', `/api/superadmin/tables/${name}`, { key }),
}
