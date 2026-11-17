#!/usr/bin/env python3
"""Build and verify Ubuntu and original NVUE containers, without claiming full VX behavior."""
import argparse, datetime, json, pathlib, subprocess
root = pathlib.Path(__file__).resolve().parents[3]
parser = argparse.ArgumentParser()
parser.add_argument('--skip-build', action='store_true')
args = parser.parse_args()
tag = 'keel-v2-dev-flows-ubuntu-gpu:26.10-r1'
def run(*cmd):
    return subprocess.check_output(cmd, text=True).strip()
if not args.skip_build:
    subprocess.run(['docker', 'build', '-t', tag, '-f', str(root/'infra/dev/flows-runtime/Dockerfile'), str(root/'infra/dev/flows-runtime')], check=True)
    subprocess.run(['docker', 'build', '-t', 'keel-v2-dev-flows-nvue:5.18.3-r1', '-f', str(root/'infra/dev/flows-runtime/Dockerfile.nvue'), str(root/'infra/dev/flows-runtime')], check=True)
image = json.loads(run('docker','image','inspect',tag))[0]
commands = ['bash','python3','ssh','ansible','curl','jq','ip','ethtool','lspci','numactl','nvme','smartctl','ibv_devinfo','ibstat','ib_write_bw','iperf3','fio','shellcheck','yamllint','dmidecode']
verify = 'set -eu; . /etc/os-release; test "$ID" = ubuntu; test "$VERSION_ID" = 26.10; ' + '; '.join('command -v '+c+' >/dev/null' for c in commands)
subprocess.run(['docker','run','--rm','--network','none','--cpus','1','--memory','512m','--cap-drop','ALL',image['Id'],'bash','-lc',verify],check=True)
catalog = {'items': [
    {'environment_id':'ubuntu-26.10-gpu-r1','name':'Ubuntu 26.10 · GPU implementation tools','os_name':'Ubuntu','os_version':'26.10','kind':'container','image_ref':image['Id'],'image_tag':tag,'verified_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'available':True,'tools':commands,'limitations':['No GPU/ASIC access or driver validation','No full systemd boot','Container dry-run networking is disabled']},
    {'environment_id':'cumulus-nvue-5.18.3-r1','name':'Cumulus 5.18.3 · NVUE command validation','os_name':'Debian 12 + NVIDIA NVUE','os_version':'Cumulus 5.18.3 repository / NVUE 1.14.0.81-cl5.18.2u5','kind':'container','available':False,'unavailable_reason':'Original NVIDIA NVUE packages have not yet passed this host verification.','tools':[],'limitations':['Not a complete Cumulus VX appliance','No ASIC, real port, forwarding or RoCE performance validation']}

]}
nvue_tag='keel-v2-dev-flows-nvue:5.18.3-r1'
try:
    nvue=json.loads(run('docker','image','inspect',nvue_tag))[0]
    program="""import subprocess,json
cases=[(['nv','--help'],0),(['nv','set','system','hostname','keel-env-check'],0),(['nv','config','diff'],1),(['nv','set','made-up-command','x'],1)]
results=[]
for command,expected in cases:
    r=subprocess.run(command,capture_output=True,text=True,timeout=30)
    assert r.returncode==expected,(command,r.returncode,r.stderr)
    if command==['nv','config','diff']: assert 'keel-env-check' in r.stdout
    if 'made-up-command' in command: assert 'not one of' in r.stderr
    results.append({'command':command,'exit_code':r.returncode,'stdout':r.stdout[:1600],'stderr':r.stderr[:1600]})
print(json.dumps(results))
"""
    verified=run('docker','run','--rm','--network','none','--cpus','1','--memory','1g',nvue['Id'],'python3','-c',program)
    row=catalog['items'][1]
    row.update(available=True,image_ref=nvue['Id'],image_tag=nvue_tag,entry_point=['/usr/local/bin/keel-nvue-entrypoint'],verified_at=datetime.datetime.now(datetime.timezone.utc).isoformat(),tools=['bash','python3','ssh','curl','jq','ip','ethtool','shellcheck','nv --help','nv set system hostname','nv config diff'])
    row.pop('unavailable_reason',None)
    evidence=root/'docs/qa/flows/container-dry-run'
    evidence.mkdir(parents=True,exist_ok=True)
    (evidence/'nvue-image-validation.json').write_text(json.dumps({'image':nvue['Id'],'repository_release':'5.18.3','package_version':'1.14.0.81-cl5.18.2u5','cases':json.loads(verified)},indent=2)+'\n')
except (subprocess.CalledProcessError,AssertionError,ValueError) as error:
    catalog['items'][1]['unavailable_reason']='NVUE container verification failed; inspect build/validation output. No fallback to a fake NOS.'
    print('NVUE unavailable:',type(error).__name__)
path = root/'services/api/internal/flows/execution-environments.json'
path.write_text(json.dumps(catalog,indent=2)+'\n')
print('Verified environment catalog:',path)
print('Ubuntu immutable image:',image['Id'])
