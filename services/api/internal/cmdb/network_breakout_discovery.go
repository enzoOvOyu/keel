package cmdb

import (
	"context"
	"fmt"
	"regexp"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var cumulusChannelName = regexp.MustCompile(`^swp([1-9][0-9]*)s([0-9]+)$`)

type plannedBreakout struct {
	id                         uuid.UUID
	name, cage, template, mode string
	channels                   int
}

// Cumulus numbers the observed breakout interfaces from zero. Kickoff names
// the channels from one within the published cage and mode. A complete set of
// child interfaces confirms the split width independently of link speed/state.
func matchCumulusBreakouts(endpoints []NetworkDiscoveredEndpoint, planned []plannedBreakout) map[string]uuid.UUID {
	byCage := map[string]map[string]bool{}
	for _, endpoint := range endpoints {
		if endpoint.PhysicalPort == nil || endpoint.PhysicalPort.PortKind != "ethernet" {
			continue
		}
		name := endpoint.PhysicalPort.Name
		parts := cumulusChannelName.FindStringSubmatch(name)
		if parts == nil {
			continue
		}
		if byCage[parts[1]] == nil {
			byCage[parts[1]] = map[string]bool{}
		}
		byCage[parts[1]][name] = true
	}
	matches := map[string]uuid.UUID{}
	for _, port := range planned {
		observed := byCage[port.cage]
		if len(observed) != port.channels || port.channels < 2 {
			continue
		}
		complete := true
		for lane := 0; lane < port.channels; lane++ {
			if !observed["swp"+port.cage+"s"+strconv.Itoa(lane)] {
				complete = false
				break
			}
		}
		if !complete {
			continue
		}
		for lane := 0; lane < port.channels; lane++ {
			if port.name != fmt.Sprintf("%s[%s:%d]", port.template, port.mode, lane+1) {
				continue
			}
			name := "swp" + port.cage + "s" + strconv.Itoa(lane)
			if existing, ok := matches[name]; ok && existing != port.id {
				matches[name] = uuid.Nil
			} else {
				matches[name] = port.id
			}
		}
	}
	return matches
}

func plannedCumulusBreakouts(ctx context.Context, tx pgx.Tx, tenant, asset uuid.UUID, endpoints []NetworkDiscoveredEndpoint) (map[string]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT p.ci_id,p.name,split_part(t.template_path,'/',2),t.name,m.mode_name,m.child_count
 FROM cmdb.model_binding_period b
 JOIN cmdb.model_revision r ON r.model_revision_id=b.model_revision_id
 JOIN cmdb.product_model pm ON pm.model_id=r.model_id AND pm.model_type='switch'
 JOIN cmdb.infrastructure_profile i ON i.model_revision_id=r.model_revision_id AND i.switch_asic LIKE 'NVIDIA Spectrum%'
 JOIN cmdb.port_template t ON t.model_revision_id=b.model_revision_id AND t.component_template_ref IS NULL AND t.template_path ~ '^ports/[1-9][0-9]*$'
 JOIN cmdb.port_breakout_mode m ON m.model_revision_id=t.model_revision_id AND m.template_path=t.template_path
 JOIN cmdb.network_port_period p ON p.tenant_id=b.tenant_id AND p.owner_asset_id=b.asset_id AND p.component_id IS NULL
   AND split_part(p.name,'[',1)=t.name AND split_part(split_part(p.name,'[',2),':',1)=m.mode_name
 WHERE b.tenant_id=$1 AND b.asset_id=$2 AND b.recorded_to IS NULL AND b.valid_to IS NULL
   AND p.fact_state='planned' AND p.port_kind='ethernet' AND p.recorded_to IS NULL AND p.valid_to IS NULL`, tenant, asset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var planned []plannedBreakout
	for rows.Next() {
		var port plannedBreakout
		if err := rows.Scan(&port.id, &port.name, &port.cage, &port.template, &port.mode, &port.channels); err != nil {
			return nil, err
		}
		planned = append(planned, port)
	}
	return matchCumulusBreakouts(endpoints, planned), rows.Err()
}
