import { Pencil, Trash2 } from 'lucide-react'
import type { ColumnInfo, Row, TableInfo } from '../api'

// The superadmin's table browser on a laptop, where there is width for a real
// grid. The header row stays put while the body scrolls, numbers sit in their
// own right-aligned column, and a cell truncates instead of wrapping so one long
// address cannot push the other columns around. Every cell carries its whole
// value as a title, and the edit sheet shows it in full.
export function TableGrid({
  info,
  rows,
  onEdit,
  onDelete,
}: {
  info: TableInfo
  rows: Row[]
  onEdit: (row: Row) => void
  onDelete: (row: Row) => void
}) {
  const widths = info.columns.map(columnWidth)
  // The grid is as wide as its columns need and never narrower, so it only
  // scrolls sideways on a table that genuinely does not fit. The columns keep
  // their proportions when there is room to spare, instead of all ending up the
  // same width.
  const minWidth = widths.reduce((sum, width) => sum + width, ACTIONS_WIDTH)

  return (
    <table className="w-full table-fixed border-separate border-spacing-0" style={{ minWidth }}>
      <colgroup>
        {info.columns.map((column, index) => (
          <col key={column.name} style={{ width: `${(widths[index] / minWidth) * 100}%` }} />
        ))}
        <col style={{ width: `${(ACTIONS_WIDTH / minWidth) * 100}%` }} />
      </colgroup>
      <thead>
        <tr>
          {info.columns.map((column) => (
            <th
              key={column.name}
              scope="col"
              className={`sticky top-0 z-10 border-b border-line bg-paper px-3 py-2 text-label font-medium text-muted ${
                numeric(column) ? 'text-right' : 'text-left'
              }`}
            >
              <span className="block truncate" title={column.name}>
                {column.name}
              </span>
            </th>
          ))}
          <th
            scope="col"
            className="sticky top-0 right-0 z-20 border-b border-l border-line bg-paper px-2 py-2"
          >
            <span className="sr-only">Row actions</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((row, index) => {
          const id = info.primaryKey.map((column) => row[column] ?? '').join('|') || String(index)
          return (
            <tr key={id} className="group bg-surface hover:bg-paper">
              {info.columns.map((column) => {
                const value = row[column.name]
                const empty = value === null || value === ''
                return (
                  <td
                    key={column.name}
                    className={`border-b border-line px-3 py-2 align-middle text-meta ${
                      numeric(column) ? 'num text-right' : ''
                    }`}
                  >
                    <span
                      className={`block truncate ${empty ? 'text-muted' : ''}`}
                      title={value ?? ''}
                    >
                      {empty ? '—' : value}
                    </span>
                  </td>
                )
              })}
              <td className="sticky right-0 z-10 border-b border-l border-line bg-inherit px-2 py-1">
                <div className="flex items-center justify-end gap-0.5">
                  <button
                    type="button"
                    onClick={() => onEdit(row)}
                    className="flex h-8 items-center gap-1 rounded px-2 text-meta font-medium text-muted hover:bg-line/40 hover:text-ink"
                  >
                    <Pencil size={14} strokeWidth={1.9} aria-hidden="true" />
                    Edit
                  </button>
                  <button
                    type="button"
                    onClick={() => onDelete(row)}
                    className="flex h-8 items-center gap-1 rounded px-2 text-meta font-medium text-danger/75 hover:bg-danger-soft hover:text-danger"
                  >
                    <Trash2 size={14} strokeWidth={1.9} aria-hidden="true" />
                    Delete
                  </button>
                </div>
              </td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}

// The two row actions carry a mark each now, so their column is wide enough
// for both of them and a hair of gap: at 132 the buttons ran under the column
// beside them.
const ACTIONS_WIDTH = 176

function numeric(column: ColumnInfo): boolean {
  return NUMERIC_TYPES.has(column.type.toLowerCase())
}

// A column gets the width its type needs, not an equal share: a uuid or a
// timestamp is a fixed shape, a name or an address earns more room. The widths
// add up to the grid's minimum width.
function columnWidth(column: ColumnInfo): number {
  const type = column.type.toLowerCase()
  if (type === 'boolean') return 88
  if (NUMERIC_TYPES.has(type)) return 108
  if (type.startsWith('timestamp') || type === 'date') return 168
  if (type.startsWith('time')) return 108
  if (type === 'uuid') return 136
  return /name|address|ref/.test(column.name) ? 192 : 144
}

const NUMERIC_TYPES = new Set([
  'smallint',
  'integer',
  'bigint',
  'numeric',
  'decimal',
  'real',
  'double precision',
])
