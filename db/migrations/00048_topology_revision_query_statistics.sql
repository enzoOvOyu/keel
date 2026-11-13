-- +goose Up
-- Revision/section are correlated. Underestimating a captured scope as one row
-- turns indexed set joins into millions of nested-loop comparisons.
CREATE STATISTICS cmdb.revision_member_scope_distribution (mcv, dependencies)
 ON tenant_id, revision_id, section FROM cmdb.revision_member;
ALTER STATISTICS cmdb.revision_member_scope_distribution SET STATISTICS 1000;
ANALYZE cmdb.revision_member;

-- +goose Down
DROP STATISTICS cmdb.revision_member_scope_distribution;
