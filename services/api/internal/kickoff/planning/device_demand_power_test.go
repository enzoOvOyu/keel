package planning

import (
	c "keel/services/api/internal/kickoffclient"
	"strings"
	"testing"
)

func TestDeviceDemandPower(t *testing.T) {
	t.Run("reserve reveals shortage", func(t *testing.T) {
		in, models := fixture(5, 1)
		checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
		if !strings.Contains(checks, "30.0% reserve have 63 kW; known demand is 75 kW, at least 12 kW short") {
			t.Fatal(checks)
		}
	})
	t.Run("total cannot cover a single device across multiple racks", func(t *testing.T) {
		in, models := fixture(1, 2)
		for i := range in.Resources {
			in.Resources[i].AvailablePowerW = ptr(float32(14000))
		}
		checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
		if !strings.Contains(checks, "Cabinet power is insufficient for GPU") || strings.Contains(checks, "Aggregate capacity is sufficient") {
			t.Fatal(checks)
		}
	})
	t.Run("unknown supplies do not prove a shortage", func(t *testing.T) {
		in, models := fixture(5, 2)
		in.Resources[0].AvailablePowerW = nil
		checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
		if !strings.Contains(checks, "Power check incomplete") || strings.Contains(checks, "Power shortfall") {
			t.Fatal(checks)
		}
	})
	t.Run("unknown loads do not clear the check", func(t *testing.T) {
		in, models := fixture(5, 2)
		in.DeviceGroups[0].ModelRevisionId = nil
		checks := strings.Join(CheckDeviceDemand(in, models, "en"), "\n")
		if !strings.Contains(checks, "5 devices lack model power") || strings.Contains(checks, "Aggregate capacity is sufficient") {
			t.Fatal(checks)
		}
	})
}

func TestPlanningKeepsPowerWarningsPerModel(t *testing.T) {
	input := []c.KickoffPlanningIssue{
		issue("power", "POWER_UNKNOWN", "SN5610", "Maximum power missing", 26),
		issue("power", "POWER_UNKNOWN", "SN5610", "Maximum power missing", 10),
		issue("power", "POWER_UNKNOWN", "SN2201", "Maximum power missing", 3),
	}
	got := groupIssues(input)
	if len(got) != 2 || got[0].Subject != "SN5610" || got[0].Count != 36 || got[1].Subject != "SN2201" || got[1].Count != 3 {
		t.Fatalf("unexpected power warnings: %+v", got)
	}
}
