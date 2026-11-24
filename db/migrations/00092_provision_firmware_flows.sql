-- +goose Up
CREATE TABLE flows.firmware_dispatch (
 dispatch_id uuid PRIMARY KEY,
 operation_id uuid NOT NULL REFERENCES provision.hardware_operation(operation_id) ON DELETE CASCADE,
 tenant_id uuid NOT NULL REFERENCES iam.tenant,
 project_id uuid NOT NULL REFERENCES project.project ON DELETE CASCADE,
 deployment_id uuid REFERENCES project.deployment,
 initiated_by uuid NOT NULL REFERENCES iam.app_user,
 phase text NOT NULL CHECK (phase IN ('execute','reconcile')),
 namespace text NOT NULL,
 flow_id text NOT NULL,
 flow_revision integer NOT NULL CHECK (flow_revision > 0),
 dispatch_state text NOT NULL DEFAULT 'unknown' CHECK (dispatch_state IN ('unknown','dispatched','rejected')),
 native_state text,
 native_execution_id text UNIQUE,
 initial_at timestamptz,
 business_state text,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX firmware_single_execute ON flows.firmware_dispatch(operation_id) WHERE phase='execute';
CREATE INDEX firmware_dispatch_history ON flows.firmware_dispatch(project_id,operation_id,created_at DESC,dispatch_id);

-- +goose Down
DROP TABLE flows.firmware_dispatch;
