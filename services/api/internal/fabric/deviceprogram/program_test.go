package deviceprogram

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestReviewedCommandsReadSwitchportMembership(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python is required to run the device program fixture")
	}
	program, err := ReviewedCommands(true)
	if err != nil {
		t.Fatal(err)
	}
	const fixture = `
import builtins,json,os,pathlib,subprocess,tempfile,types

port=lambda name,master=None: dict(ifname=name, **({'master':master} if master else {}))
bridge=dict(ifname='br_default',linkinfo=dict(info_kind='bridge',info_data=dict(vlan_filtering=1)))
pvid=lambda vlan: dict(vlan=vlan,flags=['PVID','Egress Untagged'])
requests={
 ('decode-syseeprom','-j'):[{'name':'serial number','value':'LAB-SERIAL'}],
 ('ip','-j','link','show','dev','eth0'):[{'ifname':'eth0','address':'02:00:00:00:00:01'}],
 ('ip','-d','-j','link','show'):[port('swp1','br_default'),port('swp2','bond1'),port('bond1','br_default'),port('swp3','br_default'),bridge],
 ('bridge','-j','vlan','show'):[
  dict(ifname='swp1',vlans=[pvid(101)]),
  dict(ifname='bond1',vlans=[pvid(200),dict(vlan=210,vlanEnd=212)]),
  dict(ifname='swp3',vlans=[pvid(1),dict(vlan=201)]),
 ],
 ('nv','show','interface','bond1','--output','json'):{'bond':{'member':{'swp2':{}}}},
}
def call(argv,**kwargs):
 key=tuple(argv)
 if key in requests:return types.SimpleNamespace(returncode=0,stdout=json.dumps(requests[key]),stderr='')
 if argv[:3]==['nv','show','interface']:return types.SimpleNamespace(returncode=0,stdout='{}',stderr='')
 raise AssertionError(argv)
subprocess.run=call
pathlib.Path.read_text=lambda self:'ID=cumulus\nVERSION_ID=5.16.0\n'
builtins.open=lambda *args,**kwargs:tempfile.TemporaryFile()
os.environ['KEEL_TARGET_INPUT']=json.dumps({
 'asset_id':'fixture','commands':[],'nos_version_prefix':'5.16','expected_serial':'LAB-SERIAL',
 'port_names':{'access':'swp1','bond':'swp2','unexpected-native':'swp3','missing':'swp4'},
 'expected_configuration':{'ports':[
  {'port_id':'access','switchport':{'mode':'access','access_vlan':101}},
  {'port_id':'bond','bond_name':'bond1','switchport':{'mode':'trunk','allowed_vlans':[212,210,211],'native_vlan':200}},
  {'port_id':'unexpected-native','switchport':{'mode':'trunk','allowed_vlans':[201]}},
  {'port_id':'missing','switchport':{'mode':'access','access_vlan':101}},
 ]},
})
exec(os.environ['KEEL_FIXTURE_PROGRAM'])
`
	cmd := exec.Command(python, "-c", fixture)
	cmd.Env = append(cmd.Environ(), "KEEL_FIXTURE_PROGRAM="+program)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fixture failed: %s (%v)", out, err)
	}
	_, result, ok := strings.Cut(string(out), "KEEL_RESULT_JSON=")
	if !ok {
		t.Fatalf("missing structured result: %s", out)
	}
	var payload struct {
		Data struct {
			Status        string `json:"status"`
			Configuration struct {
				Ports []struct {
					PortID     string         `json:"port_id"`
					Switchport map[string]any `json:"switchport"`
				} `json:"ports"`
			} `json:"configuration"`
			OperationalChecks []struct {
				Code    string `json:"code"`
				Status  string `json:"status"`
				Checked int    `json:"checked"`
				Passed  int    `json:"passed"`
			} `json:"operational_checks"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(result), &payload); err != nil {
		t.Fatal(err)
	}
	data := payload.Data
	ports, checks := data.Configuration.Ports, data.OperationalChecks
	if data.Status != "success" || len(ports) != 4 || ports[0].Switchport["access_vlan"] != float64(101) ||
		ports[1].Switchport["native_vlan"] != float64(200) || ports[2].Switchport["native_vlan"] != float64(1) || ports[3].Switchport != nil {
		t.Fatalf("incorrect measured switchport evidence: %+v", data)
	}
	if len(checks) != 1 || checks[0].Code != "switchport_vlan" || checks[0].Status != "attention" || checks[0].Checked != 4 || checks[0].Passed != 2 {
		t.Fatalf("incorrect switchport coverage: %+v", checks)
	}
}
