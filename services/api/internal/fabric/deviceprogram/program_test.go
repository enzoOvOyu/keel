package deviceprogram

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"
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
 ('nv','show','interface','swp5','--output','json'):{'ipv4':{'address':{'192.0.2.9/31':{}},'forward':{'operational':'disabled'}},'ip':{'vrf':'default'}},
 ('nv','show','qos','roce','--output','json'):{
  'mode':'lossless','pfc':{'pfc-priority':4},'congestion-control':{'congestion-mode':'ecn, absolute'},
 },
 ('nv','show','qos','congestion-control','default-global','traffic-class','3','--output','json'):{'ecn':{'applied':'disable'}},
 ('nv','show','qos','mapping','default-global','--output','json'):{'trust':{'applied':'l3'}},
 ('nv','show','qos','mapping','default-global','dscp','26','--output','json'):{'switch-priority':{'applied':4}},
 ('nv','show','interface','qos-roce-counters','--output','json'):{},
 ('nv','show','interface','swp1','qos','roce','counters','--output','json'):{'ecn-marked-packets':0},
 ('nv','show','vrf','fabric','router','bgp','--output','json'):{
  'autonomous-system':65101,'router-id':'192.0.2.1',
  'path-selection':{'multipath':{'aspath-ignore':{'applied':'disabled'}}},
  'address-family':{
   'ipv4-unicast':{'state':{'applied':'enabled','operational':'disabled'},'network':'192.0.2.0/24'},
   'ipv6-unicast':{'state':'disabled','network':{}},
  },
 },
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
 'expected_configuration':{'routing':{'vrf':'fabric','peers':[],'ebgp_multipath_relax':True},
 'addressing':[{'interface_name':'swp5','purpose':'interface','addresses':['192.0.2.9/31'],'ipv4_forwarding':True}],'roce':{
  'mode':'lossless','ecn_enabled':True,'traffic_mark':{'field':'dscp','value':26,'priority':3},
 },'ports':[
  {'port_id':'access','switchport':{'mode':'access','access_vlan':101}},
  {'port_id':'bond','bond_name':'bond1','switchport':{'mode':'trunk','allowed_vlans':[212,210,211],'native_vlan':200}},
  {'port_id':'unexpected-native','switchport':{'mode':'trunk','allowed_vlans':[201]}},
  {'port_id':'missing','switchport':{'mode':'access','access_vlan':101}},
  {'port_id':'not-discovered','admin_state':'up','switchport':{'mode':'access','access_vlan':101}},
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
				Addressing []map[string]any `json:"addressing"`
				Routing    map[string]any   `json:"routing"`
				Roce       map[string]any   `json:"roce"`
				Ports      []struct {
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
	routing := data.Configuration.Routing
	if routing["ebgp_multipath_relax"] != false || len(data.Configuration.Addressing) != 1 || data.Configuration.Addressing[0]["ipv4_forwarding"] != false {
		t.Fatal("routing readback must report the observed disabled states")
	}
	roce := data.Configuration.Roce
	mark, _ := roce["traffic_mark"].(map[string]any)
	if roce["ecn_enabled"] != false || mark["priority"] != float64(4) {
		t.Fatalf("RoCE evidence must reflect the switch's ECN and classifier, not the requested values: %+v", roce)
	}
	ipv4, _ := routing["advertised_ipv4_prefixes"].([]any)
	ipv6, knownEmpty := routing["advertised_ipv6_prefixes"].([]any)
	if routing["ipv4_unicast_enabled"] != true || routing["ipv6_unicast_enabled"] != false ||
		len(ipv4) != 1 || ipv4[0] != "192.0.2.0/24" || !knownEmpty || len(ipv6) != 0 {
		t.Fatalf("incorrect applied BGP address family or prefix evidence: %+v", routing)
	}
	if data.Status != "success" || len(ports) != 4 || ports[0].Switchport["access_vlan"] != float64(101) ||
		ports[1].Switchport["native_vlan"] != float64(200) || ports[2].Switchport["native_vlan"] != float64(1) || ports[3].Switchport != nil {
		t.Fatalf("incorrect measured switchport evidence: %+v", data)
	}
	if len(checks) != 3 || checks[0].Code != "port_link" || checks[0].Status != "not_collected" || checks[0].Checked != 1 ||
		checks[1].Code != "switchport_vlan" || checks[1].Status != "attention" || checks[1].Checked != 5 || checks[1].Passed != 2 ||
		checks[2].Code != "roce_counters" || checks[2].Status != "not_collected" || checks[2].Checked != 5 || checks[2].Passed != 1 {
		t.Fatalf("incorrect switchport coverage: %+v", checks)
	}
}

func TestReviewedCommandsExecutionResult(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python is required to run the device program fixture")
	}
	const fixture = `
import builtins,json,os,pathlib,subprocess,tempfile,time,types

mode=os.environ['KEEL_FIXTURE_MODE']
description='leaf uplink' if mode!='long_failure' else 'long command '*400
commands=[
 ['nv','set','system','hostname','keel-fixture'],
 ['nv','set','interface','swp1','description',description],
 ['nv','config','apply'],
]
if mode=='large_trace':
 commands=[['nv','show']]*8192
calls=dict(commands=0,readback=False)
clock_ns=1000000000
time.monotonic_ns=lambda:clock_ns
def reply(stdout='',stderr='',returncode=0):
 return types.SimpleNamespace(stdout=stdout,stderr=stderr,returncode=returncode)
def call(argv,**kwargs):
 global clock_ns
 if argv==['decode-syseeprom','-j']:
  return reply('[{"name":"serial number","value":"LAB-SERIAL"}]')
 if argv==['ip','-j','link','show','dev','eth0']:
  return reply('[]')
 if argv in commands:
  assert kwargs['stdout']==subprocess.DEVNULL
  calls['commands']+=1
  clock_ns+=(10 if mode=='large_trace' else calls['commands'])*1000000
  if argv==commands[1] and mode in ('command_failed','long_failure'):
   return reply(stderr='device refused change',returncode=23)
  if argv==commands[1] and mode=='timeout':
   raise subprocess.TimeoutExpired(argv,60)
  return reply()
 if argv[:3]==['nv','show','system']:
  calls['readback']=True
  if mode=='readback_failed':
   return reply(stderr='device readback failed',returncode=9)
  return reply('{}')
 raise AssertionError(argv)
subprocess.run=call
pathlib.Path.read_text=lambda self:'ID=cumulus\nVERSION_ID=5.16.0\n'
builtins.open=lambda *args,**kwargs:tempfile.TemporaryFile()
os.environ['KEEL_TARGET_INPUT']=json.dumps({
 'asset_id':'fixture','commands':commands,'nos_version_prefix':'5.16',
 'expected_serial':'DIFFERENT-CI' if mode=='identity_conflict' else 'LAB-SERIAL',
 'expected_configuration':{'baseline':{}},
})
try:
 exec(os.environ['KEEL_FIXTURE_PROGRAM'])
finally:
 print('KEEL_FIXTURE_CALLS='+json.dumps(calls))
`
	type commandExecution struct {
		Status        string          `json:"status"`
		StartedAt     time.Time       `json:"started_at"`
		EndedAt       time.Time       `json:"ended_at"`
		FailedCommand *string         `json:"failed_command"`
		ExitCode      *int            `json:"exit_code"`
		Error         string          `json:"error"`
		Steps         json.RawMessage `json:"steps"`
		StepsInStdout bool            `json:"steps_in_stdout"`
	}
	for _, scenario := range []struct {
		name, status, errorCode, commandStatus string
		steps                                  string
		commands                               int
		readOnly, readback                     bool
	}{
		{name: "success", status: "success", commandStatus: "success", steps: "[[0,1,0],[1,3,0],[3,6,0]]", commands: 3, readback: true},
		{name: "command_failed", status: "failed", errorCode: "COMMAND_FAILED", commandStatus: "failed", steps: "[[0,1,0],[1,3,23]]", commands: 2},
		{name: "long_failure", status: "failed", errorCode: "COMMAND_FAILED", commandStatus: "failed", steps: "[[0,1,0],[1,3,23]]", commands: 2},
		{name: "timeout", status: "failed", errorCode: "COMMAND_FAILED", commandStatus: "failed", steps: "[[0,1,0],[1,3,null]]", commands: 2},
		{name: "readback_failed", status: "failed", errorCode: "READBACK_FAILED", commandStatus: "success", steps: "[[0,1,0],[1,3,0],[3,6,0]]", commands: 3, readback: true},
		{name: "large_trace", status: "success", commandStatus: "success", commands: 8192, readback: true},
		{name: "identity_conflict", status: "failed", errorCode: "IDENTITY_CONFLICT"},
		{name: "read_only", status: "success", readOnly: true, readback: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			program, err := ReviewedCommands(scenario.readOnly)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(python, "-c", fixture)
			cmd.Env = append(cmd.Environ(), "KEEL_FIXTURE_PROGRAM="+program, "KEEL_FIXTURE_MODE="+scenario.name)
			out, err := cmd.CombinedOutput()
			if scenario.status == "failed" {
				if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
					t.Fatalf("expected failure exit code 1, got %v: %s", err, out)
				}
			} else if err != nil {
				t.Fatalf("fixture failed: %v: %s", err, out)
			}
			var payload struct {
				Data struct {
					Status           string            `json:"status"`
					ErrorCode        string            `json:"error_code"`
					CommandExecution *commandExecution `json:"command_execution"`
				} `json:"data"`
			}
			var calls struct {
				Commands int  `json:"commands"`
				Readback bool `json:"readback"`
			}
			var stdoutSteps [][3]int
			for _, line := range strings.Split(string(out), "\n") {
				if value, ok := strings.CutPrefix(line, "KEEL_RESULT_JSON="); ok {
					if len(value) > 65536 {
						t.Fatalf("result exceeds Flows limit: %d bytes", len(value))
					}
					if err := json.Unmarshal([]byte(value), &payload); err != nil {
						t.Fatal(err)
					}
				}
				if value, ok := strings.CutPrefix(line, "KEEL_FIXTURE_CALLS="); ok {
					if err := json.Unmarshal([]byte(value), &calls); err != nil {
						t.Fatal(err)
					}
				}
				if value, ok := strings.CutPrefix(line, "KEEL_FABRIC_COMMAND_STEPS="); ok {
					if err := json.Unmarshal([]byte(value), &stdoutSteps); err != nil {
						t.Fatal(err)
					}
				}
			}
			data := payload.Data
			if data.Status != scenario.status || data.ErrorCode != scenario.errorCode || calls.Commands != scenario.commands || calls.Readback != scenario.readback {
				t.Fatalf("incorrect result or executed steps: %s", out)
			}
			record := data.CommandExecution
			if scenario.commandStatus == "" {
				if record != nil {
					t.Fatalf("unexpected command execution record: %+v", record)
				}
				return
			}
			if record == nil || record.Status != scenario.commandStatus || record.StartedAt.IsZero() || record.EndedAt.IsZero() || record.EndedAt.Before(record.StartedAt) {
				t.Fatalf("incorrect command execution record: %+v", record)
			}
			if string(record.Steps) != scenario.steps {
				t.Fatalf("incorrect command timings or exit codes: %s", record.Steps)
			}
			if scenario.name == "large_trace" {
				if !record.StepsInStdout || len(stdoutSteps) != scenario.commands ||
					stdoutSteps[0] != [3]int{0, 10, 0} || stdoutSteps[len(stdoutSteps)-1] != [3]int{81910, 81920, 0} {
					t.Fatalf("missing or incorrect full trace in stdout: %d steps", len(stdoutSteps))
				}
			} else if record.StepsInStdout || len(stdoutSteps) > 0 {
				t.Fatalf("unexpected command trace in stdout: %d steps", len(stdoutSteps))
			}
			if scenario.commandStatus == "success" {
				if record.FailedCommand != nil || record.ExitCode != nil || record.Error != "" {
					t.Fatalf("unexpected details on successful commands: %+v", record)
				}
				return
			}
			if scenario.name == "timeout" {
				if record.ExitCode != nil || !strings.Contains(record.Error, "timed out") {
					t.Fatalf("incorrect timeout details: %+v", record)
				}
			} else if record.ExitCode == nil || *record.ExitCode != 23 || record.Error != "device refused change" {
				t.Fatalf("incorrect device failure details: %+v", record)
			}
			if scenario.name == "long_failure" {
				if record.FailedCommand != nil {
					t.Fatalf("the command exceeds the evidence limit: %+v", record)
				}
			} else if record.FailedCommand == nil || *record.FailedCommand != "nv set interface swp1 description 'leaf uplink'" {
				t.Fatalf("failed command did not preserve the exact argument vector: %+v", record)
			}
		})
	}
}
