package skill

// The published BOM scope and the detailed topology coverage are deliberately
// separate. A larger BOM table does not define how its cables are wired.
type PlanningArchitectureScale struct {
	DetailedNodes  int    `json:"detailed_topology_nodes"`
	PublishedNodes int    `json:"published_nodes"`
	ReviewFromSU   int    `json:"vendor_review_from_su,omitempty"`
	Source         string `json:"source"`
	Notes          string `json:"notes,omitempty"`
}

var architectureScales = map[string]PlanningArchitectureScale{
	"dgx-gb300-xdr": {128, 128, 0, "https://docs.nvidia.com/pdf/dgx-spod-gb300-ra.pdf",
		"Eight DGX GB300 racks per SU. Four 800G native rails per compute tray, two Leaf switches per rail per SU. Table 3 sizes the spine tier for 2 through 16 SUs."},
	"dgx-b300-xdr": {576, 1296, 4,
		"https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300-xdr/latest/dgx-superpod-architecture.html",
		"72 DGX B300 systems per SU. Eight native 800G XDR rails per server, Q3400-RA data ports and dedicated FNM connectivity for UFM."},
	"dgx-b300-spectrum": {512, 1024, 4,
		"https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/dgx-superpod-architecture.html",
		"64 nodes per SU. The 512-node twin-planar wiring figure and 1024-node BOM table have different coverage. Count 2 × 400G per GPU on separate planes; do not convert BOM cable counts to endpoint channels."},
	"dgx-b200-superpod-ib": {127, 2048, 4,
		"https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-b200/latest/dgx-superpod-architecture.html",
		"BOM shows two tiers at 8 SUs and Core at 16/32/64 SUs. The detailed fabric chapter stops at 127 nodes and reserves UFM connectivity. Do not extrapolate the two-tier wiring."},
	"dgx-h100-superpod-ib": {127, 2048, 4,
		"https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-h100/latest/dgx-superpod-architecture.html",
		"32-node engineering SU; published populated counts leave room for UFM. No GB200-style core layout is implied."},
	"dgx-h200-superpod-ib": {127, 2048, 4,
		"https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-h200/latest/dgx-superpod-architecture.html",
		"32-node engineering SU; published populated counts leave room for UFM."},
	"gb200-nvl72": {128, 128, 0,
		"https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-gb200/latest/network-fabrics.html",
		"Node here means rack: eight racks per SU, 16 SUs / 9216 GPUs in the documented SLG design; four rails and six core groups."},
	"gb300-nvl72": {8, 8, 0,
		"https://docs.nvidia.com/enterprise-reference-architectures/white-paper/latest/design-tenets.html",
		"Enterprise Spectrum-X reference covers eight racks. The separate 128-rack DGX GB300 SuperPOD uses eight racks per SU and Quantum-X800 InfiniBand; not an extension of this Ethernet recipe."},
	"hgx-b300": {128, 128, 0,
		"https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory/latest/overview.html",
		"Four nodes per Enterprise SU; no DGX B300 SuperPOD wiring assumptions."},
	"hgx-h100-h200-b200": {128, 128, 0,
		"https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory-h100-h200-b200/latest/overview.html",
		"Four nodes per Enterprise SU; do not substitute a DGX InfiniBand reference."},
}

func ArchitectureScale(reference string) (PlanningArchitectureScale, bool) {
	scale, ok := architectureScales[reference]
	return scale, ok
}
