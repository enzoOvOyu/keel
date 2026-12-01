package provision

import (
	"fmt"
	"regexp"

	"time"

	h "keel/services/api/internal/platform/httpapi"
)

var (
	alignmentPackage = regexp.MustCompile("^[a-z0-9][a-z0-9+.-]{1,99}$")
	alignmentVersion = regexp.MustCompile("^[0-9][A-Za-z0-9.+:~_-]{0,119}$")
)

func ValidateAlignment(settings []h.ProvisionAlignmentSetting) error {
	if len(settings) == 0 || len(settings) > 12 {
		return fmt.Errorf("select 1–12 configuration items")
	}
	seen := map[string]bool{}
	for _, item := range settings {
		key := string(item.Kind) + "/" + item.Name
		valid := false
		switch item.Kind {
		case "timezone":
			_, err := time.LoadLocation(item.Value)
			valid = item.Name == "" && item.Value != "" && item.Value != "Local" && err == nil
		case "service_state":
			valid = alignmentPackage.MatchString(item.Name) && (item.Value == "active" || item.Value == "inactive")
		case "driver_package", "software_package":
			key = "package/" + item.Name
			valid = alignmentPackage.MatchString(item.Name) && alignmentVersion.MatchString(item.Value)
		}
		if !valid || seen[key] {
			return fmt.Errorf("invalid or duplicate configuration item %s", key)
		}
		seen[key] = true
	}
	return nil
}
