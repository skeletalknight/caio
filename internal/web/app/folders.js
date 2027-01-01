// The history by directory, as the list on the computer shows it; see byProject in internal/ui/list.go.
import { t } from './base.js'
import { kept, machine, state } from './state.js'

const openFolders = 4, sessionsShown = 3, old = 30 * 86400e3
const scratch = 'scratch', older = 'old'

const id = s => s.p === scratch ? scratch : s.m + ' ' + s.p
const base = path => path.split('/').pop() || path

/** When each folder was last used, whether its sessions are still open or not. */
function lastUse() {
  const out = new Map()
  for (const s of state.sessions.values()) if (s.u > (out.get(id(s)) || 0)) out.set(id(s), s.u)
  return out
}

// The order stays while the user looks at the list. Rows that jump are easily missed by a finger.
let order = null
export const settle = () => { order = null }

/** Folders with the sessions to show: { id, name, where, sessions, count, open, whole }. */
export function folders(history) {
  const now = lastUse()
  order ||= now
  for (const [k, v] of now) if (!order.has(k)) order.set(k, v)
  const known = new Map()
  for (const s of history) {
    if (!known.has(id(s))) known.set(id(s), { id: id(s), path: s.p, m: s.m, sessions: [] })
    known.get(id(s)).sessions.push(s)
  }
  const quick = known.get(scratch)
  known.delete(scratch)
  const list = [...known.values()].sort((a, b) => order.get(b.id) - order.get(a.id) || (a.id < b.id ? -1 : 1))
  const names = new Map(), machines = new Set(list.map(f => f.m))
  for (const f of list) names.set(base(f.path), (names.get(base(f.path)) || 0) + 1)
  const folds = kept.get('folds')
  const finish = (f, open) => {
    const whole = folds['all ' + f.id] || f.sessions.length <= sessionsShown + 1 // a line that hides one session would save nothing
    return { ...f, count: f.sessions.length, open: folds[f.id] ?? open, whole, shown: whole ? f.sessions : f.sessions.slice(0, sessionsShown) }
  }
  for (const f of list) {
    f.name = base(f.path) + (names.get(base(f.path)) > 1 ? ' · ' + base(f.path.split('/').slice(0, -1).join('/')) : '')
    f.where = machines.size > 1 ? machine(f.m)?.label || f.m : ''
  }
  let recent = list.filter(f => Date.now() - order.get(f.id) <= old), rest = list.slice(recent.length)
  if (!recent.length) [recent, rest] = [list, []] // it would hide everything
  const out = recent.map((f, i) => finish(f, i < openFolders))
  if (quick) out.push(finish({ ...quick, name: t('临时', 'Quick questions'), where: '' }, !list.length))
  if (rest.length) {
    const open = !!folds[older]
    out.push({ id: older, name: t('更早的目录', 'Older directories'), where: '', count: rest.length, open, whole: true, shown: [], sessions: [] })
    if (open) out.push(...rest.map(f => finish(f, false)))
  }
  return out
}

export function fold(id, open) {
  const folds = kept.get('folds')
  delete folds['all ' + id]
  kept.set('folds', { ...folds, [id]: open })
}

export function showAll(id) { kept.set('folds', { ...kept.get('folds'), ['all ' + id]: true }) }
