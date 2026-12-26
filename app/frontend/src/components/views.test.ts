import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it, vi } from 'vitest'
import App from '../App.svelte'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { openTab } from './settings.testutil'

async function ask(text: string) {
  const box = (await screen.findByRole('textbox', { name: 'Your message' })) as HTMLTextAreaElement
  await fireEvent.input(box, { target: { value: text } })
  await fireEvent.click(await screen.findByRole('button', { name: 'Send' }, { timeout: 4000 }))
}

const label = "apps's view of weather"

// An MCP tool's view of its result (MCP Apps, decision 0044): read through
// the session's CLI, shown sandboxed under the answer, its requests passed
// on to the view's own server.
describe("MCP servers' views", () => {
  it('shows the view sandboxed, under its policy, and passes its tool calls on', async () => {
    const backend = mockBackend()
    const read = vi.spyOn(backend, 'readView')
    const call = vi.spyOn(backend, 'callViewTool')
    render(App, { props: { backend } })
    await ask('What is the weather in Porto?')
    const card = within(await screen.findByRole('figure', { name: label }, { timeout: 5000 }))
    expect(card.getByText('apps')).toBeInTheDocument()
    const frame = (await card.findByTitle(label)) as HTMLIFrameElement
    expect(read).toHaveBeenCalledWith('s-code', 'apps', 'ui://apps/weather')
    expect(frame.getAttribute('sandbox')).toBe('allow-scripts') // an opaque origin
    const doc = frame.getAttribute('srcdoc') ?? ''
    expect(doc).toContain("connect-src 'none'")
    expect(doc).toContain('Refresh')

    // A message from the view's frame, as its script would send it.
    const from = (data: unknown) => window.dispatchEvent(new MessageEvent('message', { data, source: frame.contentWindow }))
    from({ jsonrpc: '2.0', id: 7, method: 'tools/call', params: { name: 'refresh', arguments: { city: 'Porto' } } })
    await waitFor(() => expect(call).toHaveBeenCalledWith('s-code', 'apps', 'refresh', { city: 'Porto' }))
    // The same from anywhere else is ignored.
    window.dispatchEvent(new MessageEvent('message', { data: { jsonrpc: '2.0', id: 8, method: 'tools/call', params: { name: 'refresh' } } }))
    await new Promise(r => setTimeout(r, 50))
    expect(call).toHaveBeenCalledTimes(1)
  }, 20000)

  it("says why a view couldn't be shown, and tries again", async () => {
    const backend = mockBackend()
    const read = vi.spyOn(backend, 'readView').mockRejectedValueOnce(new Error('the apps MCP server isn\'t connected'))
    render(App, { props: { backend } })
    await ask('What is the weather in Oslo?')
    const card = within(await screen.findByRole('figure', { name: label }, { timeout: 5000 }))
    expect(await card.findByRole('alert')).toHaveTextContent("The view couldn't be shown: the apps MCP server isn't connected")
    await fireEvent.click(card.getByRole('button', { name: 'Load the view again' }))
    expect(await card.findByTitle(label)).toBeInTheDocument()
    expect(read).toHaveBeenCalledTimes(2)
  }, 20000)

  it('runs the view in the sandbox proxy where the backend gives one', async () => {
    const backend = mockBackend()
    vi.spyOn(backend, 'viewFrame').mockResolvedValue('https://pc.example/l/view-frame?csp=%7B%7D')
    render(App, { props: { backend } })
    await ask('What is the weather in Lisbon?')
    const frame = (await screen.findByTitle(label, {}, { timeout: 5000 })) as HTMLIFrameElement
    expect(frame.getAttribute('src')).toBe('https://pc.example/l/view-frame?csp=%7B%7D')
    expect(frame.hasAttribute('srcdoc')).toBe(false)
    const post = vi.spyOn(frame.contentWindow!, 'postMessage')
    window.dispatchEvent(new MessageEvent('message', { data: { jsonrpc: '2.0', method: 'ui/notifications/sandbox-proxy-ready', params: {} }, source: frame.contentWindow }))
    await waitFor(() => expect(post).toHaveBeenCalledWith(expect.objectContaining({ method: 'ui/notifications/sandbox-resource-ready', params: { html: expect.stringContaining('Refresh') } }), '*'))
  }, 20000)

  it('can be turned off in Settings, under AI Providers', async () => {
    const backend = mockBackend()
    const spy = vi.spyOn(backend, 'setPreferences')
    render(App, { props: { backend } })
    await fireEvent.click(await screen.findByRole('button', { name: /UNCLI (\d|dev)/ }))
    const dialog = within(await screen.findByRole('dialog', { name: 'Settings' }))
    await openTab(dialog.getByRole('tab', { name: 'AI Providers' }))
    const box = dialog.getByRole('checkbox', { name: "Show MCP servers' views of their results" })
    expect(box).toBeChecked() // on to start with
    expect(dialog.getByText(/Other providers don't show MCP servers' views yet/)).toBeInTheDocument()
    await fireEvent.click(box)
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(expect.objectContaining({ mcpApps: false })))
  })
})
