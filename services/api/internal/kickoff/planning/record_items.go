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

// 独立的规划网络接口绑定规划Port，不编造OS接口名、MAC或实施配置。
func plannedInterface(key, device, technology, purpose string, port cm.CmdbPortTemplate) *c.KickoffInteractiveItem {
	out := &c.KickoffInteractiveItem{ItemKey: key, EntityType: "interface"}
	out.Attributes.DisplayName = ptr(device)
	out.Attributes.InterfaceName = ptr("planned:" + purpose + ":" + port.Name)
	out.Attributes.InterfaceKind = ptr(technology)
	out.Attributes.NetworkPurpose = ptr(purpose)
	out.Attributes.PortName = ptr(port.Name)
	out.Attributes.PortKind = ptr(technology)
	out.Attributes.SupportedSpeedBps = &port.SupportedSpeedBps
	return out
}
