package redfish

import (
	"encoding/json"
	"reflect"
)

type biosDependency struct {
	Type, DependencyFor string
	Dependency          struct {
		MapToAttribute, MapToProperty string
		MapToValue                    any
		MapFrom                       []struct {
			MapFromAttribute, MapFromProperty, MapFromCondition string
			MapFromValue                                        any
		}
	}
}

// ValidateBIOS validates the requested attributes against this observed BIOS
// registry. Only the discovered mapping forms the adapter can evaluate are
// writable. Provision can use the same check before freezing an approval.
func ValidateBIOS(bios *BIOS, desired map[string]any) error {
	if bios == nil || bios.SettingsURI == "" || len(bios.Attributes) == 0 {
		return problem(0, "REDFISH_UNSUPPORTED")
	}
	if len(desired) == 0 || len(desired) > 128 {
		return problem(0, "REDFISH_INPUT")
	}
	for name, value := range desired {
		rule, ok := bios.Attributes[name]
		if !ok || !validBIOSValue(rule, value) {
			return problem(0, "REDFISH_INPUT")
		}
	}
	for _, raw := range bios.Dependencies {
		var rule biosDependency
		if json.Unmarshal(raw, &rule) != nil || rule.Dependency.MapToAttribute == "" {
			return problem(0, "REDFISH_BIOS_DEPENDENCY_UNKNOWN")
		}
		target := rule.Dependency.MapToAttribute
		_, affectsChange := desired[target]
		_, triggers := desired[rule.DependencyFor]
		if !affectsChange && !triggers {
			continue
		}
		if rule.Type != "Map" || len(rule.Dependency.MapFrom) != 1 {
			return problem(0, "REDFISH_BIOS_DEPENDENCY_UNKNOWN")
		}
		source := rule.Dependency.MapFrom[0]
		if source.MapFromProperty != "CurrentValue" || (source.MapFromCondition != "EQU" && source.MapFromCondition != "NEQ") {
			return problem(0, "REDFISH_BIOS_DEPENDENCY_UNKNOWN")
		}
		value, ok := desired[source.MapFromAttribute]
		if !ok {
			value, ok = bios.Pending[source.MapFromAttribute]
		}
		if !ok {
			value, ok = bios.Current[source.MapFromAttribute]
		}
		if !ok || value == nil || source.MapFromValue == nil {
			return problem(0, "REDFISH_BIOS_DEPENDENCY_UNKNOWN")
		}
		equal := reflect.DeepEqual(value, source.MapFromValue)
		if equal != (source.MapFromCondition == "EQU") {
			continue
		}
		switch rule.Dependency.MapToProperty {
		case "ReadOnly", "GrayOut", "Hidden", "Immutable", "WriteOnly":
			denied, ok := rule.Dependency.MapToValue.(bool)
			if !ok {
				return problem(0, "REDFISH_BIOS_DEPENDENCY_UNKNOWN")
			}
			if denied && affectsChange {
				return problem(0, "REDFISH_BIOS_DEPENDENCY_CONFLICT")
			}
		default:
			return problem(0, "REDFISH_BIOS_DEPENDENCY_UNKNOWN")
		}
	}
	return nil
}
