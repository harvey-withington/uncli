// Full screen for a viewer. An iPhone has it for videos only.
export const canFullscreen = () => typeof document !== 'undefined' && !!document.fullscreenEnabled

export function toggleFullscreen(el: HTMLElement | undefined) {
  if (document.fullscreenElement) void document.exitFullscreen()
  else void el?.requestFullscreen().catch(() => {})
}
