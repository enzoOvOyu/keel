package fabric

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"github.com/pin/tftp/v3"
	"net"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	f "keel/services/api/internal/fabricclient"
)

// Keep V1 bytes unchanged for existing immutable profiles.
const builtinCumulusBootstrapV2 = `#!/usr/bin/env python3
# CUMULUS-AUTOPROVISIONING
import json,os,subprocess
filename=os.environ.get('KEEL_ZTP_PARAMETERS_FILE','')
if filename:
 try:
  with open(filename) as source:data=json.load(source)
 except ValueError:data={}
 if data.get('format')=='keel.cumulus.bootstrap.v1':
  for command in data['commands']:
   if len(command)<2 or command[0]!='nv' or command[1] not in ('set','unset'):raise RuntimeError('Invalid bootstrap parameter command')
   subprocess.run(command,check=True)
  if data['commands']:
   subprocess.run(['nv','config','apply','--assume-yes'],check=True)
   subprocess.run(['nv','config','save'],check=True)
 else:
  subprocess.run(['nv','config','patch',filename],check=True)
  subprocess.run(['nv','config','apply','--assume-yes'],check=True)
  subprocess.run(['nv','config','save'],check=True)
subprocess.run(['systemctl','enable','--now','ssh'],check=True)
`

func builtinZTPPayload(hash string) ([]byte, error) {
	for _, v := range []string{builtinCumulusBootstrap, builtinCumulusBootstrapV2} {
		if fmt.Sprintf("%x", sha256.Sum256([]byte(v))) == hash {
			return []byte(v), nil
		}
	}
	return nil, taskError("BOOTSTRAP_FILE_HASH_MISMATCH", "Pinned built-in bootstrap is unavailable")
}
func shellValue(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
func bootToken(t f.FabricZTPTarget) string {
	u, _ := url.Parse(t.BootstrapUrl)
	return path.Base(u.Path)
}
func tftpBootURL(batch f.FabricZTPBatch, t f.FabricZTPTarget, installer bool) string {
	base, _ := url.Parse(t.BootstrapUrl)
	name := "bootstrap_" + bootToken(t) + ".sh"
	if installer {
		name = "installer_" + bootToken(t) + ".sh"
	}
	return (&url.URL{Scheme: "tftp", Host: base.Hostname(), Path: "/" + name}).String()
}
func stageTFTPBatch(batch f.FabricZTPBatch) error {
	for _, t := range batch.Targets {
		// TFTP supplies the first-stage script; the authenticated HTTP exchange records identity and delivery.
		shim := fmt.Sprintf(`#!/bin/sh
# CUMULUS-AUTOPROVISIONING
exec python3 - <<'KEEL_BOOTSTRAP'
import json,pathlib,subprocess,urllib.request
serial=''
manufacturer=''
try:
 data=json.loads(subprocess.check_output(['decode-syseeprom','-j'],text=True))
 def fields(obj):
  if isinstance(obj,dict):
   for key,value in obj.items():
    if key.lower().replace('_',' ') in ('serial number','serial'):yield ('Serial Number',value)
    if key.lower()=='manufacturer':yield ('Manufacturer',value)
   if obj.get('name') in ('Serial Number','Manufacturer'):yield (obj['name'],obj.get('value',''))
   for value in obj.values():yield from fields(value)
  elif isinstance(obj,list):
   for item in obj:yield from fields(item)
 for key,value in fields(data):
  if key=='Serial Number':serial=str(value)
  if key=='Manufacturer':manufacturer=str(value)
except (OSError,ValueError,subprocess.CalledProcessError):pass
mac=pathlib.Path('/sys/class/net/eth0/address').read_text().strip()
request=urllib.request.Request(%q,headers={'CUMULUS-MGMT-MAC':mac,'CUMULUS-SERIAL':serial,'CUMULUS-MANUFACTURER':manufacturer})
with urllib.request.urlopen(request,timeout=60) as response:script=response.read()
exec(compile(script,'keel-bootstrap','exec'),{'__name__':'__main__'})
KEEL_BOOTSTRAP
`, t.BootstrapUrl)
		if e := writeTFTPFile("bootstrap_"+bootToken(t)+".sh", []byte(shim)); e != nil {
			return e
		}
		if batch.BootMode != nil && *batch.BootMode == "onie" {
			installer := fmt.Sprintf(`#!/bin/sh
set -u
mac=$(cat /sys/class/net/eth0/address)
report() {
 data=$(printf '{"management_mac":"%%s","stage":"%%s","message":"ONIE installer exit %%s"}' "$mac" "$1" "$2")
 wget -q -O /dev/null --header='Content-Type: application/json' --post-data="$data" %s
}
report installing 0 || exit 1
set +e
onie-nos-install %s
result=$?
if [ "$result" -eq 0 ]; then report installer_returned "$result" || true; else report failed "$result" || true; fi
exit "$result"
`, shellValue(t.BootstrapUrl+"/progress"), shellValue(batch.Environment.NosImageUrl))
			if e := writeTFTPFile("installer_"+bootToken(t)+".sh", []byte(installer)); e != nil {
				return e
			}
		}
	}
	return nil
}

func probeTFTP(host string) (bool, string) {
	// The control-plane probe may use the Docker bridge on a multi-homed host.
	if configured := os.Getenv("KEEL_ZTP_TFTP_PROBE_HOST"); configured != "" {
		host = configured
	}
	if e := writeTFTPFile("keel-health.txt", []byte("keel-ztp-ready\n")); e != nil {
		return false, e.Error()
	}
	client, e := tftp.NewClient(net.JoinHostPort(host, "69"))
	if e != nil {
		return false, e.Error()
	}
	client.SetTimeout(time.Second)
	client.SetRetries(2)
	reader, e := client.Receive("keel-health.txt", "octet")
	if e != nil {
		return false, e.Error()
	}
	var body bytes.Buffer
	if _, e = reader.WriteTo(&body); e != nil {
		return false, e.Error()
	}
	if body.String() != "keel-ztp-ready\n" {
		return false, "Unexpected TFTP health response"
	}
	return true, "TFTP bootstrap files are reachable"
}
