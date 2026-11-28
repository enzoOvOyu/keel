package deviceprogram

import (
	_ "embed"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed fabric-switch-commands.yaml
var ReviewedCommandsBlueprint string

// ReviewedCommands adapts the NVUE program to the direct script runner.
// Read-only mode is fixed by the server, independently of the submitted target input.
func ReviewedCommands(readOnly bool) (string, error) {
	var blueprint struct {
		Tasks []struct {
			Tasks []struct {
				Commands []string
			}
		}
	}
	if err := yaml.Unmarshal([]byte(ReviewedCommandsBlueprint), &blueprint); err != nil {
		return "", err
	}
	wrapper := blueprint.Tasks[0].Tasks[0].Commands[0]
	_, body, ok := strings.Cut(wrapper, "python3 - <<'KEEL_NVUE'\n")
	if !ok {
		return "", fmt.Errorf("invalid NVUE blueprint script header")
	}
	body, _, ok = strings.Cut(body, "\nKEEL_NVUE")
	if !ok {
		return "", fmt.Errorf("invalid NVUE blueprint script footer")
	}
	lines := strings.Split(body, "\n")
	lines[1] += ",os,sys"
	lines[2] = "request=json.loads(os.environ['KEEL_TARGET_INPUT'])"
	lines[3] = "dry_run=False"
	if readOnly {
		lines[3] = "dry_run=True"
	}
	lines[len(lines)-1] = `if 'native_readback' in result:
 print(json.dumps(result.pop('native_readback'),separators=(',',':')))
envelope={'schema_version':'fabric.configuration.output.v1','data':result}
payload=json.dumps(envelope,separators=(',',':'))
phase=result.get('command_execution')
if len(payload)>65536 and phase is not None and 'steps' in phase:
 # Flows caps the structured result at 64 KiB and retains full stdout separately.
 print('KEEL_FABRIC_COMMAND_STEPS='+json.dumps(phase.pop('steps'),separators=(',',':')))
 phase['steps_in_stdout']=True
 payload=json.dumps(envelope,separators=(',',':'))
print('KEEL_RESULT_JSON='+payload)
if result['status'] != 'success':
 print(result['error'],file=sys.stderr)
 sys.exit(1)`
	return strings.Join(lines, "\n") + "\n", nil
}

//go:embed native_switch.py
var nativeSwitchProgram string

func NativeCommands(readOnly bool) string {
	mode := "False"
	if readOnly {
		mode = "True"
	}
	return "read_only = " + mode + "\n" + nativeSwitchProgram
}
