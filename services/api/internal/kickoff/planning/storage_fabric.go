package planning

import cm "keel/services/api/internal/cmdbclient"

// 从所选设备预留交换侧互联端口。先接通可连接的交换机，再尝试闭合环路。
// 保留一个空闲端口用于接入，实际可达性和带宽由最终端接核算。
func connectStorageFabric(leaves []device, ports map[string][]cm.CmdbPortTemplate, used map[string]bool,
	match func(cm.CmdbPortTemplate, cm.CmdbPortTemplate) int,
	connect func(device, device, cm.CmdbPortTemplate, cm.CmdbPortTemplate, int),
) {
	if len(leaves) < 2 {
		return
	}
	free := make(map[string][]cm.CmdbPortTemplate, len(leaves))
	for _, sw := range leaves {
		for _, port := range ports[sw.key] {
			if !used[sw.key+"/"+port.Name] {
				free[sw.key] = append(free[sw.key], port)
			}
		}
	}
	remaining := make(map[string]int, len(leaves))
	for _, sw := range leaves {
		remaining[sw.key] = len(free[sw.key])
	}
	join := func(a, b device) bool {
		if remaining[a.key] < 2 || remaining[b.key] < 2 {
			return false
		}
		var ap, bp cm.CmdbPortTemplate
		rate := 0
		for _, pa := range free[a.key] {
			if used[a.key+"/"+pa.Name] {
				continue
			}
			for _, pb := range free[b.key] {
				if used[b.key+"/"+pb.Name] {
					continue
				}
				if n := match(pa, pb); n > rate {
					ap, bp, rate = pa, pb, n
				}
			}
		}
		if rate == 0 {
			return false
		}
		connect(a, b, ap, bp, rate)
		remaining[a.key]--
		remaining[b.key]--
		return true
	}
	// 邻接优先。异构交换机没有兼容端口时，尝试本组其他已接入交换机。
	linked := 0
	for i := 1; i < len(leaves); i++ {
		for j := i - 1; j >= 0; j-- {
			if join(leaves[j], leaves[i]) {
				linked++
				break
			}
		}
	}
	if linked == len(leaves)-1 && len(leaves) > 2 {
		join(leaves[len(leaves)-1], leaves[0])
	}
}

func storageReachableSwitches(fabric fabricCapacity, destinations map[string]int64) map[string]bool {
	reachable := make(map[string]bool, len(fabric)+len(destinations))
	queue := make([]string, 0, len(destinations))
	for destination := range destinations {
		reachable[destination] = true
		queue = append(queue, destination)
	}
	for i := 0; i < len(queue); i++ {
		for peer := range fabric[queue[i]] {
			if !reachable[peer] {
				reachable[peer] = true
				queue = append(queue, peer)
			}
		}
	}
	return reachable
}
