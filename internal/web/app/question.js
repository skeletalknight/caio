// What a session asks, with its answers as buttons.
import { fill, h, t } from './base.js'
import { follow, machine, online, running, waits } from './state.js'
import { act, api, explain } from './server.js'
import { finger, go } from './nav.js'
import { toast } from './pieces.js'

/** What is asked, whatever is ticked. */
export const topicOf = q => q ? JSON.stringify([q.text, q.choices.map(c => c.text)]) : ''
export const glance = 800 // the next question comes up where the last one was, and a second tap must not hit it before it can have been read

/** The question a session asks, with its answers as buttons. */
export function question(s, options = {}) {
  const el = h('div', { class: 'question' })
  let shown, topic = '', busy = false, gone = false, ready = 0
  const settle = () => {
    ready = Date.now() + glance
    el.classList.add('fresh')
    setTimeout(() => { if (Date.now() >= ready - 20) el.classList.remove('fresh') }, glance)
  }
  const answer = async (action, tick) => {
    if (busy || Date.now() < ready) return
    busy = true
    el.classList.add('busy')
    try {
      show(await act(s, action), true)
    } catch (e) {
      toast(explain(e), true)
      if (e.data?.screen) show(e.data.screen)
    }
    busy = false
    el.classList.remove('busy')
    if (!tick) settle() // even if the next one looks the same
  }
  const show = (screen, answered) => {
    const q = screen?.question
    if (q && topicOf(q) !== topic) settle()
    topic = topicOf(q)
    const id = q ? q.mark : answered ? 'answered' : screen?.held ? 'held ' + screen.draft : 'none ' + s.s
    if (id === shown) return
    shown = id
    draw(screen, q, answered)
    options.changed?.()
  }
  const draw = (screen, q, answered) => {
    const watch = machine(s.m)?.watch
    if (answered && !q) return fill(el, h('p', { class: 'hint' }, t('已回答', 'Answered')))
    if (!q && screen?.held) {
      return fill(el, h('p', { class: 'about' }, t(`电脑的输入框里有没发送的文字，挡住了问题：“${screen.draft}”`, `Unsent text in the prompt box hides the question: “${screen.draft}”`)),
        !watch && h('button', { class: 'choice yes', onclick: () => answer({ key: 'C-s' }) }, t('先把文字存起来，显示问题', 'Put the text aside and show the question')))
    }
    if (!q) {
      return fill(el, s.s === 'exited' ? h('p', { class: 'hint' }, t('这个会话异常退出了，最后的画面里有原因。', 'This session has failed. Its last screen says why.'))
        : s.s === 'starting' ? h('p', { class: 'hint' }, t('正在启动…', 'Starting…'))
        : h('p', { class: 'hint' }, t('没有认出屏幕上的问题。', 'The question on the screen was not recognised.')),
      h('button', { class: 'choice', onclick: () => go('t', s.k) }, t('打开终端画面', 'Open the screen')))
    }
    const boxes = q.choices.some(c => c.box)
    const [head, body] = parts(q.text)
    fill(el, q.cut && h('button', { class: 'cut', onclick: () => go('t', s.k) }, t('上面可能还有内容，点这里看终端画面', 'There may be more above. Tap to see the screen.')),
      head && h('p', { class: 'about' }, head), body && long(body), body && h('p', { class: 'rest' }, t('还有内容，向下滑动', 'There is more, scroll down')),
      h('div', { class: 'choices' }, q.choices.map((c, i) => {
        if (/^(type something|write-in)/i.test(c.text)) return !watch && h('button', { class: 'choice other', onclick: () => go('t', s.k) }, t('自己输入（到终端画面）', 'Type an answer (on the screen)'))
        const kind = c.box ? 'check' + (c.on ? ' on' : '') : /^(no\b|cancel|decline|deny|quit|否)/i.test(c.text) ? 'no' : i === 0 && !boxes ? 'yes' : ''
        return h('button', { class: 'choice ' + (watch ? '' : kind), disabled: !!watch, 'aria-pressed': c.box ? String(!!c.on) : null, onclick: () => answer({ choice: i, mark: q.mark }, c.box) }, h('span', null, c.text.replace(/ \((y|p|esc|n|a|d)\)$/, '')), c.detail && h('small', null, c.detail))
      })),
      watch && h('p', { class: 'hint' }, t('这台机器只允许查看，请到电脑上回答。', 'This machine only lets you watch. Answer on the computer.')),
      boxes && !watch && h('button', { class: 'choice yes', onclick: () => answer({ submit: true, mark: q.mark }) }, q.button === 'Next' ? t('下一步', 'Next') : t('提交', 'Submit')))
  }
  const poll = async () => {
    if (gone) return
    if (!document.hidden && !busy && !finger) {
      const now = follow(s)
      if (now) s = now
      if (shown === 'answered' && !waits(s)) shown = ''
      if (running(s) && online(s)) await api(`/api/screen?m=${encodeURIComponent(s.m)}&host=${encodeURIComponent(s.h)}`).then(v => busy || finger || show(v), () => {}) // a button must not change under the finger
    }
    setTimeout(poll, 2000)
  }
  poll()
  return { el, end: () => { gone = true } }
}

/** What a question is about. iOS shows no scroll bar, so it must be visible in another way that there is more. */
function long(text) {
  const pre = h('pre', null, text), look = () => pre.classList.toggle('more', pre.scrollHeight - pre.scrollTop - pre.clientHeight > 12)
  pre.addEventListener('scroll', look, { passive: true })
  requestAnimationFrame(look)
  return pre
}

/** Splits the text of a question into what is asked and what it is about, such as a command. */
function parts(text) {
  const lines = text.split('\n')
  if (/^ask\b/i.test(lines[0])) lines.shift() // names the tabs of a dialog
  if (/^do you want to proceed\?$/i.test(lines.at(-1)?.trim())) lines.pop()
  if (lines.length <= 2 && lines.join('').length < 160) return [lines.join('\n').trim(), '']
  const first = lines.shift()
  return [first, lines.join('\n').replace(/^\n+|\s+$/g, '').replace(/\n{3,}/g, '\n\n')]
}
