import { useEffect, useState } from 'react'
import { api, errorMessage } from '../api'
import type { Row, TableInfo } from '../api'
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

// The superadmin's table browser. A phone cannot show a fourteen column grid,
// so each row is a card: the key on top, the first few fields under it, and
// every field one tap away. Add, edit and delete work on any table the API
// exposes.
export function Tables({ onSignOut }: { onSignOut: () => void }) {
  const [tables, setTables] = useState<TableInfo[]>([])
  const [table, setTable] = useState('')
  const [loaded, setLoaded] = useState<{ key: string; rows: Row[]; total: number } | null>(null)
  const [failure, setFailure] = useState<{ key: string; message: string } | null>(null)
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const [query, setQuery] = useState('')
  const [listError, setListError] = useState('')
  const [version, setVersion] = useState(0)
  const [expanded, setExpanded] = useState('')
  const [editing, setEditing] = useState<Row | null>(null)
  const [inserting, setInserting] = useState(false)
  const [deleting, setDeleting] = useState<Row | null>(null)
  const [busy, setBusy] = useState(false)
  const [sheetError, setSheetError] = useState('')

  const key = `${table}|${query}|${version}`
  const loading = loaded?.key !== key
  const error = listError || (failure?.key === key ? failure.message : '')
  const rows = loaded?.key === key ? loaded.rows : []
  const total = loaded?.key === key ? loaded.total : 0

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

  useEffect(() => {
    if (!table) return
    let live = true
    api
      .tablePage(table, 1, query)
      .then((answer) => {
        if (!live) return
        setLoaded({ key, rows: answer.rows, total: answer.total })
        setPage(1)
        setExpanded('')
      })
      .catch((problem) => {
        if (live) setFailure({ key, message: errorMessage(problem) })
      })
    return () => {
      live = false
    }
  }, [key, table, query])

  const info = tables.find((item) => item.name === table)

  async function loadMore() {
    if (!info || !loaded) return
    try {
      const answer = await api.tablePage(info.name, page + 1, query)
      setLoaded({ key, rows: [...loaded.rows, ...answer.rows], total: answer.total })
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
      await api.updateRow(info.name, keyOf(info, editing), changes)
      setEditing(null)
      setVersion((value) => value + 1)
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
    <Page>
      <TopBar title="Tables" subtitle="Superadmin" action={<div className="pr-1"><GhostButton onClick={onSignOut}>Sign out</GhostButton></div>} />

      <div className="border-b border-line px-4 pt-3 pb-3">
        <div className="-mx-4 flex gap-2 overflow-x-auto px-4">
          {tables.map((item) => (
            <button
              key={item.name}
              type="button"
              onClick={() => {
                setTable(item.name)
                setSearch('')
                setQuery('')
              }}
              className={`h-11 shrink-0 rounded-full px-4 text-sm font-medium ${
                item.name === table ? 'bg-ink text-white' : 'bg-surface text-muted'
              }`}
            >
              {item.name}
            </button>
          ))}
        </div>
        <div className="mt-3">
          <TextInput
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder="Search this table"
            autoCapitalize="none"
          />
        </div>
        <p className="mt-2 text-xs text-muted">
          {total} {total === 1 ? 'row' : 'rows'}
          {rows.length < total ? ` · showing ${rows.length}` : ''}
        </p>
      </div>

      <main className="flex-1 space-y-3 px-4 pt-3 pb-32">
        {error ? <ErrorNote message={error} /> : null}
        {loading && !error ? (
          <Loading />
        ) : rows.length === 0 ? (
          <p className="px-1 py-8 text-center text-sm text-muted">Nothing in this table.</p>
        ) : (
          <>
            {info
              ? rows.map((row, index) => {
                  const key = keyOf(info, row)
                  const id = Object.values(key).join('|') || String(index)
                  return (
                    <RowCard
                      key={id}
                      info={info}
                      row={row}
                      expanded={expanded === id}
                      onToggle={() => setExpanded(expanded === id ? '' : id)}
                      onEdit={() => {
                        setSheetError('')
                        setEditing(row)
                      }}
                      onDelete={() => setDeleting(row)}
                    />
                  )
                })
              : null}
            {rows.length < total ? (
              <SecondaryButton onClick={loadMore}>Load more</SecondaryButton>
            ) : null}
          </>
        )}
      </main>

      <FooterBar>
        <PrimaryButton
          onClick={() => {
            setSheetError('')
            setInserting(true)
          }}
          disabled={!info}
        >
          Add row
        </PrimaryButton>
      </FooterBar>

      {info && editing ? (
        <RowForm
          key={`edit-${Object.values(keyOf(info, editing)).join('|')}`}
          title={`Edit ${info.name}`}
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

      {info && inserting ? (
        <RowForm
          key="insert"
          title={`New row in ${info.name}`}
          columns={info.columns.filter((column) => column.name !== 'password_hash')}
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

function keyOf(info: TableInfo, row: Row): Record<string, string> {
  const key: Record<string, string> = {}
  for (const column of info.primaryKey) key[column] = row[column] ?? ''
  return key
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
    <div className="rounded-2xl bg-surface p-4">
      <div className="flex items-start justify-between gap-2">
        <button type="button" onClick={onToggle} className="min-w-0 flex-1 text-left">
          <p className="truncate text-sm font-medium">{key}</p>
          <p className="mt-0.5 text-xs text-muted">{expanded ? 'Tap to close' : 'Tap to see every field'}</p>
        </button>
        <div className="flex shrink-0 gap-1">
          <GhostButton onClick={onEdit}>Edit</GhostButton>
          <GhostButton tone="danger" onClick={onDelete}>
            Delete
          </GhostButton>
        </div>
      </div>
      <dl className="mt-3 space-y-1">
        {shown.map((column) => (
          <div key={column.name} className="flex gap-3 text-sm">
            <dt className="w-28 shrink-0 truncate text-muted">{column.name}</dt>
            <dd className="min-w-0 flex-1 truncate">{row[column.name] ?? '—'}</dd>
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
        {hint ? <p className="text-xs text-muted">{hint}</p> : null}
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
