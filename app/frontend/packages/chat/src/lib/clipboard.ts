// The clipboard's text without a paste event: the app's own runtime, else
// the browser's (a remote client).
export async function clipboardText(): Promise<string> {
  const wails = (globalThis as { runtime?: { ClipboardGetText?: () => Promise<string> } }).runtime
  if (wails?.ClipboardGetText) return wails.ClipboardGetText()
  return navigator.clipboard.readText()
}
