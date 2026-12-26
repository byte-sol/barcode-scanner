import type { Customer } from './api'
import { DEFAULT_STATE } from './states'

// An order in progress. Quantity and rate stay as the text that was typed, so
// the fields behave while they are edited; they are turned into numbers once,
// on submit.
export interface DraftItem {
  barcode: string
  quantity: string
  rate: string
}

export interface Draft {
  clientRef: string
  customer: Customer
  items: DraftItem[]
}

const KEY = 'pos.draft.v1'

export function newClientRef(): string {
  return crypto.randomUUID()
}

export function emptyCustomer(): Customer {
  return {
    name: '',
    phone: '',
    address1: '',
    address2: '',
    address3: '',
    state: DEFAULT_STATE,
    pincode: '',
    gstin: '',
  }
}

export function loadDraft(): Draft | null {
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Draft & { customer?: Partial<Customer> & { address?: string } }
    if (!parsed.clientRef) return null
    // A draft saved before the address was split into three lines holds one
    // `address`; it becomes line 1, and the field itself is dropped.
    const saved = parsed.customer ?? {}
    return {
      clientRef: parsed.clientRef,
      customer: {
        name: saved.name ?? '',
        phone: saved.phone ?? '',
        address1: saved.address1 ?? saved.address ?? '',
        address2: saved.address2 ?? '',
        address3: saved.address3 ?? '',
        state: saved.state ?? DEFAULT_STATE,
        pincode: saved.pincode ?? '',
        gstin: saved.gstin ?? '',
      },
      items: Array.isArray(parsed.items) ? parsed.items : [],
    }
  } catch {
    return null
  }
}

export function saveDraft(draft: Draft) {
  localStorage.setItem(KEY, JSON.stringify(draft))
}

export function clearDraft() {
  localStorage.removeItem(KEY)
}

export function draftHasContent(draft: Draft): boolean {
  return draft.customer.name.trim() !== '' || draft.items.length > 0
}
