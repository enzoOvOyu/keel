package planning

import (
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// 热路径直接使用生成类型，避免每个端口/端接反复JSON编解码。
func portItem(key, device, technology, plane string, port cm.CmdbPortTemplate) *c.KickoffInteractiveItem {
	out := &c.KickoffInteractiveItem{ItemKey: key, EntityType: "port"}
	out.Attributes.DisplayName = ptr(device)
	out.Attributes.PortName = ptr(port.Name)
	out.Attributes.PortKind = ptr(technology)
	out.Attributes.NetworkPurpose = ptr(plane)
	if port.SupportedSpeedBps != nil {
		out.Attributes.SupportedSpeedBps = &port.SupportedSpeedBps
	}
	metadata := portPlanningMetadata(port)
	out.Attributes.Engineering = &metadata
	return out
}
func connectionItem(key string, e pair, engineering map[string]string) *c.KickoffInteractiveItem {
	out := &c.KickoffInteractiveItem{ItemKey: key, EntityType: "physical_connection"}
	out.Attributes.EndpointADevice = ptr(e.a)
	out.Attributes.EndpointAPort = ptr(e.pa)
	out.Attributes.EndpointBDevice = ptr(e.b)
	out.Attributes.EndpointBPort = ptr(e.pb)
	out.Attributes.Engineering = &engineering
	return out
}
