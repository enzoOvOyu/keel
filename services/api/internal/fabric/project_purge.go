package fabric

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/project"
)

func (s *Service) PurgeProjectBoot(ctx context.Context, resources project.PurgeResources) error {
	for _, target := range resources.BootFiles {
		token, err := ztpToken(target.Batch, target.Asset, target.Nonce, target.SHA256)
		if err != nil {
			return err
		}
		for _, prefix := range []string{"bootstrap_", "installer_"} {
			if err := os.Remove(filepath.Join(tftpRoot(), prefix+token+".sh")); err != nil && !errors.Is(err, os.ErrNotExist) {
				return iam.Unavailable
			}
		}
	}

	if len(resources.Workspaces) == 0 || s.Kea == nil || s.Kea.URL == "" {
		return nil
	}
	owns := func(ids []uuid.UUID, raw any) bool {
		encoded, _ := raw.(string)
		value, err := uuid.Parse(encoded)
		if err != nil {
			return false
		}
		for _, id := range ids {
			if id == value {
				return true
			}
		}
		return false
	}
	conn, err := s.IAM.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err = conn.Exec(ctx, `SELECT pg_advisory_lock(7475001)`); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock(7475001)`)
	cfg, err := s.Kea.command(ctx, "config-get", nil)
	if err != nil {
		return taskError("KEA_UNAVAILABLE", err.Error())
	}
	dhcp, ok := cfg["Dhcp4"].(map[string]any)
	if !ok {
		return iam.Unavailable
	}
	subnets, _ := dhcp["subnet4"].([]any)
	keep := make([]any, 0, len(subnets))
	changed := false
	for _, item := range subnets {
		subnet, _ := item.(map[string]any)
		owner, _ := subnet["user-context"].(map[string]any)
		if owns(resources.Workspaces, owner["keel_workspace_id"]) {
			changed = true
			continue
		}
		reservations, _ := subnet["reservations"].([]any)
		var kept []any
		for _, entry := range reservations {
			reservation, _ := entry.(map[string]any)
			owner, _ := reservation["user-context"].(map[string]any)
			if !owns(resources.Batches, owner["keel_batch_id"]) {
				kept = append(kept, entry)
			}
		}
		if len(kept) != len(reservations) {
			subnet["reservations"] = kept
			changed = true
		}
		keep = append(keep, item)
	}
	if !changed {
		return nil
	}
	dhcp["subnet4"] = keep
	args := map[string]any{"Dhcp4": dhcp}
	for _, command := range []string{"config-test", "config-set", "config-write"} {
		if _, err := s.Kea.command(ctx, command, argsForKea(command, args)); err != nil {
			return taskError("KEA_PUBLICATION_FAILED", err.Error())
		}
	}
	return nil
}
