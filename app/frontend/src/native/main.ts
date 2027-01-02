import { mount } from 'svelte'
import '../app.css'
import { applyTheme } from '../lib/theme.svelte'
import { followViewport } from '../mobile/viewport'
import { androidHost, type Port } from './host'
import { mockHost } from './mockhost'
import NativeApp from './NativeApp.svelte'

applyTheme()

const target = document.getElementById('app')
if (!target) throw new Error('#app missing')
followViewport(target)

// ?mock runs it in a browser, without Android behind it (screenshots).
const port = (globalThis as { uncliHost?: Port }).uncliHost
const mock = new URLSearchParams(location.search).has('mock')
if (!port && !mock) throw new Error('not in the Android app')
export default mount(NativeApp, { target, props: { host: port ? androidHost(port) : mockHost() } })
