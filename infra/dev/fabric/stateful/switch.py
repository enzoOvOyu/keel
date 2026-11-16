#!/usr/bin/env python3
"""Explicit stateful Docker NVUE command subset, never hardware or production facts."""
import copy,fcntl,json,os,pathlib,sys,time
root=pathlib.Path('/var/lib/keel-mock');root.mkdir(parents=True,exist_ok=True)
with (root/'lock').open('w') as lock:
 fcntl.flock(lock,fcntl.LOCK_EX)
 path=root/'state.json'
 if path.exists():state=json.loads(path.read_text())
 else:
  index=int(os.environ.get('MOCK_INDEX','1'));mac='02:fa:00:00:00:%02x'%index
  state={'fixture':True,'serial':os.environ.get('MOCK_SERIAL_PREFIX','KEEL-STATEFUL')+'-%02d'%index,'mac':mac,'nos':'5.16.0','applied':{},'pending':{},'history':[],'faults':{},'interfaces':{'eth0':{'address':mac,'operstate':'UP'},**{'swp%d'%i:{'address':'02:fa:00:%02x:00:%02x'%(index,i),'operstate':'UP'}for i in range(1,9)}},'lldp':[]}
 args=sys.argv[1:];cmd=pathlib.Path(sys.argv[0]).name
 if cmd=='mock-fault':
  state['faults'][args[0]]=args[1] if len(args)>1 else True
 elif cmd=='mock-state':
  print(json.dumps(state))
  if path.exists():sys.exit(0)
 elif cmd=='decode-syseeprom':print(json.dumps({'tlv':[{'name':'Product Name','value':'Keel stateful Docker NVUE fixture'},{'name':'Manufacturer','value':'NVIDIA'},{'name':'Serial Number','value':state['serial']}]}))
 elif cmd=='lldpctl':print(json.dumps({'lldp':{'interface':state['lldp']}}))
 elif cmd=='ip':print(json.dumps([dict(ifname=n,link_type='ether',**v,**({'phys_port_name':n[3:]}if n.startswith('swp')else{}))for n,v in state['interfaces'].items()]))
 elif cmd=='nv':
  if state['faults'].get('timeout')=='true':time.sleep(90)
  if state['faults'].get('command_failure')=='true':print('Injected command failure',file=sys.stderr);sys.exit(1)
  if args[:2]==['config','show']:print(json.dumps(state['applied']))
  elif args[:2]==['config','diff']:print(json.dumps({'applied':state['applied'],'pending':state['pending']}))
  elif args[:2]==['config','apply']:
   roce=state['pending'].get('qos',{}).get('roce')
   if roce and roce.get('mode'):
    lossless=roce['mode']!='lossy'
    roce['pfc']={'pfc-priority':[3]if lossless else [],'rx-enabled':'enabled'if lossless else 'disabled','tx-enabled':'enabled'if lossless else 'disabled'}
    roce['congestion-control']={'congestion-mode':'ECN','min-threshold':150000,'max-threshold':1501500}
    roce['mapping']=[{'switch-prio':i,'traffic-class':i if i in [3,6]else 0}for i in range(8)]
    roce['pool']=[{'name':'fixture-lossy-ingress','size':'50%'},{'name':'fixture-roce-egress','size':'inf'}]
   state['applied']=copy.deepcopy(state['pending'])
   state['history'].append({'at':time.time(),'operation':'apply','config':copy.deepcopy(state['applied'])});print('Applied')
  elif args and args[0] in ['set','unset']:
   node=state['pending'];keys=args[1:-1];value=args[-1]
   for k in keys[:-1]:node=node.setdefault(k,{})
   if args[0]=='set':
    if args[1:4] in [['system','dns','server'],['service','ntp','server']]or (len(args)>4 and args[-3:-1]==['bond','member']):node.setdefault(keys[-1],{})[value]={}
    else:node[keys[-1]]=value
   else:node.pop(keys[-1],None)
   state['history'].append({'at':time.time(),'operation':args[0],'args':args[1:]})
  elif args and args[0]=='show':
   node=state['applied']
   for k in args[1:]:
    if k in ['--output','json','--color','off']:continue
    if isinstance(node,dict):node=node.get(k,{})
   print(json.dumps(node))
  else:print('Unsupported fixture CLI',file=sys.stderr);sys.exit(2)
 else:print('Unsupported command',file=sys.stderr);sys.exit(2)
 temporary=path.with_suffix('.tmp');temporary.write_text(json.dumps(state,indent=2));temporary.replace(path)
