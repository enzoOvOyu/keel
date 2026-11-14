import {createApp} from 'vue'
import App from '../src/App.vue'
import initApp from '../src/utils/init'
import routes from '../src/routes/routes'
import en from '../src/translations/en.json'
import {setupKestraHttp} from '../src/utils/kestraHttp'
import {useClient} from '@kestra-io/kestra-sdk'
import {useCoreStore} from '../src/stores/core'
import {Me,useAuthStore} from '../src/override/stores/auth'
import {useMiscStore} from '../src/override/stores/misc'
import {TASK_ICON_INJECTION_KEY} from '@kestra-io/design-system'
import TaskIcon from '../src/components/plugins/TaskIcon.vue'
import '../src/utils/monacoEnvironment'
import './theme.css'
import {refreshBaseUrl} from '../src/override/utils/route'

declare global {
 interface Window {__keelFlowPermissions:Set<string>;__keelOpen:(value:string,target?:string,features?:string)=>Window|null}
}
type Host = {project: string; namespace: string; base: string; csrf: string; permissions: string[]}
export async function mount(element: HTMLElement, host: Host) {
  window.KESTRA_UI_PATH = `/projects/${host.project}/flows/workbench/`
  window.KESTRA_BASE_PATH = host.base
  window.KESTRA_GOOGLE_ANALYTICS = null
  refreshBaseUrl()
  window.__keelOpen = (value: string, target?: string, features?: string) => { const url = new URL(value,location.origin); if(url.origin===location.origin)return window.open(url.href,target,features); return null }
  localStorage.setItem('defaultNamespace', host.namespace)
  const hostElement=element.closest<HTMLElement>('#kestra-workbench')!
  const semantic=getComputedStyle(hostElement)
  for(const [native,keel] of Object.entries({'--ks-btn-primary-bg-default':'--primary','--ks-btn-primary-bg-hover':'--primary','--ks-btn-primary-bg-active':'--primary','--ks-btn-primary-text':'--primary-foreground','--ks-border-focus':'--ring'}))hostElement.style.setProperty(native,semantic.getPropertyValue(keel))
  const nativeVariables = new Map<string,string>()
  const style=getComputedStyle(element.closest('#kestra-workbench')!)
  // Read all computed tokens before writing any inherited root token: interleaving them
  // causes a full style recalculation for every variable in the hosted stylesheet.
  const tokens=[...style].filter(name=>/^--(?:ks|kel|kbs)-/.test(name)).map(name=>[name,style.getPropertyValue(name)])
  for(const [name,value] of tokens){if(value){nativeVariables.set(name,document.documentElement.style.getPropertyValue(name));document.documentElement.style.setProperty(name,value)}}
  window.__keelFlowPermissions=new Set(host.permissions)
  const app = createApp(App)
  app.provide(TASK_ICON_INJECTION_KEY, TaskIcon)
  const {router, piniaStore} = await initApp(app, routes, null, en, {}, {
    beforeEach: (_router: unknown, to: {path: string}) => {
      if (to.path === '/') return '/main/flows'
    }
  })
  const client = setupKestraHttp({}, {coreStore: useCoreStore(piniaStore), router, isLoggedIn: () => true})
  client.interceptors.request.use(async (request: Request) => {
    const url = new URL(request.url, location.origin)
    if (url.origin !== location.origin) throw new Error('Flows uses local resources only')
    let path = url.pathname
    if (path.startsWith('/api/v1/') && !path.startsWith('/api/v1/flows/')) path = host.base.replace(/\/$/, '') + path
    const headers = new Headers(request.headers)
    headers.set('X-CSRF-Token', host.csrf)
    headers.set('X-Project-ID', host.project)
    const body = ['GET','HEAD'].includes(request.method) ? undefined : await request.clone().arrayBuffer()
    return new Request(location.origin + path + url.search, {method: request.method, headers, body, signal: request.signal, credentials:'same-origin'})
  })
  piniaStore.use(({store}) => { store.$http = useClient() })
  await useMiscStore(piniaStore).loadConfigs()
  await router.isReady()
  app.mount(element)
  const internalLink = (event: MouseEvent) => {
    const anchor = (event.target as Element)?.closest<HTMLAnchorElement>('a[href]')
    if (!anchor) return
    const url = new URL(anchor.href, location.origin)
    if (url.origin !== location.origin) { event.preventDefault(); event.stopImmediatePropagation(); return }
    if (url.pathname.startsWith(window.KESTRA_UI_PATH) && !event.ctrlKey && !event.metaKey && anchor.target !== '_blank') {
      event.preventDefault(); void router.push(url.pathname.slice(window.KESTRA_UI_PATH.length - 1) + url.search + url.hash)
    }
  }
  const sanitizeLinks=()=>element.querySelectorAll<HTMLAnchorElement>('a[href]').forEach(anchor=>{if(new URL(anchor.href,location.origin).origin!==location.origin){anchor.removeAttribute('href');anchor.removeAttribute('target');anchor.setAttribute('aria-disabled','true')}})
  const portals=new MutationObserver(records=>{const host=element.closest('#kestra-workbench')!;for(const record of records)for(const node of record.addedNodes){if(node instanceof HTMLElement&&node.parentElement===document.body&&(node.classList.contains('kel-overlay')||node.classList.contains('kel-popper')||node.classList.contains('kel-message')||node.id==='ks-monaco-overflow-widgets'))host.append(node)}sanitizeLinks()})
  portals.observe(document.body,{childList:true,subtree:true});sanitizeLinks()
  element.addEventListener('click', internalLink, true)
  return {setPermissions:(permissions:string[])=>{window.__keelFlowPermissions=new Set(permissions);useAuthStore(piniaStore).user=new Me()},navigate: (path: string) => router.push(path), unmount: () => {
    portals.disconnect()
    element.removeEventListener('click', internalLink, true)
    app.unmount()
    nativeVariables.forEach((value,name)=>{if(value)document.documentElement.style.setProperty(name,value);else document.documentElement.style.removeProperty(name)})
    router.options.history.destroy()
    piniaStore._s.forEach(store => store.$dispose())
  }}
}
