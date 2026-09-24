import { useCallback, useEffect, useMemo, useState, type CSSProperties, type FormEvent } from 'react'
import { del, get, patch, post } from '../lib/api'
import { Button } from '../ui/Button'
import { Card, Field, TextArea } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

type StoreCat = {
  id: string
  parent_id?: string | null
  title: string
  description: string
  status: number
  sort_order: number
  child_count?: number
}

type ListResp<T> = { items: T[] }

const selectStyle: CSSProperties = {
  height: 36,
  borderRadius: 8,
  border: '1px solid var(--line)',
  padding: '0 10px',
  background: 'var(--surface)',
  fontSize: 13,
}

type TreeNode = StoreCat & { children: TreeNode[]; depth: number }

function buildTree(flat: StoreCat[]): TreeNode[] {
  const map = new Map<string, TreeNode>()
  for (const c of flat) {
    map.set(c.id, { ...c, children: [], depth: 0 })
  }
  const roots: TreeNode[] = []
  for (const c of flat) {
    const node = map.get(c.id)!
    if (c.parent_id && map.has(c.parent_id)) {
      const parent = map.get(c.parent_id)!
      node.depth = parent.depth + 1
      parent.children.push(node)
    } else {
      roots.push(node)
    }
  }
  const sortRec = (nodes: TreeNode[]) => {
    nodes.sort((a, b) => a.sort_order - b.sort_order || a.title.localeCompare(b.title))
    nodes.forEach((n) => sortRec(n.children))
  }
  sortRec(roots)
  return roots
}

function flattenTree(nodes: TreeNode[]): TreeNode[] {
  const out: TreeNode[] = []
  const walk = (list: TreeNode[]) => {
    for (const n of list) {
      out.push(n)
      walk(n.children)
    }
  }
  walk(nodes)
  return out
}

