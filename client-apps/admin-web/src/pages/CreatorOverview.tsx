import { useCallback, useEffect, useState } from 'react'
import { get } from '../lib/api'
import { Button } from '../ui/Button'
import { Card } from '../ui/Field'
import { PageLoader } from '../ui/Loader'

type Period = { gift_count: number; gift_coins: number; earned: number; bonus: number }

type Overview = {
  today: Period
  week: Period
  month: Period
  total: Period
  creators: number
  paid: number
  paid_amount: number
  claimable: number
  claimable_amount: number
  claimed: number
  claimed_amount: number
  expired: number
  expired_amount: number
}

const n = (v: number | undefined) => (v ?? 0).toLocaleString()

/**
 * Creator rewards at a glance: post-gift volume and creator earnings over
 * four windows, plus the reward queue by status. Served from a 5-minute
 * server-side cache.
 */
export function CreatorOverviewPage() {
  const [data, setData] = useState<Overview | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    const r = await get<Overview>('/v1/admin/creator/overview')
    setLoading(false)
    if (!r.ok) {
      setError(r.message)
      return
    }
    setError('')
    setData(r.data)
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  if (loading && !data) {
    return (
      <div className="withdraw-page">
        <PageLoader label="Loading creator overview…" />
      </div>
    )
  }

  const periods: { label: string; p: Period | undefined }[] = [
    { label: 'Today', p: data?.today },
    { label: 'This week', p: data?.week },
    { label: 'This month', p: data?.month },
    { label: 'All time', p: data?.total },
  ]

  return (
    <div className="withdraw-page">
      <div className="page-head">
        <div>
          <h1>Creator rewards</h1>
          <p>
            Gifts sent on posts and what creators earned from them — gift credits plus milestone bonuses.{' '}
            {n(data?.creators)} creator{(data?.creators ?? 0) === 1 ? '' : 's'} have earned so far. Numbers refresh
            every 5 minutes.
          </p>
        </div>
        <Button variant="secondary" onClick={() => void load()}>
          Refresh
        </Button>
      </div>

      {error ? <div className="err-banner">{error}</div> : null}

      <Card>
        <h2 style={{ margin: '0 0 12px', fontSize: 15 }}>Earnings</h2>
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Window</th>
                <th className="num">Gifts</th>
                <th className="num">Coins spent</th>
                <th className="num">Gift earnings</th>
                <th className="num">Milestone bonuses</th>
              </tr>
            </thead>
            <tbody>
              {periods.map(({ label, p }) => (
                <tr key={label}>
                  <td>{label}</td>
                  <td className="num">{n(p?.gift_count)}</td>
                  <td className="num">{n(p?.gift_coins)}</td>
                  <td className="num">
                    <strong>{n(p?.earned)}</strong>
                  </td>
                  <td className="num">{n(p?.bonus)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Card>

      <Card>
        <h2 style={{ margin: '0 0 12px', fontSize: 15 }}>Reward queue</h2>
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Status</th>
                <th className="num">Rewards</th>
                <th className="num">Amount</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td>Paid instantly</td>
                <td className="num">{n(data?.paid)}</td>
                <td className="num">{n(data?.paid_amount)}</td>
              </tr>
              <tr>
                <td>Waiting to be claimed</td>
                <td className="num">{n(data?.claimable)}</td>
                <td className="num">
                  <strong>{n(data?.claimable_amount)}</strong>
                </td>
              </tr>
              <tr>
                <td>Claimed</td>
                <td className="num">{n(data?.claimed)}</td>
                <td className="num">{n(data?.claimed_amount)}</td>
              </tr>
              <tr>
                <td>Expired</td>
                <td className="num">{n(data?.expired)}</td>
                <td className="num">{n(data?.expired_amount)}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  )
}
