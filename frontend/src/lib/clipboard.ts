export async function copyText(text: string) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return
    }
  } catch {
    // Some browsers expose the API but deny writes.
  }

  // LAN HTTP pages need a synchronous copy during the click.
  const previous = document.activeElement
  const area = document.createElement('textarea')
  area.readOnly = true
  area.value = text
  area.style.cssText = 'position:fixed;left:-9999px;top:0'
  // Keep the temporary selection inside the active modal's focus trap.
  const container = previous?.closest('[role="dialog"]') ?? document.body
  container.append(area)
  try {
    area.focus({ preventScroll: true })
    area.select()
    if (!document.execCommand('copy')) throw new Error('Copy failed')
  } finally {
    area.remove()
    if (previous instanceof HTMLElement) previous.focus({ preventScroll: true })
  }
}
