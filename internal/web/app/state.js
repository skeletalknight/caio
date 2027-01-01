// What the page knows: the machines, their sessions, and what this phone keeps for itself.
import { t } from './base.js'

export const app = document.getElementById('app')
// version is the one of this page, and newer another one that the program has by now.
export const state = { machines: [], sessions: new Map(), version: /\/v\/(\w+)\//.exec(new URL(import.meta.url).pathname)?.[1], newer: '', boot: '', ids: {}, link: 'connecting', missing: '', locked: false, loaded: false,
  paired: !location.hash.startsWith('#pair='), // as far as is known. While it is being paired nothing else is asked for, as the refusal could come last
}

/** Something small that outlives the page. */
export const kept = {
  get(name) { try { return JSON.parse(localStorage.getItem(name)) ?? {} } catch { return {} } },
  set(name, value) { try { localStorage.setItem(name, JSON.stringify(value)) } catch { /* storage can be full or forbidden */ } },
}

export const machine = name => state.machines.find(m => m.name === name)
export const online = s => machine(s.m)?.online
export const title = s => s.t || t('新会话', 'New session')
export const running = s => !!s.h
export const waits = s => running(s) && (s.s === 'waiting' || s.s === 'exited')

export function status(s) {
  if (!online(s)) return ['away', t('机器未连接', 'Machine offline')]
  if (s.s === 'working' && s.r === 'shell') return ['idle', t('已回答，后台命令还在运行', 'Answered, a command still runs')]
  switch (s.s) {
    case 'waiting': return ['waiting', s.r === 'permission' ? t('等你批准', 'Needs approval') : t('在等你', 'Waits for you')]
    case 'working': return ['working', t('工作中', 'Working')]
    case 'starting': return ['starting', t('启动中', 'Starting')]
    case 'exited': return ['exited', t('异常退出', 'Failed')]
    case 'unknown': return ['starting', t('状态未知', 'State unknown')]
    case 'idle': return fresh(s) ? ['done', t('已完成', 'Finished')] : ['idle', t('空闲', 'Idle')]
  }
  return ['off', s.l ? t('上次中断', 'Interrupted') : '']
}

// What has been looked at on this phone is no news, although no terminal has shown it.
const seen = kept.get('seen')
export const fresh = s => s.e && !(seen[s.i || s.k] >= (s.n || 1))
export function look(s) {
  if (!s.e || document.hidden || !fresh(s)) return
  seen[s.i || s.k] = s.n || 1
  for (const k of Object.keys(seen).slice(0, -300)) delete seen[k]
  kept.set('seen', seen)
}

export const several = () => state.machines.length > 1
// The name of a machine tells nothing if all sessions are on the same one.
const spread = () => { let m; for (const s of state.sessions.values()) { if (m !== undefined && s.m !== m) return true; m = s.m } return false }
export const place = s => [spread() && machine(s.m)?.label, s.d].filter(Boolean).join(' · ')

/** Finds a session again after it has been opened or closed, or when another way leads to its machine: that changes its key. */
export function follow(s) {
  const now = state.sessions.get(s.k)
  if (now) return now
  const same = m => m === s.m || state.ids[m] && state.ids[m] === state.ids[s.m]
  for (const v of state.sessions.values()) if (v.c === s.c && (s.i ? v.i === s.i : s.h && v.h === s.h) && same(v.m)) return v
  return null
}
