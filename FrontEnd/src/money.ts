// Money arrives from the API as a decimal string ("1240.00") because Postgres
// formats it and JavaScript never rounds it. It is only ever displayed here.
const format = new Intl.NumberFormat('en-IN', {
  style: 'currency',
  currency: 'INR',
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

export function money(value: string | number | null | undefined): string {
  const number = typeof value === 'number' ? value : Number(value ?? 0)
  return format.format(Number.isFinite(number) ? number : 0)
}
