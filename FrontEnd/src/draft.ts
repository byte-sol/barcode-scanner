import type { Customer } from './api'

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
  return { name: '', phone: '', address: '' }
}

export function loadDraft(): Draft | null {
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Draft
    if (!parsed.clientRef) return null
    return {
      clientRef: parsed.clientRef,
      customer: { ...emptyCustomer(), ...parsed.customer },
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
