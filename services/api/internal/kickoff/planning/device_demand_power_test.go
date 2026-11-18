package planning

import (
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
