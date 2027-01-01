// Runs before anything is drawn, so that the page never shows the wrong colours first. The others are modules and come later.
(() => {
  const system = matchMedia('(prefers-color-scheme: dark)'), root = document.documentElement
  const paint = () => {
    let look = null // see settings.js
    try { look = localStorage.getItem('look') } catch { /* storage can be forbidden */ }
    const dark = look === 'dark' || look !== 'light' && system.matches
    root.classList.toggle('dark', dark)
    document.querySelector('meta[name=theme-color]').content = dark ? '#0f1012' : '#f6f6f4' // --bg
  }
  paint()
  system.addEventListener('change', paint)
  addEventListener('look', paint)
  addEventListener('storage', paint) // chosen in another tab
  document.addEventListener('visibilitychange', paint)
  // If something did not arrive the page stays empty, and an app on the home screen has no button to load it again.
  setInterval(() => { if (!document.hidden && !document.getElementById('app')?.firstChild) location.reload() }, 15e3)
})()
