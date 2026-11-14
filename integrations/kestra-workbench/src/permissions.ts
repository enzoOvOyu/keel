// UI adaptation only: Keel authorizes every native request on the server.
export function allowed(resource: unknown, action: unknown): boolean {
 const permissions=(window as unknown as {__keelFlowPermissions:Set<string>}).__keelFlowPermissions
 const kind=String(resource).toUpperCase()
 if(Array.isArray(action))return action.some(value=>allowed(resource,value))
 const operation=String(action).toUpperCase()
 if(kind==='COPILOT')return permissions.has('flows.manage')
 if(['VIEW','LIST','FOLLOW','ACCESS_LOGS','ACCESS_OUTPUTS','ACCESS_FILES','EXPORT','VALIDATE','USE'].includes(operation))return permissions.has('flows.read')
 if(operation==='EXECUTE'||(kind==='EXECUTION'&&operation==='CREATE'))return permissions.has('autojobs.execution.launch')
 if(kind==='EXECUTION')return permissions.has('autojobs.execution.manage')
 return permissions.has('flows.manage')
}
