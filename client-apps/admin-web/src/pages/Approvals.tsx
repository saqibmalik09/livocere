import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useAuth } from '../lib/auth'
import {
  REQ_KIND,
  REQ_STATUS,
  kindLabel,
  personLabel,
  reqStatusLabel,
  rolesApi,
  when,
  type MembershipBrief,
  type RequestView,
  type RoleView,
} from '../lib/roles'
import { Button } from '../ui/Button'
import { Card, TextArea } from '../ui/Field'
import { PageLoader } from '../ui/Loader'
import { Drawer, MembershipPicker, Select, StatusPill, UserPicker } from '../ui/Org'

export function ApprovalsPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const { can } = useAuth()
  const [status, setStatus] = useState<number>(REQ_STATUS.pending)
  const [kind, setKind] = useState<number>(0)
  const [role, setRole] = useState('')
  const [roles, setRoles] = useState<RoleView[]>([])
  const [items, setItems] = useState<RequestView[]>([])
  const [next, setNext] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [ok, setOk] = useState('')
  const [assigning, setAssigning] = useState(false)

  const canAssign = can('memberships.create')

  useEffect(() => {
    void rolesApi.list().then((r) => {
      if (r.ok) setRoles(r.data.items || [])
    })
  }, [])

  const load = useCallback(
    async (cursor: string, append: boolean) => {
      setLoading(true)
      const r = await rolesApi.inbox({ status, kind, role, cursor })
      setLoading(false)
      if (!r.ok) {
        setError(r.message)
        return
      }
      setError('')
      setItems((prev) => (append ? [...prev, ...(r.data.items || [])] : r.data.items || []))
      setNext(r.data.next_cursor || '')
    },
    [status, kind, role],
  )

  useEffect(() => {
    void load('', false)
  }, [load])

  const flash = (msg: string) => {
    setOk(msg)
    setError('')
    window.setTimeout(() => setOk(''), 4000)
  }

  /** One decision updates the row in place; no refetch of the whole page. */
  const replace = (v: RequestView) => {
    setItems((prev) => {
      const idx = prev.findIndex((x) => x.id === v.id)
      if (idx < 0) return prev
      if (status && v.status !== status) return prev.filter((x) => x.id !== v.id)
      const copy = [...prev]
      copy[idx] = v
      return copy
    })
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
      <div className="page-head" style={{ display: 'flex', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
        <div>
          <h1>Approvals</h1>
          <p>
            Every role change is a request: assign, application, transfer, removal, reactivation. Nothing takes effect
            until an eligible approver says yes. You only see requests inside your reach.
          </p>
        </div>
        {canAssign ? <Button onClick={() => setAssigning(true)}>Assign a role</Button> : null}
      </div>

      {error ? <div className="err-banner">{error}</div> : null}
      {ok ? <div className="ok-banner">{ok}</div> : null}

      <Card>
        <div className="org-toolbar">
          <Select label="Status" value={status} onChange={(e) => setStatus(Number(e.target.value))}>
            {Object.entries(reqStatusLabel)
              .filter(([k]) => Number(k) !== REQ_STATUS.draft)
              .map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
          </Select>
          <Select label="Kind" value={kind} onChange={(e) => setKind(Number(e.target.value))}>
            <option value={0}>All kinds</option>
            {Object.entries(kindLabel).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
          <Select label="Role" value={role} onChange={(e) => setRole(e.target.value)}>
            <option value="">All roles</option>
            {roles.map((r) => (
              <option key={r.id} value={r.slug}>
                {r.title}
              </option>
            ))}
          </Select>
        </div>

        {loading && items.length === 0 ? (
          <PageLoader label="Loading requests…" />
        ) : items.length === 0 ? (
          <p className="muted" style={{ marginTop: 16 }}>
            No {reqStatusLabel[status].toLowerCase()} requests{kind ? ` of kind “${kindLabel[kind]}”` : ''}.
          </p>
        ) : (
          <div className="table-wrap" style={{ marginTop: 16 }}>
            <table className="table">
              <thead>
                <tr>
                  <th>Request</th>
                  <th>Who</th>
                  <th>Role</th>
                  <th>Upline</th>
                  <th>Requested by</th>
                  <th>When</th>
                  <th>Status</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {items.map((v) => (
                  <RequestRow key={v.id} v={v} onOpen={() => navigate(`/approvals/${v.id}`)} onChanged={replace} onFlash={flash} onError={setError} />
                ))}
              </tbody>
            </table>
          </div>
        )}
        {next ? (
          <div className="form-actions" style={{ marginTop: 12 }}>
            <Button variant="secondary" loading={loading} onClick={() => void load(next, true)}>
              Load more
            </Button>
          </div>
        ) : null}
      </Card>

      {id ? (
        <RequestDrawer
          id={id}
          onClose={() => navigate('/approvals')}
          onChanged={(v) => {
            replace(v)
          }}
          onFlash={flash}
        />
      ) : null}

      {assigning ? (
        <AssignDrawer
          roles={roles}
          onClose={() => setAssigning(false)}
          onDone={(v, msg) => {
            setAssigning(false)
            flash(msg)
            if (v.status === status) setItems((prev) => [v, ...prev.filter((x) => x.id !== v.id)])
          }}
        />
      ) : null}
    </div>
  )
}

function describe(v: RequestView): string {
  switch (v.kind) {
    case REQ_KIND.assign:
      return `Add as ${v.role.title}${v.parent ? ` under ${personLabel(v.parent)}` : ' at the top'}`
    case REQ_KIND.apply:
      return `Applying for ${v.role.title}${v.parent ? ` under ${personLabel(v.parent)}` : ''}`
    case REQ_KIND.transfer:
      return `Move ${v.children_only ? 'downline only ' : ''}to ${v.parent ? personLabel(v.parent) : 'the top'}${v.downline_count ? ` (${v.downline_count} people)` : ''}`
    case REQ_KIND.revoke:
      return `Remove from ${v.role.title}`
    case REQ_KIND.reactivate:
      return `Reactivate as ${v.role.title}`
    default:
      return v.kind_label
  }
}

function RequestRow({
  v,
  onOpen,
  onChanged,
  onFlash,
  onError,
}: {
  v: RequestView
  onOpen: () => void
  onChanged: (v: RequestView) => void
  onFlash: (m: string) => void
  onError: (m: string) => void
}) {
  const [busy, setBusy] = useState<'approve' | 'reject' | null>(null)
  const quick = async (what: 'approve' | 'reject') => {
    let text = ''
    if (what === 'reject') {
      const t = window.prompt('Reason for rejecting (shown to the requester):', '')
      if (t === null) return
      text = t
    }
    setBusy(what)
    const r = what === 'approve' ? await rolesApi.approve(v.id, '') : await rolesApi.reject(v.id, text)
    setBusy(null)
    if (!r.ok) {
      onError(r.message)
      return
    }
    onChanged(r.data)
    onFlash(what === 'approve' ? `Approved ${v.code}.` : `Rejected ${v.code}.`)
  }
  return (
    <tr>
      <td>
        <button type="button" className="chip" onClick={onOpen} style={{ marginBottom: 4 }}>
          {v.code}
        </button>
        <div className="muted" style={{ fontSize: 12 }}>
          {kindLabel[v.kind]} · {describe(v)}
        </div>
      </td>
      <td>
        <Link to={`/members?q=${encodeURIComponent(v.subject.username)}`}>{personLabel(v.subject)}</Link>
        <div className="muted">@{v.subject.username}</div>
      </td>
      <td>
        <Link to={`/roles/${v.role.slug}`}>{v.role.title}</Link>
        <div className="muted">{v.role.code}</div>
      </td>
      <td>
        {v.parent ? (
          <Link to={`/members/${v.parent.id}`}>{personLabel(v.parent)}</Link>
        ) : (
          <span className="muted">—</span>
        )}
      </td>
      <td>
        {personLabel(v.requested_by_user)}
        {v.requested_by === v.subject_user_id ? <div className="muted">self</div> : null}
      </td>
      <td>
        {when(v.created_at)}
        {v.status === REQ_STATUS.pending && v.expires_at ? <div className="muted">expires {when(v.expires_at)}</div> : null}
      </td>
      <td>
        <StatusPill kind="q" status={v.status} />
      </td>
      <td style={{ whiteSpace: 'nowrap' }}>
        {v.status === REQ_STATUS.pending && v.can_decide ? (
          <span style={{ display: 'inline-flex', gap: 6 }}>
            <Button size="sm" loading={busy === 'approve'} disabled={busy !== null} onClick={() => void quick('approve')}>
              Approve
            </Button>
            <Button size="sm" variant="danger" loading={busy === 'reject'} disabled={busy !== null} onClick={() => void quick('reject')}>
              Reject
            </Button>
          </span>
        ) : (
          <Button size="sm" variant="ghost" onClick={onOpen}>
            View
          </Button>
        )}
      </td>
    </tr>
  )
}

function RequestDrawer({ id, onClose, onChanged, onFlash }: { id: string; onClose: () => void; onChanged: (v: RequestView) => void; onFlash: (m: string) => void }) {
  const [v, setV] = useState<RequestView | null>(null)
  const [error, setError] = useState('')
  const [text, setText] = useState('')
  const [busy, setBusy] = useState<'approve' | 'reject' | 'cancel' | null>(null)

  useEffect(() => {
    setV(null)
    void rolesApi.request(id).then((r) => {
      if (r.ok) setV(r.data)
      else setError(r.message)
    })
  }, [id])

  const act = async (what: 'approve' | 'reject' | 'cancel') => {
    if (!v) return
    if (what !== 'approve' && !text.trim()) {
      setError(what === 'reject' ? 'Give a reason so the requester knows why.' : 'Say why you are cancelling.')
      return
    }
    setBusy(what)
    const r = what === 'approve' ? await rolesApi.approve(v.id, text) : what === 'reject' ? await rolesApi.reject(v.id, text) : await rolesApi.cancel(v.id, text)
    setBusy(null)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setV(r.data)
    onChanged(r.data)
    onFlash(`${v.code} ${reqStatusLabel[r.data.status].toLowerCase()}.`)
  }

  return (
    <Drawer title={v ? `${kindLabel[v.kind]} · ${v.code}` : 'Request'} onClose={onClose}>
      {error ? <div className="err-banner">{error}</div> : null}
      {!v ? (
        <PageLoader />
      ) : (
        <>
          <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
            <StatusPill kind="q" status={v.status} />
            <span className="muted">{describe(v)}</span>
          </div>
          <dl className="org-kv">
            <dt>Person</dt>
            <dd>
              {personLabel(v.subject)} <span className="muted">@{v.subject.username}</span>
            </dd>
            <dt>Role</dt>
            <dd>
              <Link to={`/roles/${v.role.slug}`}>{v.role.title}</Link> <span className="org-code">{v.role.code}</span>
            </dd>
            {v.membership ? (
              <>
                <dt>Membership</dt>
                <dd>
                  <Link to={`/members/${v.membership.id}`}>{v.membership.code}</Link>
                </dd>
              </>
            ) : null}
            <dt>{v.kind === REQ_KIND.transfer ? 'New upline' : 'Upline'}</dt>
            <dd>
              {v.parent ? (
                <Link to={`/members/${v.parent.id}`}>
                  {personLabel(v.parent)} · {v.parent.role.title} · {v.parent.code}
                </Link>
              ) : (
                <span className="muted">Top of the tree</span>
              )}
            </dd>
            {v.kind === REQ_KIND.transfer ? (
              <>
                <dt>Moving</dt>
                <dd>
                  {v.children_only ? 'Downline only (member stays)' : 'Member and whole downline'}
                  {v.downline_count ? ` · ${v.downline_count} people` : ''}
                </dd>
              </>
            ) : null}
            {v.kind === REQ_KIND.revoke ? (
              <>
                <dt>Their downline</dt>
                <dd>{v.disposition === 2 ? 'Move up to their upline' : v.disposition === 3 ? 'Suspend everyone below' : 'Keep in place'}</dd>
              </>
            ) : null}
            <dt>Requested by</dt>
            <dd>
              {personLabel(v.requested_by_user)} · {when(v.created_at)}
            </dd>
            {v.note ? (
              <>
                <dt>Note</dt>
                <dd>{v.note}</dd>
              </>
            ) : null}
            {v.decided_by_user ? (
              <>
                <dt>Decided by</dt>
                <dd>
                  {personLabel(v.decided_by_user)} · {when(v.decided_at)}
                </dd>
              </>
            ) : null}
            {v.reason ? (
              <>
                <dt>Decision note</dt>
                <dd>{v.reason}</dd>
              </>
            ) : null}
            {v.status === REQ_STATUS.pending && v.expires_at ? (
              <>
                <dt>Expires</dt>
                <dd>{when(v.expires_at)}</dd>
              </>
            ) : null}
          </dl>

          {v.status === REQ_STATUS.pending && (v.can_decide || v.can_cancel) ? (
            <>
              <TextArea label={v.can_decide ? 'Note or reason' : 'Reason for cancelling'} value={text} onChange={(e) => setText(e.target.value)} maxLength={500} placeholder="Optional for approvals; required for reject / cancel." />
              <div className="form-actions">
                {v.can_decide ? (
                  <>
                    <Button loading={busy === 'approve'} disabled={busy !== null} onClick={() => void act('approve')}>
                      Approve
                    </Button>
                    <Button variant="danger" loading={busy === 'reject'} disabled={busy !== null} onClick={() => void act('reject')}>
                      Reject
                    </Button>
                  </>
                ) : null}
                {v.can_cancel ? (
                  <Button variant="secondary" loading={busy === 'cancel'} disabled={busy !== null} onClick={() => void act('cancel')}>
                    Cancel request
                  </Button>
                ) : null}
              </div>
            </>
          ) : v.status === REQ_STATUS.pending ? (
            <p className="muted">Waiting for an approver above this person in the tree.</p>
          ) : null}
        </>
      )}
    </Drawer>
  )
}

function AssignDrawer({ roles, onClose, onDone }: { roles: RoleView[]; onClose: () => void; onDone: (v: RequestView, msg: string) => void }) {
  const [user, setUser] = useState<{ id: string; username: string; full_name: string } | null>(null)
  const [roleSlug, setRoleSlug] = useState('')
  const [parent, setParent] = useState<MembershipBrief | null>(null)
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [result, setResult] = useState<RequestView | null>(null)

  const role = useMemo(() => roles.find((r) => r.slug === roleSlug) || null, [roles, roleSlug])
  const parentRole = useMemo(() => (role?.parent_role_id ? roles.find((r) => r.id === role.parent_role_id) || null : null), [roles, role])
  /** Roles that may sit as upline: declared parent + anyone listing this role as a recruit target. */
  const uplineRoleSlugs = useMemo(() => {
    if (!role) return undefined as string | undefined
    if (role.allow_same_role_child) return undefined
    const slugs = new Set<string>()
    if (parentRole) slugs.add(parentRole.slug)
    for (const r of roles) {
      if (r.id === role.id) continue
      if (r.child_role_ids?.includes(role.id)) slugs.add(r.slug)
      if (r.child_roles?.some((c) => c.id === role.id)) slugs.add(r.slug)
    }
    return slugs.size ? [...slugs].join(',') : parentRole?.slug
  }, [roles, role, parentRole])
  const uplineRequired = Boolean(parentRole)

  useEffect(() => setParent(null), [roleSlug])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!user || !role) return
    if (uplineRequired && !parent) {
      setError(`${role.title} must sit under a ${parentRole?.title}. Pick the upline.`)
      return
    }
    setBusy(true)
    setError('')
    const r = await rolesApi.assign({ user_id: user.id, role: role.slug, parent_id: parent?.id, note: note.trim() })
    setBusy(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setResult(r.data)
    onDone(r.data, r.data.status === REQ_STATUS.approved ? `${personLabel(user)} is now ${role.title}.` : `Request ${r.data.code} sent for approval.`)
  }

  return (
    <Drawer title="Assign a role" onClose={onClose}>
      {error ? <div className="err-banner">{error}</div> : null}
      {result ? (
        <div className="ok-banner">
          {result.status === REQ_STATUS.approved ? 'Done — membership is active.' : `Request ${result.code} is pending approval.`}
        </div>
      ) : (
        <form className="form-grid" onSubmit={(e) => void submit(e)}>
          <UserPicker label="Person" value={user} onChange={setUser} hint="Anyone with an account. They are told once it is approved." />
          <Select label="Role" value={roleSlug} onChange={(e) => setRoleSlug(e.target.value)} required>
            <option value="">Choose a role…</option>
            {roles
              .filter((r) => r.status === 2)
              .map((r) => (
                <option key={r.id} value={r.slug}>
                  {r.title} · {r.code}
                </option>
              ))}
          </Select>
          {role ? (
            <MembershipPicker
              label={uplineRequired ? `Upline${parentRole ? ` (${parentRole.title})` : ''}` : 'Upline (optional)'}
              value={parent}
              onChange={setParent}
              role={uplineRoleSlugs}
              hint={
                uplineRequired
                  ? `Every ${role.title} reports to an upline. Their upline approves unless you can approve yourself.`
                  : 'Leave empty to place them at the top of the tree.'
              }
            />
          ) : null}
          <TextArea label="Note" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} placeholder="Why this person, for the approver and the audit trail." />
          <div className="form-actions">
            <Button type="submit" loading={busy} disabled={!user || !role}>
              Send
            </Button>
            <Button variant="ghost" type="button" onClick={onClose}>
              Close
            </Button>
          </div>
        </form>
      )}
    </Drawer>
  )
}
