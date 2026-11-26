-- +goose Up
ALTER TABLE cmdb.network_port_configuration_period
 ADD COLUMN switchport_mode text CHECK(switchport_mode IN('access','trunk')),
 ADD COLUMN switchport_bridge text CHECK(switchport_bridge ~ '^[A-Za-z][A-Za-z0-9_.-]{0,14}$'),
 ADD COLUMN switchport_access_vlan integer CHECK(switchport_access_vlan BETWEEN 1 AND 4094),
 ADD COLUMN switchport_native_vlan integer CHECK(switchport_native_vlan BETWEEN 1 AND 4094),
 ADD COLUMN switchport_allowed_vlans integer[]
   CHECK(1 <= ALL(switchport_allowed_vlans) AND 4094 >= ALL(switchport_allowed_vlans)),
 ADD CONSTRAINT network_switchport_observed_shape CHECK (
   (num_nonnulls(switchport_mode,switchport_bridge,switchport_access_vlan,switchport_native_vlan,switchport_allowed_vlans)=0)
   OR (switchport_bridge IS NOT NULL AND switchport_mode IS NOT NULL AND
      (switchport_mode='access' AND switchport_access_vlan IS NOT NULL AND switchport_native_vlan IS NULL AND switchport_allowed_vlans IS NULL
       OR switchport_mode='trunk' AND switchport_access_vlan IS NULL AND coalesce(cardinality(switchport_allowed_vlans),0)>0
          AND (switchport_native_vlan IS NULL OR switchport_native_vlan<>ALL(switchport_allowed_vlans))))
 );

-- +goose Down
ALTER TABLE cmdb.network_port_configuration_period
 DROP CONSTRAINT network_switchport_observed_shape,
 DROP COLUMN switchport_mode,
 DROP COLUMN switchport_bridge,
 DROP COLUMN switchport_access_vlan,
 DROP COLUMN switchport_native_vlan,
 DROP COLUMN switchport_allowed_vlans;
