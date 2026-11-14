"""Pinned-source changes; no modification of minified production assets."""
from pathlib import Path
import shutil,sys
root=Path(sys.argv[1]);ours=Path(__file__).parent
shutil.copytree(ours/'src',root/'keel',dirs_exist_ok=True)
shutil.copy2(ours/'vite.config.mjs',root/'vite.keel.config.mjs')
def edit(name,old,new):
 p=root/name;s=p.read_text();assert old in s,name;p.write_text(s.replace(old,new))
# Keep authoring, execution, navigation tabs and documentation panels; remove marketing/telemetry/PWA chrome.
p=root/'src/App.vue';s=p.read_text()
for line in ['    <VersionUpgradeNotice v-if="loaded && route?.name && !route.meta?.anonymous" />\n','    <TourOverlay v-if="loaded && route?.name && !route.meta?.anonymous" />\n','    <PwaInstallPrompt v-if="loaded && route?.name && !route.meta?.anonymous" />\n']:
 s=s.replace(line,'')
a=s.index('        apiStore.loadFeeds({');b=s.index('        return config',a);s=s[:a]+s[b:];p.write_text(s)
edit('src/override/components/layout/DefaultLayout.vue','    <LeftMenu v-if="miscStore.configs" :collapsed="layoutStore.sideMenuCollapsed" @menu-collapse="onMenuCollapse" />\n','')
p=root/'src/utils/basicAuth.ts';s=p.read_text();a=s.index('export function isLoggedIn()');b=s.index('async function validateCredentials',a);s=s[:a]+'export function isLoggedIn() { return true }\n\n'+s[b:];p.write_text(s)
p=root/'src/stores/api.ts';s=p.read_text();s=s.replace('export const API_URL = "https://api.kestra.io"','export const API_URL = "/flows-workbench/offline"')
for name in ['loadFeeds','loadConfig','events','posthogEvents']:
 # Parameter object literals require exact function bodies for the first two; generic early returns for event functions.
 if name=='loadFeeds':s=s.replace('        const response = await axios.get<FeedResponse>', '        return {feeds: []}\n        const response = await axios.get<FeedResponse>',1)
 elif name=='loadConfig':s=s.replace('    async function loadConfig() {','    async function loadConfig() { return {}\n')
 elif name=='events':s=s.replace('    async function events(', '    async function events(',1);s=s.replace('        const {mergeData, backendData} = buildEventPayload', '        return\n        const {mergeData, backendData} = buildEventPayload',1)
 elif name=='posthogEvents':s=s.replace('        const miscStore = useMiscStore()\n        const configs = miscStore.configs\n        if (configs?.isUiAnonymousUsageEnabled', '        return\n        const miscStore = useMiscStore()\n        const configs = miscStore.configs\n        if (configs?.isUiAnonymousUsageEnabled',1)
p.write_text(s)
p=root/'src/override/composables/contextButtons.ts';s=p.read_text();a=s.index('              news: {');b=s.index('\n          }',a);s=s[:a]+s[b:];s=s.replace('component: CopilotChat,','component: CopilotChat,');p.write_text(s)
# Always keep online catalogs/docs inside Keel. Build script materializes their frozen resources.
edit('src/stores/blueprints.ts','const API_URL = "https://api.kestra.io/v1"','const API_URL = `${apiUrl().replace(/\/api\/v1\/main$/, "")}/api/v1/main/blueprints/offline/v1`')
# No external window/tab navigation, including plugin metadata and markdown-derived links.
for p in (root/'src').rglob('*'):
 if p.suffix in ('.ts','.js','.vue'):
  s=p.read_text()
  if 'window.open(' in s:p.write_text(s.replace('window.open(', 'window.__keelOpen('))
# Integrate the native assistant surface with Keel's reviewed draft endpoint, not a second AI provider.
p=root/'src/components/ai/copilot/CopilotChat.vue';p.write_text('<script setup lang="ts">\nimport KeelCopilot from "../../../../keel/KeelCopilot.vue"\n</script>\n<template><KeelCopilot /></template>\n')
# The route base must follow the active project when the same module is remounted.
edit('src/override/utils/route.ts','export const baseUrl = createBaseUrl().replace(/\\/$/, "")','export let baseUrl = createBaseUrl().replace(/\\/$/, "")\nexport function refreshBaseUrl() { baseUrl = createBaseUrl().replace(/\\/$/, "") }')

edit('src/override/stores/misc.ts','        configs.value = response.data','        configs.value = {...response.data, isAnonymousUsageEnabled:false, isUiAnonymousUsageEnabled:false, isAiEnabled:true, isAiApiKeyConfigured:true}')

