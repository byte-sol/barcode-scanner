// A GSTIN is fifteen characters: two digits of state code, the ten of a PAN (five
// letters, four digits, one letter), the entity number, a Z and the check
// character. Blank is always fine, because most customers are not registered.
//
// The API checks the same shape and refuses anything else, so this is the
// friendly half of one rule and never the only half.
const GSTIN = /^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][0-9A-Z]Z[0-9A-Z]$/

export const GSTIN_EXAMPLE = '22AAAAA0000A1Z5'

export function gstinLooksValid(value: string): boolean {
  return GSTIN.test(value.trim().toUpperCase())
}
