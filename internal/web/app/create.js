// The page that starts a new session.
import { age, fill, h, icon, t } from './base.js'
import { kept, machine, online, several, state } from './state.js'
import { api, change, explain, wait } from './server.js'
import { back, go, view } from './nav.js'
import { clis, toast } from './pieces.js'

const usable = m => machine(m)?.online && !machine(m).watch

export function create() {
  const saved = kept.get('new')
  const latest = [...state.sessions.values()].filter(online).sort((a, b) => b.u - a.u)[0]
  let m = usable(saved.m) ? saved.m : usable(latest?.m) ? latest.m : state.machines.find(v => usable(v.name))?.name, cli = saved.cli || 'claude', found = []
  const input = h('input', { type: 'text', placeholder: t('目录，例如 ~/code', 'Directory, such as ~/code'), autocapitalize: 'off', autocorrect: 'off', spellcheck: 'false' })
  const list = h('div', { class: 'rows' }), who = h('div', { class: 'chips' }), where = h('div', { class: 'chips' })
  const start = async dir => {
    if (!dir || !cli || el.classList.contains('busy')) return
    kept.set('new', { m, cli })
    el.classList.add('busy')
    try {
      const { host } = await change('/api/open', { m, cli, dir })
      const key = `${m}/host/${host}`
      for (let n = 0; n < 40 && !state.sessions.has(key); n++) await wait(150)
      if (view?.el === el) go('s', key, true)
      else toast(t('新会话已启动，在“已打开”里', 'The new session has started, see Open')) // the user has gone on to something else
    } catch (e) {
      toast(e.message.startsWith('directory ') ? t('这个目录不存在', 'This directory does not exist') : explain(e), true)
      el.classList.remove('busy')
    }
  }
  const update = () => {
    if (!usable(m)) m = state.machines.find(v => usable(v.name))?.name
    const has = machine(m)?.clis || Object.keys(clis) // as long as it is not known, all are offered
    if (!has.includes(cli)) cli = has[0]
    if (!has.length) fill(who, h('p', { class: 'hint' }, t('这台机器上没有安装这三种工具，请选另一台。', 'None of the three tools is installed on this machine. Pick another one.')))
    else who.replaceChildren(...has.map(c => h('button', { class: `chip ${c}${c === cli ? ' on' : ''}`, onclick: () => { cli = c; update() } }, clis[c])))
    where.hidden = !several()
    where.replaceChildren(...state.machines.map(v => h('button', { class: 'chip' + (v.name === m ? ' on' : ''), disabled: !usable(v.name), onclick: () => { m = v.name; found = []; update() } }, v.label)))
    const typed = input.value.trim().toLowerCase(), last = new Map()
    for (const s of state.sessions.values()) if (s.m === m && s.d && !/^\/(private|tmp|var)\//.test(s.d) && s.u > (last.get(s.d) || 0)) last.set(s.d, s.u)
    const recent = [...last].sort((a, b) => b[1] - a[1]).map(d => d[0]).filter(d => d.toLowerCase().includes(typed) && !found.includes(d))
    fill(list, [...found, ...recent].slice(0, 30).map(d => h('button', { class: 'row', onclick: () => start(d) }, h('span', { class: 'main' }, h('b', { class: 'path' }, d)), last.has(d) && h('time', null, age(last.get(d))))))
  }
  let timer
  input.addEventListener('input', () => {
    clearTimeout(timer)
    const q = input.value.trim()
    found = []
    if (/^[/~]/.test(q)) {
      timer = setTimeout(async () => {
        const dirs = await api(`/api/directories?m=${encodeURIComponent(m)}&q=${encodeURIComponent(q)}`).catch(() => [])
        const base = machine(m)?.home
        if (input.value.trim() === q) { found = dirs.map(d => base && (d === base || d.startsWith(base + '/')) ? '~' + d.slice(base.length) : d); update() }
      }, 250)
    }
    update()
  })
  input.addEventListener('keydown', e => { if (e.key === 'Enter' && !e.isComposing && e.keyCode !== 229) start(input.value.trim()) })
  const el = h('main', { class: 'view new' },
    h('header', null, h('button', { class: 'round', 'aria-label': t('返回', 'Back'), onclick: back }, icon('back')), h('div', { class: 'name' }, h('b', null, t('新建会话', 'New session')))),
    h('div', { class: 'scroll' }, h('section', null, who, where), h('div', { class: 'find' }, input), h('section', null, h('h2', null, t('选择目录，马上开始', 'Pick a directory to start')), list)))
  update()
  return { el, update }
}
