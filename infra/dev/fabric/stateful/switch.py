#!/usr/bin/env python3
"""Explicit stateful Docker NVUE command subset, never hardware or production facts."""
import copy, fcntl, ipaddress, json, os, pathlib, socket, sys, time


def address_keys(value):
    if isinstance(value, dict):
        return list(value)
    return [value] if isinstance(value, str) else []


def ip_links(state, args):
    applied = state["applied"].get("interface", {})
    names = state["interfaces"].keys() | applied.keys()
    if "dev" in args:
        names &= {args[args.index("dev") + 1]}
    links = []
    for name in sorted(names):
        config = applied.get(name, {})
        info = dict(state["interfaces"].get(name, {}))
        info.update(ifname=name, link_type=config.get("type", "ether"))
        if name.startswith("swp"):
            info["phys_port_name"] = name[3:]
        master = config.get("ip", {}).get("vrf")
        if master:
            info["master"] = master
        info["addr_info"] = []
        for family, kind in (("ipv4", "inet"), ("ipv6", "inet6")):
            if "-4" in args and family == "ipv6":
                continue
            for raw in address_keys(config.get(family, {}).get("address")):
                prefix = ipaddress.ip_interface(raw)
                info["addr_info"].append(dict(family=kind, local=str(prefix.ip), prefixlen=prefix.network.prefixlen, scope="global"))
        links.append(info)
    return links


def change_config(pending, args):
    """Use named objects for VRFs, prefixes and gateways, like NVUE show."""
    verb = args[0]
    if args[:2] == ["set", "vrf"] and len(args) == 3:
        vrfs = pending.get("vrf", {})
        if isinstance(vrfs, str):
            vrfs = {vrfs: {}}
        vrfs.setdefault(args[2], {})
        pending["vrf"] = vrfs
        return

    keys = args[1:-1] if verb == "set" else args[1:]
    node = pending
    for key in keys[:-1]:
        old = node.get(key)
        if verb == "unset" and not isinstance(old, dict):
            return
        if not isinstance(old, dict):
            old = {old: {}} if isinstance(old, str) else {}
            node[key] = old
        node = old
    if verb == "unset":
        node.pop(keys[-1], None)
        return
    value = args[-1]
    collection = (
        args[1:4] in [["system", "dns", "server"], ["service", "ntp", "server"]]
        or keys[-2:] == ["bond", "member"]
        or (keys[0] == "interface" and keys[-1] in ("address", "gateway"))
        or (keys[0] == "vrf" and keys[-3:-2] == ["address-family"] and keys[-1] == "network")
    )
    if collection:
        node[keys[-1]] = dict.fromkeys(address_keys(node.get(keys[-1])) + [value], {})
    else:
        node[keys[-1]] = value


if pathlib.Path(sys.argv[0]).name == "systemctl":
    if sys.argv[1:] != ["enable", "--now", "ssh"]:
        raise SystemExit("Unsupported fixture service operation")
    with socket.create_connection(("127.0.0.1", 22), timeout=2) as ssh:
        if not ssh.recv(120).startswith(b"SSH-2.0-"):
            raise SystemExit("The fixture's SSH service is unavailable")
    raise SystemExit(0)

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
 elif cmd=='ip':print(json.dumps(ip_links(state,args)))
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
  elif args[:2]==['config','save']:
   state['startup']=copy.deepcopy(state['applied'])
   state['history'].append({'at':time.time(),'operation':'save'});print('Saved')
  elif args and args[0] in ['set','unset']:
   change_config(state['pending'],args)
   state['history'].append({'at':time.time(),'operation':args[0],'args':args[1:]})
  elif args and args[0]=='show':
   node=state['applied']
   for k in args[1:]:
    if k in ['--output','json','--color','off']:continue
    if isinstance(node,dict):node=node.get(k,{})
   print(json.dumps(node))
  else:print('Unsupported fixture CLI',file=sys.stderr);sys.exit(2)
 else:print('Unsupported command',file=sys.stderr);sys.exit(2)
 # 回读保留同一已应用状态。大规模回采不反复写配置与命令历史。
 if not path.exists() or cmd=='mock-fault' or (cmd=='nv' and
    (args[0] in ('set','unset') or args[:2] in (['config','apply'],['config','save']))):
  temporary=path.with_suffix('.tmp');temporary.write_text(json.dumps(state,separators=(',',':')));temporary.replace(path)
