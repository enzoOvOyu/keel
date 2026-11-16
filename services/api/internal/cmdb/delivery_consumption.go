package cmdb

// 端口身份与连接事实层独立：同一快照里已发现的端口也能作为规划连接的端点，
// 不把连接升级为实装。优先同层，单CI只选一个已捕获版本，不能读当前表补最新值。
// expected 模板不是已登记的实例端点，继续走独立的 Expected 查询。
const topologyPortIdentityCTE = `, ports AS MATERIALIZED(
 SELECT DISTINCT ON(p.ci_id) p.period_id,p.ci_id,p.owner_asset_id,p.name
 FROM members m JOIN cmdb.network_port_period p ON p.tenant_id=m.tenant_id AND p.period_id=m.ports_ref
 WHERE m.section='ports' AND p.fact_state IN('planned','observed','verified')
 ORDER BY p.ci_id,CASE WHEN p.fact_state=$3 THEN 0 WHEN p.fact_state='verified' THEN 1 ELSE 2 END,p.recorded_from DESC,p.period_id
)`

// 核验只投影已提交的 canonical 事实，不因端接完整、任务成功或型号匹配而推断。
// unverified 是没有核验结论，不是待审批、连接无效或 Planning 消费门禁。
const connectionVerificationSQL = `CASE WHEN p.fact_state='verified' THEN 'verified' ELSE 'unverified' END`
