-- +goose Up
CREATE TABLE cmdb.topology_working_revision (
    tenant_id uuid NOT NULL,
    revision_id uuid NOT NULL,
    planning_revision_id uuid NOT NULL,
    checkpoint text NOT NULL,
    network_assets integer NOT NULL CHECK(network_assets>=0),
    installed_assets integer NOT NULL CHECK(installed_assets>=0),
    PRIMARY KEY(tenant_id, revision_id),
    UNIQUE(tenant_id, planning_revision_id, checkpoint),
    FOREIGN KEY(tenant_id, revision_id) REFERENCES cmdb.revision(tenant_id, revision_id) ON DELETE CASCADE,
    FOREIGN KEY(tenant_id, planning_revision_id) REFERENCES cmdb.revision(tenant_id, revision_id) ON DELETE CASCADE
);
CREATE INDEX topology_working_producer_scope ON cmdb.observation_producer(tenant_id,project_id,deployment_id,source_system,producer_id)
    WHERE source_system IN ('fabric','provision');

-- +goose Down
DROP INDEX cmdb.topology_working_producer_scope;
DROP TABLE cmdb.topology_working_revision;