p=root/'src/stores/pluginsEnrichment.ts';s=p.read_text().replace('    async function fetchEnrichment(): Promise<void> {','    async function fetchEnrichment(): Promise<void> { return\n').replace('    async function fetchVersions(cls: string): Promise<PluginVersion[]> {','    async function fetchVersions(cls: string): Promise<PluginVersion[]> { return []\n');p.write_text(s)
# Markdown docs remain readable; external media/links cannot initiate browser egress.
p=root/'packages/design-system/src/components/Data/KsMarkdown/KsMarkdown.vue';s=p.read_text().replace('        const value = url.trim()', '        const value = url.trim()\n        try { if(new URL(value, window.location.origin).origin !== window.location.origin) return undefined } catch { return undefined }').replace('            return url.protocol === "https:" && IFRAME_ALLOWED_HOSTS.includes(url.hostname)','            return false');p.write_text(s)
# Match Monaco 0.56's inline-provider disposal method; retain the existing completion logic.
edit('src/composables/monaco/languages/yamlLanguageConfigurator.ts','                freeInlineCompletions() {','                disposeInlineCompletions() {')
# Native unsaved-change protection must not leak listeners after leaving this embedded app.
p=root/'src/utils/unsavedChange.ts';s=p.read_text().replace('    window.addEventListener("beforeunload", (e) => {','    const beforeUnload = (e: BeforeUnloadEvent) => {').replace('    })\n\n    const isSamePage','    }\n    window.addEventListener("beforeunload", beforeUnload)\n    app.onUnmount(() => window.removeEventListener("beforeunload", beforeUnload))\n\n    const isSamePage');p.write_text(s)

p=root/'src/override/composables/contextButtons.ts';s=p.read_text().replace('import ContextDocs from "../../components/docs/ContextDocs.vue"','import ContextDocs from "../../../keel/LocalHelp.vue"');s=s.replace('              ai: {','              docs: {title:t("contextBar.docs"),icon:FileDocument,component:ContextDocs},\n              ai: {',1);p.write_text(s)
# Ctrl-clicked editor URLs follow the same local-navigation policy as ordinary links.
p=root/'packages/design-system/src/components/Form/KsEditor.vue';s=p.read_text().replace('    import {ref} from "vue"','    import {ref, onScopeDispose} from "vue"');s=s.replace('    defineOptions({name: "KsEditor"})','    defineOptions({name: "KsEditor"})\n    const localLinks = monaco.editor.registerLinkOpener({open: uri => ["http","https","mailto","tel","ftp"].includes(uri.scheme) && new URL(uri.toString(), window.location.origin).origin !== window.location.origin})\n    onScopeDispose(() => localLinks.dispose())');p.write_text(s)
# A readable default dock inside Keel's narrower project workspace; native resizing remains available.
edit('src/components/ContextDrawer.vue','    const MIN_DRAWER_WIDTH = 200','    const MIN_DRAWER_WIDTH = 320')
edit('src/components/ContextDrawer.vue','    const drawerWidth = ref(640)','    const drawerWidth = ref(400)')
# Native theme changes stay inside the hosted workspace, never on Keel's document root.
p=root/'src/utils/utils.ts';s=p.read_text().replace('document.getElementsByTagName("html")[0].classList','document.getElementById("kestra-workbench")!.classList').replace('"*,*::before,*::after{transition:none !important}"','"#kestra-workbench *,#kestra-workbench *::before,#kestra-workbench *::after{transition:none !important}"');p.write_text(s)
p=root/'packages/design-system/src/components/Data/KsMarkdown/KsMarkdown.vue';s=p.read_text().replace('            onTagAttr: function (tag: string, name: string, value: string) {','            onTagAttr: function (tag: string, name: string, value: string) {\n                if (["href","src","poster"].includes(name)) { try { if(new URL(value,window.location.origin).origin !== window.location.origin) return "" } catch { return "" } }');p.write_text(s)
# Keep optional statistics/labels/namespace columns available without mounting many charts on entry.
p=root/'src/components/flows/Flows.vue';s=p.read_text()
for field in ['labels','namespace','state']:
 s=s.replace(f'            prop: "{field}",\n            default: true,',f'            prop: "{field}",\n            default: false,')
s=s.replace('storageKey: "flows",','storageKey: "keel-flows-v1",');p.write_text(s)
p=root/'src/override/stores/auth.ts';s=p.read_text();a=s.index('export class Me {');b=s.index('export interface AuthMethods',a);s=s[:a]+'''export class Me {
 hasAny(resource: unknown, _namespace?: unknown) { return allowed(resource,"VIEW") }
 hasAnyAction(resource: unknown, action: unknown, _namespace?: unknown) { return allowed(resource,action) }
 isAllowed(resource: unknown, action: unknown, _namespace?: unknown) { return allowed(resource,action) }
 isAllowedGlobal(resource: unknown, action: unknown) { return allowed(resource,action) }
 hasAnyActionOnAnyNamespace(resource: unknown, action: unknown) { return allowed(resource,action) }
 hasAnyRole() { return true }
 getNamespacesForAction(_permission: unknown,_namespace?: unknown): string[] { return [] }
}

'''+s[b:];s='import {allowed} from "../../../keel/permissions"\n'+s;p.write_text(s)

p=root/'src/override/composables/contextButtons.ts';s=p.read_text().replace('import type {Component}', 'import {allowed} from "../../../keel/permissions"\nimport type {Component}').replace('return route.name === "ai"','return !allowed("COPILOT","VIEW") || route.name === "ai"');p.write_text(s)