export function StorePage() {
  const [items, setItems] = useState<StoreCat[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [busy, setBusy] = useState(false)
  const [statusFilter, setStatusFilter] = useState('')

  const [editing, setEditing] = useState<StoreCat | null>(null)
  const [creating, setCreating] = useState(false)
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [status, setStatus] = useState(1)
  const [parentId, setParentId] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    const params = new URLSearchParams()
    if (statusFilter !== '') params.set('status', statusFilter)
    const r = await get<ListResp<StoreCat>>(`/v1/admin/store-categories?${params}`)
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setItems(r.data.items || [])
  }, [statusFilter])

  useEffect(() => {
    void load()
  }, [load])

  const tree = useMemo(() => buildTree(items), [items])
  const flat = useMemo(() => flattenTree(tree), [tree])

  const startCreateRoot = () => {
    setCreating(true)
    setEditing(null)
    setTitle('')
    setDescription('')
    setStatus(1)
    setParentId('')
    setError('')
    setOk('')
  }

  const startCreateChild = (parent: StoreCat) => {
    setCreating(true)
    setEditing(null)
    setTitle('')
    setDescription('')
    setStatus(1)
    setParentId(parent.id)
    setError('')
    setOk('')
  }

  const startEdit = (c: StoreCat) => {
    setCreating(false)
    setEditing(c)
    setTitle(c.title)
    setDescription(c.description)
    setStatus(c.status)
    setParentId(c.parent_id || '')
    setError('')
    setOk('')
  }

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    const body = {
      title: title.trim(),
      description,
      status,
      sort_order: editing?.sort_order ?? 0,
      parent_id: parentId || undefined,
      clear_parent: !parentId && !!editing,
    }
    const r = creating
      ? await post<StoreCat>('/v1/admin/store-categories', {
          title: body.title,
          description: body.description,
          status: body.status,
          sort_order: body.sort_order,
          parent_id: body.parent_id,
        })
      : await patch<StoreCat>(`/v1/admin/store-categories/${editing?.id}`, body)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(creating ? 'Category created.' : 'Saved.')
    setCreating(false)
    setEditing(r.data)
    setParentId(r.data.parent_id || '')
    await load()
  }

  const onDelete = async () => {
    if (!editing) return
    const kids = editing.child_count ?? 0
    const msg =
      kids > 0
        ? `Delete “${editing.title}” and its ${kids} sub-categor${kids === 1 ? 'y' : 'ies'}?`
        : `Delete “${editing.title}”?`
    if (!window.confirm(msg)) return
    setBusy(true)
    const r = await del(`/v1/admin/store-categories/${editing.id}`)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk('Deleted.')
    setEditing(null)
    setCreating(false)
    await load()
  }

  const parentOptions = flat.filter((n) => !editing || n.id !== editing.id)

  if (loading && items.length === 0) return <PageLoader label="Loading store…" />

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div className="page-head">
        <h1>Store</h1>
        <p>
          Build the shop tree: create a top category, then add sub-categories under it. Toggle Active / Inactive on any
          level.
        </p>
      </div>

      <div className="catalog-split">
        <Card
          title="Category tree"
          actions={
            <Button size="sm" onClick={startCreateRoot}>
              + Top category
            </Button>
          }
        >
          <div className="filters filters-compact" style={{ marginBottom: 10 }}>
            <label className="field-label" style={{ maxWidth: 160 }}>
              Show
              <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)} style={selectStyle}>
                <option value="">All</option>
                <option value="1">Active only</option>
                <option value="0">Inactive only</option>
              </select>
            </label>
          </div>

          {error && !creating && !editing ? <div className="err-banner">{error}</div> : null}

          {flat.length === 0 ? (
            <p className="muted">No categories yet. Add a top category to start.</p>
          ) : (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
              {flat.map((n) => (
                <div
                  key={n.id}
                  className={`tree-row${editing?.id === n.id && !creating ? ' is-selected' : ''}`}
                  style={{ paddingLeft: 10 + n.depth * 18 }}
                  onClick={() => startEdit(n)}
                >
                  <span style={{ flex: 1, minWidth: 0 }}>
                    <strong style={{ fontSize: 14 }}>{n.title}</strong>
                    {n.child_count ? (
                      <span className="muted" style={{ marginLeft: 8, fontSize: 12 }}>
                        {n.child_count} sub
                      </span>
                    ) : null}
                  </span>
                  <span className={`status-pill ${n.status === 1 ? 'on' : 'off'}`}>
                    {n.status === 1 ? 'Active' : 'Off'}
                  </span>
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    style={{ minWidth: 0, padding: '0 8px' }}
                    onClick={(e) => {
                      e.stopPropagation()
                      startCreateChild(n)
                    }}
                  >
                    + Sub
                  </Button>
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card
          title={
            creating
              ? parentId
                ? 'New sub-category'
                : 'New top category'
              : editing
                ? 'Edit category'
                : 'Details'
          }
        >
          {!creating && !editing ? (
            <p className="muted">Select a category in the tree, or create a top / sub category.</p>
          ) : (
            <form className="form-grid" onSubmit={(e) => void onSubmit(e)}>
              {error ? <div className="err-banner">{error}</div> : null}
              {ok ? <div className="ok-banner">{ok}</div> : null}

              <Field label="Title *" value={title} onChange={(e) => setTitle(e.target.value)} required />
              <TextArea label="Description" value={description} onChange={(e) => setDescription(e.target.value)} />

              <label className="field-label">
                Parent category
                <select value={parentId} onChange={(e) => setParentId(e.target.value)} style={selectStyle}>
                  <option value="">None — top level</option>
                  {parentOptions.map((n) => (
                    <option key={n.id} value={n.id}>
                      {'—'.repeat(n.depth)} {n.title}
                    </option>
                  ))}
                </select>
                <span className="muted" style={{ fontWeight: 400, fontSize: 12 }}>
                  Pick a parent to nest this under another category.
                </span>
              </label>

              <label className="field-label">
                Status
                <select value={status} onChange={(e) => setStatus(Number(e.target.value))} style={selectStyle}>
                  <option value={1}>Active</option>
                  <option value={0}>Inactive</option>
                </select>
              </label>

              <div className="form-actions">
                <Button type="submit" size="sm" loading={busy}>
                  {creating ? 'Create' : 'Save'}
                </Button>
                {!creating && editing ? (
                  <Button type="button" size="sm" variant="danger" loading={busy} onClick={() => void onDelete()}>
                    Delete
                  </Button>
                ) : null}
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    setCreating(false)
                    setEditing(null)
                  }}
                >
                  Cancel
                </Button>
              </div>
            </form>
          )}
        </Card>
      </div>
    </div>
  )
}
