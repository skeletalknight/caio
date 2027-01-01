// Notifications, machines and paired devices.
import { age, bytes, fill, h, icon, t, zh } from './base.js'
import { state } from './state.js'
import { api, explain } from './server.js'
import { back, checkForNews } from './nav.js'
import { clis, confirmation, toast } from './pieces.js'

export const installed = () => navigator.standalone || matchMedia('(display-mode: standalone)').matches

async function allow(key) {
  if (await Notification.requestPermission() !== 'granted') throw new Error(t('没有得到通知权限，可以在系统设置里打开', 'Notifications were not allowed. You can change that in the system settings.'))
  const worker = await navigator.serviceWorker.ready
  const old = await worker.pushManager.getSubscription()
  if (old) await old.unsubscribe()
  await api('/api/push', { english: !zh, subscription: await worker.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: bytes(key) }) })
}

const looks = [['', t('跟随系统', 'System')], ['light', t('浅色', 'Light')], ['dark', t('深色', 'Dark')]]

/** Which colours the page has on this phone. first.js uses them. */
function appearance() {
  const now = () => { try { return localStorage.getItem('look') || '' } catch { return '' } }
  const choose = look => {
    try { look ? localStorage.setItem('look', look) : localStorage.removeItem('look') } catch (e) { return toast(e.message, true) }
    dispatchEvent(new Event('look'))
    mark()
  }
  const all = looks.map(([look, name]) => h('button', { role: 'radio', onclick: () => choose(look) }, name))
  const mark = () => all.forEach((b, i) => b.setAttribute('aria-checked', String(looks[i][0] === now())))
  mark()
  return h('section', null, h('h2', null, t('外观', 'Appearance')), h('div', { class: 'choose', role: 'radiogroup', 'aria-label': t('外观', 'Appearance') }, all))
}

/** How to speak instead of typing. */
function dictation() {
  const names = state.machines.filter(m => m.online && m.speech).map(m => m.label)
  return names.length ? t(`点输入框旁的麦克风说话，由你的 ${names.join('、')} 识别，录音不保存。`, `Tap the microphone next to the field. ${names.join(', ')} recognises what you say and does not keep it.`)
    : t('用手机键盘上的麦克风。想让自己的电脑来识别，在电脑上运行 caio speech。', 'Use the microphone of the keyboard. To have your own computer recognise it, run caio speech there.')
}

export function settings() {
  const body = h('div')
  const load = async () => {
    const d = await api('/api/settings').catch(e => fill(body, h('p', { class: 'empty' }, explain(e)), h('button', { class: 'wide quiet', onclick: load }, t('重试', 'Try again'))))
    if (!d) return
    const own = d.devices.find(v => v.own)
    const possible = 'serviceWorker' in navigator && 'PushManager' in window && window.isSecureContext
    const notify = !window.isSecureContext ? h('p', { class: 'hint' }, t('通知需要通过 https 打开这个页面。', 'Notifications need this page to be opened over https.'))
      : !possible ? h('p', { class: 'hint' }, t('要接收通知，先把这个页面添加到主屏幕：点 Safari 的分享按钮，选“添加到主屏幕”，然后从主屏幕打开。', 'To get notifications, add this page to the home screen with the share button of Safari and open it from there.'))
      : own?.push ? [h('button', { class: 'wide', onclick: () => api('/api/push', { test: true }).then(() => toast(t('已发送，几秒内应该会收到', 'Sent. It should arrive within seconds.')), e => toast(explain(e), true)) }, t('发一条测试通知', 'Send a test notification')),
        h('button', { class: 'wide', onclick: () => api('/api/push', { subscription: null }).then(load) }, t('关闭通知', 'Turn off notifications'))]
      : h('button', { class: 'wide primary', onclick: () => allow(d.key).then(load, e => toast(explain(e), true)) }, t('开启通知', 'Turn on notifications'))
    fill(body,
      h('section', null, h('h2', null, t('通知', 'Notifications')), h('p', { class: 'hint' }, t('会话等你批准、完成或出错时提醒。通知里只有会话标题。', 'When a session needs you, has finished or has failed. A notification contains only the title.')), notify),
      h('section', null, h('h2', null, t('语音输入', 'Dictation')), h('p', { class: 'hint' }, dictation())),
      h('section', null, h('h2', null, t('机器', 'Machines')), h('div', { class: 'rows' }, state.machines.map(m => h('div', { class: 'row' }, h('i', { class: 'mark ' + (m.online ? 'done' : 'exited') }), h('span', { class: 'main' }, h('b', null, m.label), h('small', null, m.online ? (m.clis || []).map(c => clis[c]).join('、') || t('已连接', 'Connected') : explain({ message: m.problem || t('正在连接', 'Connecting') }))))))),
      h('section', null, h('h2', null, t('已配对的设备', 'Paired devices')), h('div', { class: 'rows' }, d.devices.map(v => h('div', { class: 'row' }, h('span', { class: 'main' }, h('b', null, v.name + (v.own ? t('（这台）', ' (this one)') : '')), h('small', null, t('最近使用 ', 'Last used ') + age(v.seen))),
        h('button', { class: 'text danger', onclick: async () => {
          if (await confirmation(v.own ? t('移除这台设备？之后要重新扫码配对。', 'Remove this device? You will have to pair it again.') : t(`移除 ${v.name}？它会立即失去访问权限。`, `Remove ${v.name}? It loses access at once.`), t('移除', 'Remove'), true)) api('/api/unpair', { id: v.id }).then(() => v.own ? (localStorage.clear(), location.reload()) : load(), e => toast(explain(e), true))
        } }, t('移除', 'Remove')))))),
      state.idle && h('p', { class: 'hint' }, t(`${Math.round(state.idle / 60)} 分钟不操作会自动锁定。`, `The page locks after ${Math.round(state.idle / 60)} minutes without use.`)),
      h('section', null, h('h2', null, t('版本', 'Version')), h('div', { class: 'rows' }, h('div', { class: 'row' }, h('span', { class: 'main' }, h('b', null, 'caio ' + d.version), h('small', null, t('电脑更新后，手机自动跟上', 'Follows the computer by itself'))),
        h('button', { class: 'text', onclick: async e => { const b = e.currentTarget; b.disabled = true; await checkForNews(true); b.disabled = false } }, t('检查更新', 'Check'))))))
  }
  load()
  return { el: h('main', { class: 'view settings' }, h('header', null, h('button', { class: 'round', 'aria-label': t('返回', 'Back'), onclick: back }, icon('back')), h('div', { class: 'name' }, h('b', null, t('设置', 'Settings')))), h('div', { class: 'scroll' }, appearance(), body)), update() {}, end() {} }
}
