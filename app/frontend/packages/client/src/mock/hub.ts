import type { HubListing, HubPlugin, Provider } from '../types.js'

// The plugin hub in the mock (decision 0039): a few community plugins, one
// of them (Grok Build) installed when the mock has ?plugins.

const REPO = 'https://github.com/harvey-withington/uncli-cli-plugins'

const entry = (p: Partial<HubPlugin> & Pick<HubPlugin, 'id' | 'name' | 'description'>): HubPlugin => ({
  status: 'untested', works: 0, broken: 0, cliVersion: '1.0.0', protocol: 'acp', install: 'archive', fits: true, installed: '', ...p,
})

const HUB: HubPlugin[] = [
  entry({ id: 'codex', name: 'Codex', description: "OpenAI's coding agent, through the codex-acp bridge.", homepage: 'https://github.com/openai/codex', status: 'tested', works: 3, cliVersion: '2.14.0', install: 'npm' }),
  entry({ id: 'copilot', name: 'GitHub Copilot CLI', description: "GitHub's coding agent in the terminal.", homepage: 'https://github.com/github/copilot-cli', status: 'tested', works: 1, cliVersion: '1.0.125' }),
  entry({ id: 'gemini', name: 'Gemini CLI', description: "Google's open-source coding agent.", homepage: 'https://github.com/google-gemini/gemini-cli', status: 'broken', works: 1, broken: 2, cliVersion: '0.48.0', install: 'npm' }),
  entry({ id: 'grok', name: 'Grok Build', description: "xAI's coding agent.", homepage: 'https://x.ai', status: 'tested', works: 2, cliVersion: '1.0.50', install: 'download' }),
  entry({ id: 'opencode', name: 'OpenCode', description: 'The open-source coding agent, with any model provider.', homepage: 'https://opencode.ai', cliVersion: '1.17.2' }),
  entry({ id: 'goose', name: 'goose', description: "Block's open-source agent, with any model provider.", homepage: 'https://block.github.io/goose', cliVersion: '1.39.0', fits: false }),
]

export function mockHub(providers: Provider[]) {
  const hub = structuredClone(HUB)
  const installed = (id: string) => providers.find(p => p.id === id && p.plugin)
  const listing = (fetched: string): HubListing => ({
    repo: REPO,
    fetched,
    plugins: hub.map(p => ({ ...p, installed: installed(p.id) ? (p.id === 'grok' ? 'update' : 'same') : '' })),
  })
  let fetched = ''
  return {
    async reloadPlugins() {
      return structuredClone(providers)
    },
    async pluginHub(refresh: boolean) {
      if (refresh) {
        await new Promise(r => setTimeout(r, 500))
        fetched = new Date().toISOString()
      }
      return listing(fetched)
    },
    async installHubPlugin(id: string) {
      const p = hub.find(x => x.id === id)
      if (!p) throw new Error(`the plugin hub has no plugin "${id}"`)
      await new Promise(r => setTimeout(r, 300))
      const folder = `C:/Users/you/AppData/Roaming/uncli/providers/${id}`
      const plugin = { folder, hash: `${id}-2`, enabled: false, bypasses: false, hooked: false, command: [id, 'acp'], sources: ['github.com'] }
      const have = installed(id)
      if (have) have.plugin = { ...plugin, changed: true }
      else providers.push({ id, label: p.name, name: p.name, agent: p.name, account: p.name, signIn: 'elsewhere', plugin })
      return structuredClone(providers)
    },
    async removePlugin(id: string) {
      const i = providers.findIndex(p => p.id === id && p.plugin)
      if (i < 0) throw new Error(`no plugin "${id}"`)
      providers.splice(i, 1)
      return structuredClone(providers)
    },
    async pluginShareURL(id: string) {
      return `${REPO}/issues/new?template=plugin.yml&title=${encodeURIComponent(`Plugin: ${id}`)}`
    },
    async pluginReportURL(id: string, works: boolean) {
      return `${REPO}/issues/new?template=report.yml&plugin=${id}&works=${works ? 'Yes' : 'No'}`
    },
  }
}
