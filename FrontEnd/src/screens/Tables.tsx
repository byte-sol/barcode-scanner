import { useEffect, useState } from 'react'
import {
  Building2,
  Hash,
  Inbox,
  Package,
  Pencil,
  Plus,
  ReceiptText,
  Search,
  SearchX,
  ShieldCheck,
  SlidersHorizontal,
  Table as TableIcon,
  Trash2,
  UserRoundCheck,
  Users,
  type LucideIcon,
} from 'lucide-react'
import { api, errorMessage } from '../api'
import type { ColumnInfo, Row, TableInfo } from '../api'
import { TableGrid } from '../components/TableGrid'
import {
  CreateCompanySheet,
  CreateCounterSheet,
  CreateOrderSheet,
  CreateSuperadminSheet,
  CreateUserSheet,
  EditCompanySheet,
  EditSuperadminSheet,
  EditUserSheet,
} from './ConsoleForms'
import {
  Confirm,
  ErrorNote,
  Field,
  FooterBar,
  GhostButton,
  Loading,
  Page,
  PrimaryButton,
  SecondaryButton,
  Sheet,
  TextInput,
  TopBar,
} from '../ui'

// What the sidebar calls each table, and the mark beside it. The identifiers the
// API and the database use stay exactly what they are: this is a label, nothing
// more, and a table added later falls back to its own name with a plain mark.
const TABLE_LABELS: Record<string, string> = {
  companies: 'Companies',
  orders: 'Orders',
  order_items: 'Order Items',
  order_users: 'Order Creators',
  users: 'Users',
  counters: 'Counters',
  superadmins: 'Platform Accounts',
}

const TABLE_ICONS: Record<string, LucideIcon> = {
  companies: Building2,
  orders: ReceiptText,
  order_items: Package,
  order_users: UserRoundCheck,
  users: Users,
  counters: Hash,
  superadmins: ShieldCheck,
}

function tableLabel(name: string): string {
  return TABLE_LABELS[name] ?? name
}

function TableMark({ name, className = '' }: { name: string; className?: string }) {
  const Icon = TABLE_ICONS[name] ?? TableIcon
  return <Icon size={16} strokeWidth={1.9} aria-hidden="true" className={className} />
}

