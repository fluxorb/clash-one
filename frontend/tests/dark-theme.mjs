import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const css = readFileSync(new URL('../src/style.css', import.meta.url), 'utf8')
const theme = css.match(/\.dark\s*\{([^}]+)\}/)[1]
const colors = Object.fromEntries([...theme.matchAll(/--([\w-]+):\s*#([\da-f]{6});/gi)]
  .map(([, name, hex]) => [name, hex.match(/../g).map(s => parseInt(s, 16) / 255)]))

function luminance(rgb) {
  const [r, g, b] = rgb.map(v => v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

function check(text, surface, minimum, tint = 0) {
  const fg = colors[text]
  const bg = colors[surface].map((v, i) => (1 - tint) * v + tint * fg[i])
  const ratio = (luminance(fg) + 0.05) / (luminance(bg) + 0.05)
  assert.ok(ratio >= minimum, text + ' on ' + surface + ' contrast ' + ratio.toFixed(2))
  return ratio.toFixed(2)
}

for (const surface of ['background', 'card', 'muted', 'popover', 'accent', 'secondary']) {
  for (const text of ['foreground', 'muted-foreground', 'primary', 'destructive', 'color-amber-600', 'color-emerald-600']) {
    check(text, surface, 4.5)
  }
}
check('primary', 'card', 4.5, 0.15)
check('destructive', 'card', 4.5, 0.12)
check('primary-foreground', 'action', 4.5)
check('destructive-foreground', 'danger-action', 4.5)
check('input', 'card', 3)
console.log('深色卡片对比度', ['foreground', 'muted-foreground', 'primary', 'destructive', 'input']
  .map(name => name + ' ' + check(name, 'card', 3)).join(', '))
