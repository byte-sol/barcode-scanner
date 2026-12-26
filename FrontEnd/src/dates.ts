// Dates on every screen are the shop's days, and the API reads a plain
// YYYY-MM-DD. The shop keeps Indian time, so every helper here names
// Asia/Kolkata and never reads the zone the device happens to be in: a phone in
// Patiala, a laptop in California and a server in UTC all show the same day and
// the same clock. The API keeps sending UTC instants; this is the one place
// they become the shop's time.

export const SHOP_TIME_ZONE = 'Asia/Kolkata'

// isoDate is the shop's calendar day of an instant, as YYYY-MM-DD.
export function isoDate(date: Date): string {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: SHOP_TIME_ZONE,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(date)
  const part = (type: string) => parts.find((item) => item.type === type)?.value ?? ''
  return `${part('year')}-${part('month')}-${part('day')}`
}

export function todayISO(): string {
  return isoDate(new Date())
}

// shiftDays moves a plain YYYY-MM-DD by whole days, in UTC so that no device
// zone and no daylight saving rule can move the day it lands on.
export function shiftDays(iso: string, delta: number): string {
  const [year, month, day] = iso.split('-').map(Number)
  const date = new Date(Date.UTC(year, month - 1, day))
  date.setUTCDate(date.getUTCDate() + delta)
  const shiftedMonth = String(date.getUTCMonth() + 1).padStart(2, '0')
  const shiftedDay = String(date.getUTCDate()).padStart(2, '0')
  return `${date.getUTCFullYear()}-${shiftedMonth}-${shiftedDay}`
}

export function dateLabel(iso: string): string {
  const today = todayISO()
  if (iso === today) return 'Today'
  if (iso === shiftDays(today, -1)) return 'Yesterday'
  const [year, month, day] = iso.split('-').map(Number)
  return new Date(Date.UTC(year, month - 1, day)).toLocaleDateString('en-IN', {
    timeZone: 'UTC',
    weekday: 'short',
    day: 'numeric',
    month: 'short',
  })
}

// timeLabel is the shop's clock time of an instant, whatever zone the device is
// in.
export function timeLabel(timestamp: string): string {
  return new Date(timestamp).toLocaleTimeString('en-IN', {
    timeZone: SHOP_TIME_ZONE,
    hour: 'numeric',
    minute: '2-digit',
  })
}
