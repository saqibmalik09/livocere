import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { del, get, patch, post, putBytes } from '../lib/api'
import { mediaUrl, useAuth } from '../lib/auth'
import { Button } from '../ui/Button'
import { Card, Field, TextArea } from '../ui/Field'
import { Loader, PageLoader } from '../ui/Loader'

type Category = {
  id: string
  title: string
  description: string
  status: number
  sort_order: number
  gift_count?: number
}

type Gift = {
  id: string
  category_id: string
  category_title?: string
  title: string
  description: string
  coin_price: number
  listing_key: string
  animation_key: string
  animation_mime: string
  status: number
  sort_order: number
  created_at: string
}

type ListResp<T> = { items: T[]; next_cursor?: string }

export function GiftsPage() {
  const [tab, setTab] = useState<'gifts' | 'categories'>('gifts')
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <div className="page-head">
        <h1>Gifts</h1>
        <p>
          Manage gift categories and the catalog. Each gift has a list image, optional animation (image or MP4), and a
          coin price. Categories can be active or inactive.
        </p>
      </div>
      <div className="tabs">
        <button type="button" className={`tab${tab === 'gifts' ? ' is-active' : ''}`} onClick={() => setTab('gifts')}>
          Gifts
        </button>
        <button
          type="button"
          className={`tab${tab === 'categories' ? ' is-active' : ''}`}
          onClick={() => setTab('categories')}
        >
          Categories
        </button>
      </div>
      {tab === 'gifts' ? <GiftsPanel /> : <CategoriesPanel />}
    </div>
  )
}