// The superadmin's table browser. A phone cannot show a fourteen column grid,
// so each row is a card: the key on top, the first few fields under it, and
// every field one tap away. A laptop has the width for the real thing, so from
// `lg` the same screen becomes a sidebar of table names beside a grid. Add,
// edit and delete work on any table the API exposes, in both layouts.
//
// The filter bar works on both layouts too, and it filters on the server: the
// browser only ever holds one page, so a filter that ran here would quietly
// search fifty rows and call the rest hidden. Every control becomes a query
// parameter, the API turns it into SQL, and the count that comes back says how
// many rows the filter left out.
export function Tables({ onSignOut }: { onSignOut: () => void }) {
  const [tables, setTables] = useState<TableInfo[]>([])
  const [table, setTable] = useState('')
  const [loaded, setLoaded] = useState<{ key: string; rows: Row[]; total: number; tableTotal: number } | null>(null)
  const [failure, setFailure] = useState<{ key: string; message: string } | null>(null)
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const [query, setQuery] = useState('')
  const [filters, setFilters] = useState<Record<string, string>>({})
  const [applied, setApplied] = useState<Record<string, string>>({})
  // null means "whatever the filters say": the panel is closed when none are
  // set and open when some are, until the button is tapped and decides.
  const [panelChoice, setPanelChoice] = useState<boolean | null>(null)
  const [menuOpen, setMenuOpen] = useState(false)
  const [listError, setListError] = useState('')
  const [version, setVersion] = useState(0)
  const [expanded, setExpanded] = useState('')
  const [editing, setEditing] = useState<Row | null>(null)
  const [inserting, setInserting] = useState(false)
  // Which table's own form is open. A table with a real flow behind it gets a
  // form instead of a blank row; order_items and order_users have none, because
  // they only exist inside an order.
  const [creating, setCreating] = useState<string | null>(null)
  // The three tables whose edit is a form rather than a grid of cells.
  const [editingRow, setEditingRow] = useState<Row | null>(null)
  const [deleting, setDeleting] = useState<Row | null>(null)
  const [busy, setBusy] = useState(false)
  const [sheetError, setSheetError] = useState('')

  function doneCreating() {
    setCreating(null)
    setVersion((current) => current + 1)
  }

  function doneEditingRow() {
    setEditingRow(null)
    setVersion((current) => current + 1)
  }

  const filterQuery = filterParams(applied)
  const key = `${table}|${query}|${filterQuery}|${version}`
  const loading = loaded?.key !== key
  const error = listError || (failure?.key === key ? failure.message : '')
  const rows = loaded?.key === key ? loaded.rows : []
  const total = loaded?.key === key ? loaded.total : 0
  const tableTotal = loaded?.key === key ? loaded.tableTotal : 0
  const hidden = Math.max(tableTotal - total, 0)
  const filterCount = Object.values(filters).filter((value) => value.trim() !== '').length
  // The panel starts closed so the grid keeps the screen, opens itself once a
  // filter is in place, and the button's badge still says how many are active
  // after it is closed again.
  const filterOpen = panelChoice ?? filterCount > 0

  useEffect(() => {
    api
      .tables()
      .then((answer) => {
        setTables(answer.tables)
        setTable(answer.tables[0]?.name ?? '')
      })
      .catch((problem) => setListError(errorMessage(problem)))
  }, [])

  // Typing in the search box waits a moment before it asks the server.
  useEffect(() => {
    const timer = window.setTimeout(() => setQuery(search), 350)
    return () => window.clearTimeout(timer)
  }, [search])

  // The filter bar waits the same way, so a typed word is one request and not
  // one per letter.
  useEffect(() => {
    const timer = window.setTimeout(() => setApplied(filters), 300)
    return () => window.clearTimeout(timer)
  }, [filters])

  useEffect(() => {
    if (!table) return
    let live = true
    api
      .tablePage(table, 1, query, filterQuery)
      .then((answer) => {
        if (!live) return
        setLoaded({ key, rows: answer.rows, total: answer.total, tableTotal: answer.tableTotal })
        setPage(1)
        setExpanded('')
      })
      .catch((problem) => {
        if (live) setFailure({ key, message: errorMessage(problem) })
      })
    return () => {
      live = false
    }
  }, [key, table, query, filterQuery])

  const info = tables.find((item) => item.name === table)

  // Opening another table starts from no search and no filter: a filter written
  // for one table's columns means nothing on the next.
  function chooseTable(name: string) {
    setTable(name)
    setSearch('')
    setQuery('')
    setFilters({})
    setApplied({})
    setExpanded('')
    setMenuOpen(false)
  }

  function setFilter(name: string, value: string) {
    setFilters((current) => ({ ...current, [name]: value }))
  }

  function clearFilters() {
    setFilters({})
    setApplied({})
    setSearch('')
    setQuery('')
  }

  async function loadMore() {
    if (!info || !loaded) return
    try {
      const answer = await api.tablePage(info.name, page + 1, query, filterQuery)
      setLoaded({ key, rows: [...loaded.rows, ...answer.rows], total: answer.total, tableTotal: answer.tableTotal })
      setPage(page + 1)
    } catch (problem) {
      setFailure({ key, message: errorMessage(problem) })
    }
  }

  async function saveEdit(values: Record<string, string>) {
    if (!info || !editing) return
    const changes: Record<string, string | null> = {}
    for (const column of info.columns) {
      if (!column.editable || column.name === 'password_hash' || column.name === 'updated_at') continue
      const before = editing[column.name] ?? ''
      const after = values[column.name] ?? ''
      if (before !== after) changes[column.name] = after === '' ? null : after
    }
    if (Object.keys(changes).length === 0) {
      setEditing(null)
      return
    }
    setBusy(true)
    setSheetError('')
    try {
      // The API sends the saved row back, so it goes straight into the page
      // that is already on screen instead of the whole page being asked for
      // again.
      const answer = await api.updateRow(info.name, keyOf(info, editing), changes)
      const saved = answer.row
      setLoaded((current) =>
        current && current.key === key
          ? { ...current, rows: current.rows.map((item) => (sameRow(info, item, saved) ? saved : item)) }
          : current,
      )
      setEditing(null)
    } catch (problem) {
      setSheetError(errorMessage(problem))
    } finally {
      setBusy(false)
    }
  }

  async function saveInsert(values: Record<string, string>) {
    if (!info) return
    const payload: Record<string, string> = {}
    for (const column of info.columns) {
      if (column.name === 'password_hash') continue
      const value = values[column.name] ?? ''
      if (value !== '') payload[column.name] = value
    }
    setBusy(true)
    setSheetError('')
    try {
      await api.insertRow(info.name, payload)
      setInserting(false)
      // A new row changes the count and where the rows fall in the order, so
      // this one is worth a fresh page.
      setVersion((value) => value + 1)
    } catch (problem) {
      setSheetError(errorMessage(problem))
    } finally {
      setBusy(false)
    }
  }

  async function remove() {
    if (!info || !deleting) return
    setBusy(true)
    try {
      await api.deleteRow(info.name, keyOf(info, deleting))
      setDeleting(null)
      setVersion((value) => value + 1)
    } catch (problem) {
      setFailure({ key, message: errorMessage(problem) })
      setDeleting(null)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Page className="lg:h-dvh lg:max-w-none lg:flex-row lg:overflow-hidden">
      {/* Laptop: the tables as a list of their own, so the grid keeps the rest
          of the width. It scrolls inside itself and the page never moves. */}
      <aside className="hidden shrink-0 border-r border-line lg:flex lg:h-full lg:w-60 lg:flex-col">
        <div className="border-b border-line px-4 py-4">
          <p className="text-label text-muted">Superadmin</p>
          <h1 className="mt-0.5 text-title">Tables</h1>
        </div>
        <nav aria-label="Tables" className="min-h-0 flex-1 overflow-y-auto py-1">
          {tables.map((item) => {
            const selected = item.name === table
            return (
              <button
                key={item.name}
                type="button"
                aria-current={selected ? 'true' : undefined}
                onClick={() => chooseTable(item.name)}
                className={`flex w-full items-center gap-2 border-l-2 px-3 py-2 text-left text-meta ${
                  selected
                    ? 'border-accent bg-surface font-medium text-accent'
                    : 'border-transparent text-muted hover:bg-surface hover:text-ink'
                }`}
              >
                <TableMark name={item.name} className="shrink-0" />
                <span className="min-w-0 flex-1 truncate">{tableLabel(item.name)}</span>
              </button>
            )
          })}
        </nav>
        <div className="border-t border-line p-2">
          <GhostButton className="w-full text-left" onClick={onSignOut}>
            Sign out
          </GhostButton>
        </div>
      </aside>

      <div className="flex min-h-dvh w-full min-w-0 flex-col lg:h-full lg:min-h-0 lg:flex-1 lg:overflow-hidden">
        <div className="lg:hidden">
          <TopBar
            title={info ? tableLabel(info.name) : 'Tables'}
            subtitle={loading ? 'Superadmin' : `Superadmin · ${total} ${total === 1 ? 'row' : 'rows'}`}
            onMenu={() => setMenuOpen(true)}
            action={
              <div className="pr-1">
                <GhostButton tone="inverse" onClick={onSignOut}>
                  Sign out
                </GhostButton>
              </div>
            }
          />

          <div className="border-b border-line px-4 pt-3 pb-3">
            <span className="relative block">
              <Search
                size={16}
                strokeWidth={1.9}
                aria-hidden="true"
                className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"
              />
              <TextInput
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder="Search this table"
                autoCapitalize="none"
                aria-label="Search this table"
                className="pl-10"
              />
            </span>
            <p className="mt-2 text-label text-muted">
              <span className="num">{total}</span> {total === 1 ? 'row' : 'rows'}
              {hidden > 0 ? (
                <>
                  {' · '}
                  <span className="num">{hidden}</span> hidden by the filter
                </>
              ) : null}
              {rows.length < total ? ` · showing ${rows.length}` : ''}
            </p>
          </div>
        </div>

        {/* Laptop: which table is open, how big it is, and the one action that
            is not per row. */}
        <header className="hidden items-center gap-3 border-b border-line px-4 py-3 lg:flex">
          <div className="min-w-0 flex-1">
            <h2 className="truncate text-[1.0625rem] leading-tight">{info ? tableLabel(info.name) : 'Tables'}</h2>
            <p className="mt-0.5 truncate text-label text-muted">
              {loading ? (
                'Loading…'
              ) : (
                <>
                  <span className="num text-ink">{total}</span> {total === 1 ? 'row' : 'rows'}
                  {hidden > 0 ? (
                    <>
                      {' · '}
                      <span className="num text-ink">{hidden}</span> hidden by the filter
                    </>
                  ) : null}
                  {info ? ` · ${info.columns.length} columns` : ''}
                </>
              )}
            </p>
          </div>
          <div className="w-72 shrink-0">
            <span className="relative block">
              <Search
                size={16}
                strokeWidth={1.9}
                aria-hidden="true"
                className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted"
              />
              <TextInput
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder="Search this table"
                autoCapitalize="none"
                aria-label="Search this table"
                className="pl-10"
              />
            </span>
          </div>
          <button
            type="button"
            onClick={() => {
              setSheetError('')
              if (info && createFormFor(info.name)) {
                setCreating(info.name)
              } else {
                setInserting(true)
              }
            }}
            disabled={!info || (info ? !createFormFor(info.name) && !canAddRaw(info.name) : true)}
            className="h-12 shrink-0 rounded-md bg-accent px-4 text-meta font-semibold text-surface active:bg-ink disabled:bg-line disabled:text-muted"
          >
            <span className="flex items-center gap-1.5">
              <Plus size={16} strokeWidth={2.2} aria-hidden="true" />
              {info && createFormFor(info.name) ? createFormFor(info.name)!.label : 'Add row'}
            </span>
          </button>
        </header>

        <FilterBar
          info={info}
          open={filterOpen}
          values={filters}
          count={filterCount}
          onToggle={() => setPanelChoice(!filterOpen)}
          onChange={setFilter}
          onClear={clearFilters}
        />

        <main className="flex-1 pb-32 lg:flex lg:min-h-0 lg:flex-col lg:pb-0">
          <div className="lg:hidden">
            {error ? (
              <div className="px-4 pt-3">
                <ErrorNote message={error} />
              </div>
            ) : null}
            {loading && !error ? (
              <Loading />
            ) : rows.length === 0 ? (
              <EmptyTable searching={filterCount > 0 || query !== ''} />
            ) : (
              <>
                <ul className="mt-3 divide-y divide-line border-y border-line bg-surface">
                  {info
                    ? rows.map((row, index) => {
                        const rowKey = keyOf(info, row)
                        const id = Object.values(rowKey).join('|') || String(index)
                        return (
                          <li key={id}>
                            <RowCard
                              info={info}
                              row={row}
                              expanded={expanded === id}
                              onToggle={() => setExpanded(expanded === id ? '' : id)}
                              onEdit={() => {
                                setSheetError('')
                                if (editFormFor(table)) {
                                  setEditingRow(row)
                                } else {
                                  setEditing(row)
                                }
                              }}
                              onDelete={() => setDeleting(row)}
                            />
                          </li>
                        )
                      })
                    : null}
                </ul>
                {rows.length < total ? (
                  <div className="px-4 pt-4">
                    <SecondaryButton onClick={loadMore}>Load more</SecondaryButton>
                  </div>
                ) : null}
              </>
            )}
          </div>

          <div className="hidden lg:flex lg:min-h-0 lg:flex-1 lg:flex-col">
            {error ? (
              <div className="px-4 pt-3">
                <ErrorNote message={error} />
              </div>
            ) : null}
            {loading && !error ? <Loading /> : null}
            {!error && !loading && rows.length === 0 ? (
              <EmptyTable searching={filterCount > 0 || query !== ''} />
            ) : null}
            {!error && rows.length > 0 && info ? (
              <div className="min-h-0 flex-1 overflow-auto">
                <TableGrid
                  info={info}
                  rows={rows}
                  onEdit={(row) => {
                    setSheetError('')
                    if (editFormFor(table)) {
                      setEditingRow(row)
                    } else {
                      setEditing(row)
                    }
                  }}
                  onDelete={(row) => setDeleting(row)}
                />
              </div>
            ) : null}
            <div className="flex items-center justify-between gap-3 border-t border-line px-4 py-2">
              <p className="text-label text-muted">
                <span className="num text-ink">{rows.length}</span> of{' '}
                <span className="num text-ink">{total}</span> rows
                {hidden > 0 ? (
                  <>
                    {' · '}
                    <span className="num text-ink">{hidden}</span> hidden by the filter
                  </>
                ) : null}
              </p>
              {rows.length < total ? (
                <button
                  type="button"
                  onClick={loadMore}
                  className="h-9 rounded-md border border-line bg-surface px-3 text-meta font-medium text-ink hover:bg-paper"
                >
                  Load more
                </button>
              ) : null}
            </div>
          </div>
        </main>

        <div className="lg:hidden">
          <FooterBar>
            <PrimaryButton
              onClick={() => {
                setSheetError('')
                if (info && createFormFor(info.name)) {
                  setCreating(info.name)
                } else {
                  setInserting(true)
                }
              }}
              disabled={!info || (info ? !createFormFor(info.name) && !canAddRaw(info.name) : true)}
            >
              <span className="flex items-center justify-center gap-1.5">
                <Plus size={18} strokeWidth={2.2} aria-hidden="true" />
                {info && createFormFor(info.name) ? createFormFor(info.name)!.label : 'Add row'}
              </span>
            </PrimaryButton>
          </FooterBar>
        </div>
      </div>

      {/* Phone: the tables live behind the menu button in the top bar, so the
          grid gets the whole screen. */}
      <Sheet open={menuOpen} title="Choose a table" onClose={() => setMenuOpen(false)}>
        <ul className="divide-y divide-line border-y border-line">
          {tables.map((item) => {
            const selected = item.name === table
            return (
              <li key={item.name}>
                <button
                  type="button"
                  onClick={() => chooseTable(item.name)}
                  aria-current={selected ? 'true' : undefined}
                  className="flex h-12 w-full items-center gap-3 text-left"
                >
                  <TableMark name={item.name} className="shrink-0 text-muted" />
                  <span
                    className={`min-w-0 flex-1 truncate text-[0.9375rem] ${
                      selected ? 'font-semibold text-accent' : 'text-ink'
                    }`}
                  >
                    {tableLabel(item.name)}
                  </span>
                  {selected ? <span className="shrink-0 text-label font-medium text-accent">Open</span> : null}
                </button>
              </li>
            )
          })}
        </ul>
      </Sheet>

      {info && editing ? (
        <RowForm
          key={`edit-${Object.values(keyOf(info, editing)).join('|')}`}
          title={`Edit ${tableLabel(info.name)}`}
          columns={info.columns.filter(
            (column) => column.editable && column.name !== 'password_hash' && column.name !== 'updated_at',
          )}
          initial={valuesOf(info, editing)}
          submitLabel={busy ? 'Saving…' : 'Save changes'}
          busy={busy}
          error={sheetError}
          onSubmit={saveEdit}
          onClose={() => setEditing(null)}
        />
      ) : null}

      {editingRow && table === 'companies' ? (
        <EditCompanySheet
          companyKey={editingRow.company_key ?? ''}
          name={editingRow.name ?? ''}
          isActive={(editingRow.is_active ?? 'true') === 'true'}
          onClose={() => setEditingRow(null)}
          onDone={() => doneEditingRow()}
        />
      ) : null}
      {editingRow && table === 'users' ? (
        <EditUserSheet
          id={editingRow.id ?? ''}
          companyKey={editingRow.company_key ?? ''}
          fullName={editingRow.full_name ?? ''}
          username={editingRow.username ?? ''}
          role={(editingRow.role === 'admin' ? 'admin' : 'user')}
          isActive={(editingRow.is_active ?? 'true') === 'true'}
          onClose={() => setEditingRow(null)}
          onDone={() => doneEditingRow()}
        />
      ) : null}
      {editingRow && table === 'superadmins' ? (
        <EditSuperadminSheet
          id={editingRow.id ?? ''}
          username={editingRow.username ?? ''}
          isActive={(editingRow.is_active ?? 'true') === 'true'}
          onClose={() => setEditingRow(null)}
          onDone={() => doneEditingRow()}
        />
      ) : null}

      {creating === 'companies' ? (
        <CreateCompanySheet onClose={() => setCreating(null)} onDone={() => doneCreating()} />
      ) : null}
      {creating === 'users' ? (
        <CreateUserSheet onClose={() => setCreating(null)} onDone={() => doneCreating()} />
      ) : null}
      {creating === 'superadmins' ? (
        <CreateSuperadminSheet onClose={() => setCreating(null)} onDone={() => doneCreating()} />
      ) : null}
      {creating === 'counters' ? (
        <CreateCounterSheet onClose={() => setCreating(null)} onDone={() => doneCreating()} />
      ) : null}
      {creating === 'orders' ? (
        <CreateOrderSheet onClose={() => setCreating(null)} onDone={() => doneCreating()} />
      ) : null}

      {info && inserting ? (
        <RowForm
          key="insert"
          title={`New row in ${tableLabel(info.name)}`}
          columns={info.columns.filter((column) => column.name !== 'password_hash' && !column.generated)}
          initial={{}}
          hint="Leave a field empty to let the database use its default."
          submitLabel={busy ? 'Adding…' : 'Add row'}
          busy={busy}
          error={sheetError}
          onSubmit={saveInsert}
          onClose={() => setInserting(false)}
        />
      ) : null}

      <Confirm
        open={deleting !== null}
        title="Delete this row?"
        message="The row is removed from the database. If another row still points at it, the database refuses and says why."
        confirmLabel="Delete row"
        busy={busy}
        onConfirm={remove}
        onClose={() => setDeleting(null)}
      />
    </Page>
  )
}

// Each filled control is one query parameter: f.<column> for a text match or a
// yes/no, f.<column>.min / .max for a number, f.<column>.from / .to for a date.
// The API reads them in the same shape and puts them in the WHERE clause.
function filterParams(filters: Record<string, string>): string {
  const params = new URLSearchParams()
  for (const [name, value] of Object.entries(filters)) {
    if (value.trim() !== '') params.set(`f.${name}`, value.trim())
  }
  return params.toString()
}

// A password hash is never something to search for, so it gets no control.
function filterColumns(info: TableInfo): ColumnInfo[] {
  return info.columns.filter((column) => column.name !== 'password_hash')
}

function FilterBar({
  info,
  open,
  values,
  count,
  onToggle,
  onChange,
  onClear,
}: {
  info: TableInfo | undefined
  open: boolean
  values: Record<string, string>
  count: number
  onToggle: () => void
  onChange: (name: string, value: string) => void
  onClear: () => void
}) {
  if (!info) return null
  return (
    <section className="shrink-0 border-b border-line">
      <div className="flex items-center gap-1 px-3 py-1">
        <button
          type="button"
          onClick={onToggle}
          aria-expanded={open}
          className="flex h-11 items-center gap-2 rounded-md px-2 text-meta font-medium text-ink active:bg-line/40"
        >
          <SlidersHorizontal size={16} strokeWidth={1.9} aria-hidden="true" />
          Filters
          {count > 0 ? (
            <span className="num rounded bg-accent px-1.5 text-label font-semibold text-surface">{count}</span>
          ) : null}
        </button>
        {count > 0 ? (
          <button
            type="button"
            onClick={onClear}
            className="ml-auto h-11 rounded-md px-3 text-meta font-medium text-accent active:bg-line/40"
          >
            Clear all
          </button>
        ) : null}
      </div>
      {open ? (
        <div className="max-h-[52dvh] overflow-y-auto border-t border-line px-3 py-3 lg:max-h-60">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {filterColumns(info).map((column) => (
              <FilterControl key={column.name} column={column} values={values} onChange={onChange} />
            ))}
          </div>
          <p className="mt-3 text-label text-muted">
            Every filled control narrows the rows, and the server applies them before it sends a page.
          </p>
        </div>
      ) : null}
    </section>
  )
}

// The control a column gets comes from its type: a yes/no select for a boolean,
// a date range for a timestamp, a minimum and a maximum for a number, and a
// contains match for an id or a piece of text.
function FilterControl({
  column,
  values,
  onChange,
}: {
  column: ColumnInfo
  values: Record<string, string>
  onChange: (name: string, value: string) => void
}) {
  const type = column.type.toLowerCase()

  if (type === 'boolean') {
    return (
      <Field label={`${column.name} · yes or no`}>
        <select
          value={values[column.name] ?? ''}
          onChange={(event) => onChange(column.name, event.target.value)}
          className="h-12 w-full rounded-md border border-line bg-surface px-3 text-[0.9375rem] text-ink outline-none focus:border-accent"
        >
          <option value="">Any</option>
          <option value="true">Yes</option>
          <option value="false">No</option>
        </select>
      </Field>
    )
  }

  if (isDateType(type)) {
    return (
      <Field label={`${column.name} · date range`}>
        <div className="flex gap-2">
          <input
            type="date"
            aria-label={`${column.name} from`}
            value={values[`${column.name}.from`] ?? ''}
            onChange={(event) => onChange(`${column.name}.from`, event.target.value)}
            className="h-12 min-w-0 flex-1 rounded-md border border-line bg-surface px-2 text-[0.9375rem] text-ink outline-none focus:border-accent"
          />
          <input
            type="date"
            aria-label={`${column.name} to`}
            value={values[`${column.name}.to`] ?? ''}
            onChange={(event) => onChange(`${column.name}.to`, event.target.value)}
            className="h-12 min-w-0 flex-1 rounded-md border border-line bg-surface px-2 text-[0.9375rem] text-ink outline-none focus:border-accent"
          />
        </div>
      </Field>
    )
  }

  if (isNumericType(type)) {
    return (
      <Field label={`${column.name} · number range`}>
        <div className="flex gap-2">
          <TextInput
            inputMode="decimal"
            aria-label={`${column.name} minimum`}
            placeholder="min"
            value={values[`${column.name}.min`] ?? ''}
            onChange={(event) => onChange(`${column.name}.min`, event.target.value)}
          />
          <TextInput
            inputMode="decimal"
            aria-label={`${column.name} maximum`}
            placeholder="max"
            value={values[`${column.name}.max`] ?? ''}
            onChange={(event) => onChange(`${column.name}.max`, event.target.value)}
          />
        </div>
      </Field>
    )
  }

  return (
    <Field label={`${column.name} · contains`}>
      <TextInput
        value={values[column.name] ?? ''}
        onChange={(event) => onChange(column.name, event.target.value)}
        placeholder="any part of the value"
        autoCapitalize="none"
        autoCorrect="off"
      />
    </Field>
  )
}

function isNumericType(type: string): boolean {
  return ['smallint', 'integer', 'bigint', 'numeric', 'decimal', 'real', 'double precision'].includes(type)
}

function isDateType(type: string): boolean {
  return type === 'date' || type.startsWith('timestamp')
}

// What a table with nothing on it says, with a mark that matches the reason.
function EmptyTable({ searching }: { searching: boolean }) {
  const Icon = searching ? SearchX : Inbox
  return (
    <div className="flex flex-col items-center gap-2 px-4 py-12 text-center">
      <Icon size={26} strokeWidth={1.6} aria-hidden="true" className="text-line" />
      <p className="text-meta text-muted">
        {searching ? 'No rows match this search and filter.' : 'Nothing in this table.'}
      </p>
    </div>
  )
}

function keyOf(info: TableInfo, row: Row): Record<string, string> {
  const key: Record<string, string> = {}
  for (const column of info.primaryKey) key[column] = row[column] ?? ''
  return key
}

function sameRow(info: TableInfo, a: Row, b: Row): boolean {
  return info.primaryKey.every((column) => (a[column] ?? '') === (b[column] ?? ''))
}

function valuesOf(info: TableInfo, row: Row): Record<string, string> {
  const values: Record<string, string> = {}
  for (const column of info.columns) values[column.name] = row[column.name] ?? ''
  return values
}

function RowCard({
  info,
  row,
  expanded,
  onToggle,
  onEdit,
  onDelete,
}: {
  info: TableInfo
  row: Row
  expanded: boolean
  onToggle: () => void
  onEdit: () => void
  onDelete: () => void
}) {
  const rest = info.columns.filter((column) => !info.primaryKey.includes(column.name))
  const shown = expanded ? rest : rest.slice(0, 3)
  const key = info.primaryKey.map((column) => row[column] ?? '—').join(' · ')

  return (
    <div className="px-4 py-3">
      <div className="flex items-baseline justify-between gap-2">
        <button type="button" onClick={onToggle} className="min-w-0 flex-1 text-left">
          <p className="num truncate text-label text-muted">{key}</p>
          <p className="mt-0.5 text-label text-muted">{expanded ? 'Tap to close' : 'Tap to see every field'}</p>
        </button>
        <div className="-mr-3 flex shrink-0 gap-1">
          <GhostButton
            className="inline-flex items-center gap-1"
            onClick={onEdit}
            aria-label={`Edit row ${key}`}
          >
            <Pencil size={15} strokeWidth={1.9} aria-hidden="true" />
            Edit
          </GhostButton>
          <GhostButton
            className="inline-flex items-center gap-1"
            tone="danger"
            onClick={onDelete}
            aria-label={`Delete row ${key}`}
          >
            <Trash2 size={15} strokeWidth={1.9} aria-hidden="true" />
            Delete
          </GhostButton>
        </div>
      </div>
      <dl className="mt-2 grid grid-cols-[6.5rem_1fr] gap-x-3 gap-y-1">
        {shown.map((column) => (
          <div key={column.name} className="contents">
            <dt className="truncate text-label text-muted">{column.name}</dt>
            <dd className="min-w-0 truncate text-meta">{row[column.name] ?? '—'}</dd>
          </div>
        ))}
      </dl>
    </div>
  )
}

function RowForm({
  title,
  columns,
  initial,
  hint,
  submitLabel,
  busy,
  error,
  onSubmit,
  onClose,
}: {
  title: string
  columns: TableInfo['columns']
  initial: Record<string, string>
  hint?: string
  submitLabel: string
  busy: boolean
  error: string
  onSubmit: (values: Record<string, string>) => void
  onClose: () => void
}) {
  const [values, setValues] = useState<Record<string, string>>(initial)

  return (
    <Sheet
      open
      title={title}
      onClose={onClose}
      footer={
        <>
          <PrimaryButton onClick={() => onSubmit(values)} disabled={busy}>
            {submitLabel}
          </PrimaryButton>
          <SecondaryButton onClick={onClose} disabled={busy}>
            Cancel
          </SecondaryButton>
        </>
      }
    >
      <div className="space-y-3">
        {hint ? <p className="text-label text-muted">{hint}</p> : null}
        {columns.map((column) => (
          <Field key={column.name} label={column.name} hint={column.type}>
            <TextInput
              value={values[column.name] ?? ''}
              onChange={(event) => setValues({ ...values, [column.name]: event.target.value })}
              autoCapitalize="none"
              autoCorrect="off"
            />
          </Field>
        ))}
        {error ? <ErrorNote message={error} /> : null}
      </div>
    </Sheet>
  )
}

// A table with a real flow behind it gets its own form, so nobody types an id, a
// timestamp or an order number by hand.
function createFormFor(table: string): { label: string } | null {
  switch (table) {
    case 'companies':
      return { label: 'New company' }
    case 'users':
      return { label: 'New user' }
    case 'superadmins':
      return { label: 'New account' }
    case 'counters':
      return { label: 'New counter' }
    case 'orders':
      return { label: 'New order' }
    default:
      return null
  }
}

// order_items and order_users only exist inside an order, so there is no way to
// add one on its own.
function canAddRaw(table: string): boolean {
  return table !== 'order_items' && table !== 'order_users'
}

// Companies, users and platform accounts are edited in a form; every other
// table keeps the cell grid.
function editFormFor(table: string): boolean {
  return table === 'companies' || table === 'users' || table === 'superadmins'
}
