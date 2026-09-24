import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { del, get, patch, post } from '../lib/api'
import { Button } from '../ui/Button'
import { Card, Field } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

export type Perm = {
  id: number
  slug: string
  name: string
  category: string
  is_system?: boolean
}

export type Role = {
  id: number
  slug: string
  name: string
  scope: number
  is_system: boolean
  parent_role_id?: number | null
  permissions: string[]
  referral_target_role_ids?: number[]
  referral_target_slugs?: string[]
}

export type Catalog = {
  roles: Role[]
  permissions: Perm[]
  referral?: { code_length: number }
}

type Member = {
  user_id: string
  username: string
  full_name: string
  referral_code?: string
}

export function RolesPage() {
  const [catalog, setCatalog] = useState<Catalog | null>(null)
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [creating, setCreating] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [members, setMembers] = useState<Member[]>([])

  const [title, setTitle] = useState('')
  const [slug, setSlug] = useState('')
  const [parentId, setParentId] = useState<string>('')
  const [permSet, setPermSet] = useState<Set<string>>(new Set())
  const [targetSet, setTargetSet] = useState<Set<string>>(new Set())

  const load = useCallback(async () => {
    const r = await get<Catalog>('/v1/rbac/catalog')
    if (!r.ok) {
      setError(r.message)
      return
    }
    setCatalog(r.data)
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const selected = useMemo(
    () => catalog?.roles.find((r) => r.id === selectedId) || null,
    [catalog, selectedId],
  )

  const fillFromRole = (role: Role | null) => {
    if (!role) {
      setTitle('')
      setSlug('')
      setParentId('')
      setPermSet(new Set())
      setTargetSet(new Set())
      return
    }
    setTitle(role.name)
    setSlug(role.slug)
    setParentId(role.parent_role_id ? String(role.parent_role_id) : '')
    setPermSet(new Set(role.permissions || []))
    setTargetSet(new Set(role.referral_target_slugs || []))
  }

  const startCreate = () => {
    setCreating(true)
    setSelectedId(null)
    fillFromRole(null)
    setMembers([])
    setError('')
    setOk('')
  }

  const selectRole = async (role: Role) => {
    setCreating(false)
    setSelectedId(role.id)
    fillFromRole(role)
    setError('')
    setOk('')
    const r = await get<{ items: Member[] }>(`/v1/rbac/roles/${role.id}/members`)
    if (r.ok) {
      setMembers(r.data.items || [])
    } else {
      setMembers([])
    }
  }

  const permsByCategory = useMemo(() => {
    const map = new Map<string, Perm[]>()
    for (const p of catalog?.permissions || []) {
      const list = map.get(p.category) || []
      list.push(p)
      map.set(p.category, list)
    }
    return [...map.entries()].sort(([a], [b]) => a.localeCompare(b))
  }, [catalog])

  const togglePerm = (slug: string) => {
    setPermSet((prev) => {
      const next = new Set(prev)
      if (next.has(slug)) next.delete(slug)
      else next.add(slug)
      return next
    })
  }

  const toggleTarget = (slug: string) => {
    setTargetSet((prev) => {
      const next = new Set(prev)
      if (next.has(slug)) next.delete(slug)
      else next.add(slug)
      return next
    })
  }

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    setOk('')
    const parent_role_id = parentId ? Number(parentId) : null
    const body = {
      name: title.trim(),
      slug: slug.trim().toLowerCase(),
      parent_role_id: parent_role_id || undefined,
      clear_parent: !parent_role_id && !creating,
      permissions: [...permSet],
      set_permissions: true,
      referral_target_roles: [...targetSet],
      set_referral_targets: true,
    }
    const r = creating
      ? await post<Role>('/v1/rbac/roles', {
          name: body.name,
          slug: body.slug,
          parent_role_id: body.parent_role_id,
          permissions: body.permissions,
          referral_target_roles: body.referral_target_roles,
        })
      : await patch<Role>(`/v1/rbac/roles/${selectedId}`, body)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk(creating ? 'Role created. People with this role will see only the permissions you checked.' : 'Role saved.')
    setCreating(false)
    await load()
    setSelectedId(r.data.id)
    fillFromRole(r.data)
  }

  const onDelete = async () => {
    if (!selected || selected.is_system) return
    if (!window.confirm(`Delete role “${selected.name}”? This cannot be undone.`)) return
    setBusy(true)
    const r = await del(`/v1/rbac/roles/${selected.id}`)
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setOk('Role deleted.')
    setSelectedId(null)
    fillFromRole(null)
    setMembers([])
    await load()
  }

  if (!catalog) return <PageLoader label="Loading roles…" />

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
      <div className="page-head" style={{ display: 'flex', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
        <div>
          <h1>Roles</h1>
          <p>
            A role is a job title (Admin, Agency, Host…). Give it sidebar abilities below, choose who it reports to,
            and which lower roles may use its referral codes.
          </p>
        </div>
        <Button onClick={startCreate}>New role</Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'minmax(220px, 280px) 1fr',
          gap: 16,
        }}
        className="roles-layout"
      >
        <Card title="All roles">
          <div className="role-list">
            {catalog.roles.map((role) => (
              <button
                key={role.id}
                type="button"
                className={`role-row${selectedId === role.id && !creating ? ' is-selected' : ''}`}
                onClick={() => void selectRole(role)}
              >
                <div style={{ minWidth: 0 }}>
                  <div className="role-row-title">{role.name}</div>
                  <div className="role-row-meta">
                    {role.slug}
                    {role.is_system ? ' · system' : ''}
                    {role.parent_role_id
                      ? ` · reports to ${catalog.roles.find((r) => r.id === role.parent_role_id)?.name || role.parent_role_id}`
                      : ''}
                  </div>
                </div>
              </button>
            ))}
          </div>
        </Card>

        <Card title={creating ? 'Create role' : selected ? `Edit · ${selected.name}` : 'Select a role'}>
          {!creating && !selected ? (
            <p className="muted">Pick a role on the left, or create a new one. Each checkbox is an ability people with that role get in the console and apps.</p>
          ) : (
            <form className="form-grid" onSubmit={(e) => void onSubmit(e)}>
              <Field
                label="Title"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                required
                hint="Shown in the console — e.g. Agency Manager"
              />
              <Field
                label="Slug"
                value={slug}
                onChange={(e) => setSlug(e.target.value)}
                required
                disabled={!creating}
                hint="Stable id in APIs — lowercase, e.g. agency_manager"
              />

              <label style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <span style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-soft)' }}>Reports to (upline)</span>
                <select
                  value={parentId}
                  onChange={(e) => setParentId(e.target.value)}
                  style={{
                    height: 'var(--field-h)',
                    padding: '0 12px',
                    borderRadius: 'var(--radius-sm)',
                    border: '1px solid var(--line)',
                    background: 'var(--surface)',
                  }}
                >
                  <option value="">No upline — top of the tree</option>
                  {(catalog.roles || [])
                    .filter((r) => r.id !== selectedId)
                    .map((r) => (
                      <option key={r.id} value={r.id}>
                        {r.name} ({r.slug})
                      </option>
                    ))}
                </select>
                <span className="muted">Example: Agency reports to Admin. Hosts report to Agency.</span>
              </label>

              <div>
                <div style={{ fontSize: 13, fontWeight: 700, marginBottom: 6 }}>Who can use this role’s referral codes?</div>
                <p className="muted" style={{ marginTop: 0 }}>
                  Pick the lower roles that may join under someone holding this role. Admin codes can onboard Agencies;
                  Agency codes can onboard Hosts.
                </p>
                <div className="perm-grid" style={{ marginTop: 8 }}>
                  {catalog.roles
                    .filter((r) => r.slug !== slug)
                    .map((r) => (
                      <label key={r.id} className="perm-check">
                        <input
                          type="checkbox"
                          checked={targetSet.has(r.slug)}
                          onChange={() => toggleTarget(r.slug)}
                        />
                        <span>
                          <strong>{r.name}</strong>
                          <div className="muted">{r.slug}</div>
                        </span>
                      </label>
                    ))}
                </div>
              </div>

              <div>
                <div style={{ fontSize: 13, fontWeight: 700, marginBottom: 6 }}>Permissions (sidebar & actions)</div>
                <p className="muted" style={{ marginTop: 0 }}>
                  Check what this role may open and do. Example: “Create and edit roles” shows the Roles page;
                  “Grant permissions” shows Permissions.
                </p>
                {permsByCategory.map(([cat, list]) => (
                  <div key={cat} style={{ marginTop: 14 }}>
                    <div style={{ fontSize: 12, fontWeight: 700, textTransform: 'uppercase', color: 'var(--muted)', marginBottom: 8 }}>
                      {cat}
                    </div>
                    <div className="perm-grid">
                      {list.map((p) => (
                        <label key={p.slug} className="perm-check">
                          <input
                            type="checkbox"
                            checked={permSet.has(p.slug)}
                            onChange={() => togglePerm(p.slug)}
                          />
                          <span>
                            <strong>{p.name}</strong>
                            <div className="muted">{p.slug}</div>
                          </span>
                        </label>
                      ))}
                    </div>
                  </div>
                ))}
              </div>

              <div className="form-actions">
                <Button type="submit" loading={busy}>
                  {creating ? 'Create role' : 'Save changes'}
                </Button>
                {!creating && selected && !selected.is_system ? (
                  <Button type="button" variant="danger" loading={busy} onClick={() => void onDelete()}>
                    Delete
                  </Button>
                ) : null}
              </div>
            </form>
          )}

          {!creating && selected ? (
            <div style={{ marginTop: 22 }}>
              <h3 style={{ margin: '0 0 8px', fontSize: 14 }}>People in this role</h3>
              {members.length === 0 ? (
                <p className="muted">No one holds this role yet. When they do, their referral code appears here.</p>
              ) : (
                <div style={{ overflowX: 'auto' }}>
                  <table className="table">
                    <thead>
                      <tr>
                        <th>Name</th>
                        <th>Username</th>
                        <th>Referral code</th>
                      </tr>
                    </thead>
                    <tbody>
                      {members.map((m) => (
                        <tr key={m.user_id}>
                          <td>{m.full_name || '—'}</td>
                          <td>@{m.username}</td>
                          <td>
                            <code>{m.referral_code || '—'}</code>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          ) : null}
        </Card>
      </div>

      <style>{`
        @media (max-width: 800px) {
          .roles-layout { grid-template-columns: 1fr !important; }
        }
      `}</style>
    </div>
  )
}
