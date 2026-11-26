package cmdb

// Resolved only for the paged connection members. Names and interface purposes
// are taken from the same captured revision as the link, including its layer.
func capturedConnectionEnd(side string) string {
	owner := "p.owner_asset_" + side + "_id"
	endpoint := "c.endpoint_" + side + "_id"
	physicalPort := "c.physical_port_" + side + "_id"
	return `jsonb_strip_nulls(jsonb_build_object(
		'asset_` + side + `_name',(SELECT av.display_name FROM cmdb.revision_member a
		  JOIN cmdb.asset_version av ON av.tenant_id=a.tenant_id AND av.ci_id=a.assets_ref AND av.revision=a.version_number
		  WHERE a.tenant_id=rm.tenant_id AND a.revision_id=rm.revision_id AND a.section='assets' AND a.object_id=` + owner + ` LIMIT 1),
		'endpoint_` + side + `_name',(SELECT coalesce(port.name,iface.name) FROM cmdb.revision_member e
		  LEFT JOIN cmdb.network_port_period port ON port.tenant_id=e.tenant_id AND port.period_id=e.ports_ref
		  LEFT JOIN cmdb.network_interface_period iface ON iface.tenant_id=e.tenant_id AND iface.period_id=e.interfaces_ref
		  WHERE e.tenant_id=rm.tenant_id AND e.revision_id=rm.revision_id AND e.section IN ('ports','interfaces')
		    AND e.object_id=` + endpoint + ` ORDER BY (coalesce(port.fact_state,iface.fact_state)=p.fact_state) DESC,e.version_ref LIMIT 1),
		'endpoint_` + side + `_purposes',coalesce((SELECT jsonb_agg(DISTINCT purpose ORDER BY purpose) FROM (
		    SELECT CASE WHEN i.interface_kind='bmc' THEN 'bmc' ELSE i.network_purpose END AS purpose
		    FROM cmdb.revision_member e JOIN cmdb.network_interface_period i ON i.tenant_id=e.tenant_id AND i.period_id=e.interfaces_ref
		    WHERE e.tenant_id=rm.tenant_id AND e.revision_id=rm.revision_id AND e.section='interfaces'
		      AND i.owner_asset_id=` + owner + ` AND i.fact_state=p.fact_state
		      AND (i.ci_id=` + endpoint + ` OR i.port_id IN (` + endpoint + `,` + physicalPort + `))
		  ) as captured_purpose), '[]'::jsonb)))`
}

func namedConnectionsBody() string {
	return revisionEngineeringQueries["connections"].body + "||" + capturedConnectionEnd("a") + "||" + capturedConnectionEnd("b")
}
