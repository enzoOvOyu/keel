package fabric

import (
	"reflect"
	"testing"
)

func TestReviewedCommandsPreserveExactArguments(t *testing.T) {
	got, e := parseReviewedCommands("# user-reviewed\nnv set system hostname 'gpu leaf 01'\nnv set system message '$(this stays literal)'\nnv config apply --assume-yes\n")
	want := [][]string{{"nv", "set", "system", "hostname", "gpu leaf 01"}, {"nv", "set", "system", "message", "$(this stays literal)"}, {"nv", "config", "apply", "--assume-yes"}}
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("literal argv were changed: %#v %v", got, e)
	}
	withoutApply, e := parseReviewedCommands("nv set system hostname leaf01")
	if e != nil || len(withoutApply) != 1 {
		t.Fatal("must not append an implicit apply", withoutApply, e)
	}
	for _, script := range []string{"rm /tmp/file", "nv reboot", "nv set system hostname 'unterminated"} {
		if _, e := parseReviewedCommands(script); e == nil {
			t.Fatalf("unsupported command accepted: %s", script)
		}
	}
}