function CategoriesPanel() {
  const [items, setItems] = useState<Category[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [editing, setEditing] = useState<Category | null>(null)
  const [creating, setCreating] = useState(false)
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [status, setStatus] = useState(1)
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    const r = await get<ListResp<Category>>('/v1/admin/gift-categories')
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setItems(r.data.items || [])
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const startCreate = () => {
    setCreating(true)
    setEditing(null)
    setTitle('')
    setDescription('')
    setStatus(1)
    setError('')
    setOk('')
  }

  const startEdit = (c: Category) => {
    setCreating(false)
    setEditing(c)
    setTitle(c.title)
    setDescription(c.description)
    setStatus(c.status)
    setError('')
    setOk('')
  }

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    const body = { title: title.trim(), description, status, sort_order: editing?.sort_order ?? 0 }
    const r = creating
      ? await post<Category>('/v1/admin/gift-categories', body)
      : await patch<Category>(`/v1/admin/gift-categories/${editing?.id}`, body)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(creating ? 'Category created.' : 'Category saved.')
    setCreating(false)
    setEditing(r.data)
    await load()
  }

  if (loading) return <PageLoader label="Loading categories…" />

  return (
    <div style={{ display: 'grid', gridTemplateColumns: '1fr minmax(280px, 360px)', gap: 16 }} className="roles-layout">
      <Card title="All categories">
        {error && !creating && !editing ? <div className="err-banner">{error}</div> : null}
        <div style={{ marginBottom: 12 }}>
          <Button size="sm" onClick={startCreate}>
            New category
          </Button>
        </div>
        <div style={{ overflowX: 'auto' }}>
          <table className="table">
            <thead>
              <tr>
                <th>Title</th>
                <th>Status</th>
                <th>Gifts</th>
              </tr>
            </thead>
            <tbody>
              {items.map((c) => (
                <tr key={c.id} className="row-link" onClick={() => startEdit(c)}>
                  <td>
                    <strong>{c.title}</strong>
                    {c.description ? <div className="muted">{c.description}</div> : null}
                  </td>
                  <td>
                    <span className={`status-pill ${c.status === 1 ? 'on' : 'off'}`}>
                      {c.status === 1 ? 'Active' : 'Inactive'}
                    </span>
                  </td>
                  <td>{c.gift_count ?? 0}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>

      <Card title={creating ? 'Create category' : editing ? 'Edit category' : 'Details'}>
        {!creating && !editing ? (
          <p className="muted">Select a category or create one. Title is required; description is optional.</p>
        ) : (
          <form className="form-grid" onSubmit={(e) => void onSubmit(e)}>
            {error ? <div className="err-banner">{error}</div> : null}
            {ok ? <div className="ok-banner">{ok}</div> : null}
            <Field label="Title" value={title} onChange={(e) => setTitle(e.target.value)} required />
            <TextArea label="Description" value={description} onChange={(e) => setDescription(e.target.value)} />
            <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <span style={{ fontSize: 13, fontWeight: 600 }}>Status</span>
              <select
                value={status}
                onChange={(e) => setStatus(Number(e.target.value))}
                style={{ height: 'var(--field-h)', borderRadius: 8, border: '1px solid var(--line)', padding: '0 12px' }}
              >
                <option value={1}>Active</option>
                <option value={0}>Inactive</option>
              </select>
            </label>
            <Button type="submit" loading={busy}>
              {creating ? 'Create' : 'Save'}
            </Button>
          </form>
        )}
      </Card>
      <style>{`@media (max-width:800px){ .roles-layout{grid-template-columns:1fr!important} }`}</style>
    </div>
  )
}

function GiftsPanel() {
  const { mediaBase } = useAuth()
  const [categories, setCategories] = useState<Category[]>([])
  const [items, setItems] = useState<Gift[]>([])
  const [loading, setLoading] = useState(true)
  const [more, setMore] = useState(false)
  const [cursor, setCursor] = useState<string | undefined>()
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [busy, setBusy] = useState(false)

  const [q, setQ] = useState('')
  const [query, setQuery] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [sort, setSort] = useState('newest')

  const [editing, setEditing] = useState<Gift | null>(null)
  const [creating, setCreating] = useState(false)
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [coinPrice, setCoinPrice] = useState(100)
  const [cat, setCat] = useState('')
  const [status, setStatus] = useState(1)
  const [listingKey, setListingKey] = useState('')
  const [animKey, setAnimKey] = useState('')
  const [animMime, setAnimMime] = useState('')
  const [previewOpen, setPreviewOpen] = useState(false)

  const listingRef = useRef<HTMLInputElement>(null)
  const animRef = useRef<HTMLInputElement>(null)

  const loadCats = useCallback(async () => {
    const r = await get<ListResp<Category>>('/v1/admin/gift-categories')
    if (r.ok) setCategories(r.data.items || [])
  }, [])

  const loadGifts = useCallback(
    async (reset: boolean, nextCursor?: string) => {
      if (reset) setLoading(true)
      else setMore(true)
      setError('')
      const params = new URLSearchParams({ limit: '30', sort })
      if (query) params.set('q', query)
      if (categoryId) params.set('category_id', categoryId)
      if (statusFilter !== '') params.set('status', statusFilter)
      if (nextCursor) {
        const parts = nextCursor.split('|')
        if (parts[0] === 'newest' && parts[1] && parts[2]) {
          params.set('after_at', parts[1])
          params.set('after_id', parts[2])
        } else if (parts[0] === 'price' && parts[1] && parts[2]) {
          params.set('after_price', parts[1])
          params.set('after_id', parts[2])
        } else if (parts[0] === 'title' && parts[1] && parts[2]) {
          params.set('after_title', parts[1])
          params.set('after_id', parts[2])
        }
      }
      const r = await get<ListResp<Gift>>(`/v1/admin/gifts?${params}`)
      setLoading(false)
      setMore(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      const list = r.data.items || []
      setItems((prev) => (reset ? list : [...prev, ...list]))
      setCursor(r.data.next_cursor || undefined)
    },
    [query, categoryId, statusFilter, sort],
  )

  useEffect(() => {
    void loadCats()
  }, [loadCats])

  useEffect(() => {
    void loadGifts(true)
  }, [loadGifts])

  const fillForm = (g: Gift | null) => {
    if (!g) {
      setTitle('')
      setDescription('')
      setCoinPrice(100)
      setCat(categories[0]?.id || '')
      setStatus(1)
      setListingKey('')
      setAnimKey('')
      setAnimMime('')
      return
    }
    setTitle(g.title)
    setDescription(g.description)
    setCoinPrice(g.coin_price)
    setCat(g.category_id)
    setStatus(g.status)
    setListingKey(g.listing_key)
    setAnimKey(g.animation_key)
    setAnimMime(g.animation_mime)
  }

  const startCreate = () => {
    setCreating(true)
    setEditing(null)
    fillForm(null)
    setError('')
    setOk('')
  }

  const startEdit = (g: Gift) => {
    setCreating(false)
    setEditing(g)
    fillForm(g)
    setError('')
    setOk('')
  }

  const uploadFile = async (kind: 'listing' | 'anim', file: File) => {
    const ext = file.name.includes('.') ? file.name.split('.').pop() : ''
    const r = await putBytes<{ key: string; mime: string }>(
      `/v1/admin/gifts/upload?kind=${kind}&ext=${encodeURIComponent(ext || '')}`,
      file,
      file.type || 'application/octet-stream',
    )
    if (!r.ok) throw new Error(r.message)
    return r.data
  }

  const onListingPick = async (file: File | null) => {
    if (!file) return
    setBusy(true)
    setError('')
    try {
      const up = await uploadFile('listing', file)
      setListingKey(up.key)
      setOk('Listing image uploaded.')
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Upload failed')
    }
    setBusy(false)
  }

  const onAnimPick = async (file: File | null) => {
    if (!file) return
    setBusy(true)
    setError('')
    try {
      const up = await uploadFile('anim', file)
      setAnimKey(up.key)
      setAnimMime(up.mime)
      setOk('Animation uploaded.')
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Upload failed')
    }
    setBusy(false)
  }

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    if (!cat) {
      setError('Pick a category first.')
      return
    }
    setBusy(true)
    setError('')
    setOk('')
    const body = {
      category_id: cat,
      title: title.trim(),
      description,
      coin_price: coinPrice,
      status,
      listing_key: listingKey,
      animation_key: animKey,
      animation_mime: animMime,
      sort_order: editing?.sort_order ?? 0,
    }
    const r = creating
      ? await post<Gift>('/v1/admin/gifts', body)
      : await patch<Gift>(`/v1/admin/gifts/${editing?.id}`, body)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(creating ? 'Gift created.' : 'Gift saved.')
    setCreating(false)
    setEditing(r.data)
    fillForm(r.data)
    await loadGifts(true)
  }

  const onDelete = async () => {
    if (!editing) return
    if (!window.confirm(`Delete gift “${editing.title}”?`)) return
    setBusy(true)
    const r = await del(`/v1/admin/gifts/${editing.id}`)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk('Gift deleted.')
    setEditing(null)
    setCreating(false)
    await loadGifts(true)
  }

  const listingUrl = mediaUrl(mediaBase, listingKey)
  const animUrl = mediaUrl(mediaBase, animKey)

  return (
    <div style={{ display: 'grid', gridTemplateColumns: '1fr minmax(300px, 400px)', gap: 16 }} className="roles-layout">
      <Card title="Gift catalog">
        <form
          className="filters"
          onSubmit={(e) => {
            e.preventDefault()
            setQuery(q.trim())
          }}
        >
          <Field label="Search title" value={q} onChange={(e) => setQ(e.target.value)} placeholder="prefix…" />
          <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <span style={{ fontSize: 13, fontWeight: 600 }}>Category</span>
            <select
              value={categoryId}
              onChange={(e) => setCategoryId(e.target.value)}
              style={{ height: 'var(--field-h)', borderRadius: 8, border: '1px solid var(--line)', padding: '0 10px' }}
            >
              <option value="">All</option>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.title}
                </option>
              ))}
            </select>
          </label>
          <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <span style={{ fontSize: 13, fontWeight: 600 }}>Status</span>
            <select
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value)}
              style={{ height: 'var(--field-h)', borderRadius: 8, border: '1px solid var(--line)', padding: '0 10px' }}
            >
              <option value="">All</option>
              <option value="1">Active</option>
              <option value="0">Inactive</option>
            </select>
          </label>
          <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <span style={{ fontSize: 13, fontWeight: 600 }}>Sort</span>
            <select
              value={sort}
              onChange={(e) => setSort(e.target.value)}
              style={{ height: 'var(--field-h)', borderRadius: 8, border: '1px solid var(--line)', padding: '0 10px' }}
            >
              <option value="newest">Newest</option>
              <option value="price_asc">Price ↑</option>
              <option value="price_desc">Price ↓</option>
              <option value="title">Title A–Z</option>
            </select>
          </label>
          <Button type="submit" style={{ alignSelf: 'flex-end' }}>
            Apply
          </Button>
        </form>

        <div style={{ marginBottom: 12 }}>
          <Button size="sm" onClick={startCreate} disabled={categories.length === 0}>
            New gift
          </Button>
          {categories.length === 0 ? <span className="muted" style={{ marginLeft: 10 }}>Create a category first.</span> : null}
        </div>

        {error && !creating && !editing ? <div className="err-banner">{error}</div> : null}

        {loading && items.length === 0 ? (
          <div style={{ display: 'flex', justifyContent: 'center', padding: 24 }}>
            <Loader />
          </div>
        ) : (
          <div style={{ overflowX: 'auto' }}>
            <table className="table">
              <thead>
                <tr>
                  <th>Preview</th>
                  <th>Title</th>
                  <th>Category</th>
                  <th>Coins</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {items.map((g) => {
                  const thumb = mediaUrl(mediaBase, g.listing_key)
                  return (
                    <tr key={g.id} className="row-link" onClick={() => startEdit(g)}>
                      <td>
                        {thumb ? (
                          <img className="thumb" src={thumb} alt="" loading="lazy" />
                        ) : (
                          <div className="thumb" />
                        )}
                      </td>
                      <td>
                        <strong>{g.title}</strong>
                      </td>
                      <td>{g.category_title || '—'}</td>
                      <td>{g.coin_price.toLocaleString()}</td>
                      <td>
                        <span className={`status-pill ${g.status === 1 ? 'on' : 'off'}`}>
                          {g.status === 1 ? 'Active' : 'Inactive'}
                        </span>
                      </td>
                    </tr>
                  )
                })}
                {items.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="muted" style={{ padding: 20 }}>
                      No gifts yet.
                    </td>
                  </tr>
                ) : null}
              </tbody>
            </table>
          </div>
        )}

        {cursor ? (
          <div style={{ marginTop: 14, display: 'flex', justifyContent: 'center' }}>
            <Button variant="secondary" loading={more} onClick={() => void loadGifts(false, cursor)}>
              Load more
            </Button>
          </div>
        ) : null}
      </Card>

      <Card title={creating ? 'Create gift' : editing ? 'Edit gift' : 'Gift editor'}>
        {!creating && !editing ? (
          <p className="muted">Select a gift from the table or create a new one.</p>
        ) : (
          <form className="form-grid" onSubmit={(e) => void onSubmit(e)}>
            {error ? <div className="err-banner">{error}</div> : null}
            {ok ? <div className="ok-banner">{ok}</div> : null}
            <Field label="Title" value={title} onChange={(e) => setTitle(e.target.value)} required />
            <TextArea label="Description" value={description} onChange={(e) => setDescription(e.target.value)} />
            <Field
              label="Amount (coins)"
              type="number"
              min={0}
              value={coinPrice}
              onChange={(e) => setCoinPrice(Number(e.target.value) || 0)}
              required
            />
            <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <span style={{ fontSize: 13, fontWeight: 600 }}>Category</span>
              <select
                value={cat}
                onChange={(e) => setCat(e.target.value)}
                required
                style={{ height: 'var(--field-h)', borderRadius: 8, border: '1px solid var(--line)', padding: '0 12px' }}
              >
                <option value="">Select…</option>
                {categories.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.title} {c.status !== 1 ? '(inactive)' : ''}
                  </option>
                ))}
              </select>
            </label>
            <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <span style={{ fontSize: 13, fontWeight: 600 }}>Status</span>
              <select
                value={status}
                onChange={(e) => setStatus(Number(e.target.value))}
                style={{ height: 'var(--field-h)', borderRadius: 8, border: '1px solid var(--line)', padding: '0 12px' }}
              >
                <option value={1}>Active</option>
                <option value={0}>Inactive</option>
              </select>
            </label>

            <div>
              <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 6 }}>Listing image</div>
              <input
                ref={listingRef}
                type="file"
                accept="image/jpeg,image/png,image/webp,image/gif,image/svg+xml"
                hidden
                onChange={(e) => void onListingPick(e.target.files?.[0] || null)}
              />
              <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
                <Button type="button" variant="secondary" size="sm" loading={busy} onClick={() => listingRef.current?.click()}>
                  Upload listing
                </Button>
                {listingUrl ? <img className="thumb" src={listingUrl} alt="" /> : null}
              </div>
            </div>

            <div>
              <div style={{ fontSize: 13, fontWeight: 600, marginBottom: 6 }}>Animation</div>
              <p className="muted" style={{ margin: '0 0 8px' }}>
                PNG, SVG, JPEG, WebP, GIF, or MP4
              </p>
              <input
                ref={animRef}
                type="file"
                accept="image/jpeg,image/png,image/webp,image/gif,image/svg+xml,video/mp4,video/webm"
                hidden
                onChange={(e) => void onAnimPick(e.target.files?.[0] || null)}
              />
              <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                <Button type="button" variant="secondary" size="sm" loading={busy} onClick={() => animRef.current?.click()}>
                  Upload animation
                </Button>
                {animUrl ? (
                  <Button type="button" variant="ghost" size="sm" onClick={() => setPreviewOpen(true)}>
                    Preview
                  </Button>
                ) : null}
              </div>
            </div>

            <div className="form-actions">
              <Button type="submit" loading={busy}>
                {creating ? 'Create gift' : 'Save'}
              </Button>
              {!creating && editing ? (
                <Button type="button" variant="danger" loading={busy} onClick={() => void onDelete()}>
                  Delete
                </Button>
              ) : null}
            </div>
          </form>
        )}
      </Card>

      {previewOpen && animUrl ? (
        <div
          className="admin-backdrop"
          style={{ zIndex: 50, display: 'grid', placeItems: 'center' }}
          onClick={() => setPreviewOpen(false)}
        >
          <div className="preview-box" style={{ maxWidth: 480, width: '90%', background: '#fff' }} onClick={(e) => e.stopPropagation()}>
            {animMime.startsWith('video/') ? (
              <video src={animUrl} controls autoPlay muted playsInline style={{ maxHeight: 360 }} />
            ) : (
              <img src={animUrl} alt="Animation preview" style={{ maxHeight: 360 }} />
            )}
            <Button variant="secondary" size="sm" style={{ marginTop: 12 }} onClick={() => setPreviewOpen(false)}>
              Close
            </Button>
          </div>
        </div>
      ) : null}

      <style>{`@media (max-width:800px){ .roles-layout{grid-template-columns:1fr!important} }`}</style>
    </div>
  )
}
