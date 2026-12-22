package hosting

import (
	"fmt"
	"math/bits"

	"getarcane.dev/arcane/v3/internal/common"
)

type (
	// placementContainer is one container of an app, with the limits Docker holds it to and what it uses now.
	placementContainer struct {
		id      string
		service string
		// Zero means no limit.
		limits hostingShare
		// The memory it uses now; zero when it is stopped.
		used    int64
		running bool
	}
)

const (
	shareCPUStep       = nanoCPUsPerCPU / 100
	shareMemoryMinimum = 16 * bytesPerMiB
	// Apps joining a space weigh the same, so they share it equally until someone sets their parts.
	defaultAppWeight = 1000
)

// activeContainers are the containers an app's part is for: the running ones, since a helper that did its job and
// stopped needs nothing, or all of them when the app is stopped.
func activeContainers(containers []placementContainer) []placementContainer {
	running := make([]placementContainer, 0, len(containers))
	for _, container := range containers {
		if container.running {
			running = append(running, container)
		}
	}
	if len(running) == 0 {
		return containers
	}
	return running
}

// levelServices makes the copies of a service count alike, since its Compose file holds one limit for all of them.
func levelServices(containers []placementContainer) {
	used := make(map[string]int64, len(containers))
	for _, container := range containers {
		used[container.service] = max(used[container.service], container.used)
	}
	for index := range containers {
		if containers[index].running {
			containers[index].used = used[containers[index].service]
		}
	}
}

// memoryFloor is the least memory a container can be held to. Docker stops one that needs more than its limit, so it
// keeps what it uses now and a tenth more, or its present limit if that is lower.
func (c placementContainer) memoryFloor() int64 {
	needed := c.used + c.used/10
	if c.limits.memory > 0 {
		needed = min(needed, c.limits.memory)
	}
	return max(shareMemoryMinimum, roundUp(needed, bytesPerMiB))
}

// appFloor is the least an app can be given, for all its containers.
func appFloor(containers []placementContainer) hostingShare {
	active := activeContainers(containers)
	if len(active) == 0 {
		return hostingShare{cpu: shareCPUStep, memory: shareMemoryMinimum}
	}
	floor := hostingShare{cpu: int64(len(active)) * shareCPUStep, memory: 0}
	for _, container := range active {
		floor.memory += container.memoryFloor()
	}
	return floor
}

// splitShare gives each app of a space its part, following the apps' weights but never under what an app needs now.
// Its CPU follows its memory, so an app has one part of the space, not two.
func splitShare(share hostingShare, members []Membership, apps map[string]placementApp) ([]hostingShare, error) {
	var needed hostingShare
	cpuFloors, memoryFloors, weights := make([]int64, len(members)), make([]int64, len(members)), make([]int64, len(members))
	for index, member := range members {
		floor := appFloor(apps[member.ProjectID].containers)
		cpuFloors[index], memoryFloors[index], weights[index] = floor.cpu, floor.memory, member.Weight
		needed.cpu += floor.cpu
		needed.memory += floor.memory
	}
	if needed.cpu > share.cpu || needed.memory > share.memory {
		return nil, common.Classify(common.ErrConflict, fmt.Errorf("the apps of this space need at least %.2f CPU and %d MiB now: give the space a bigger share",
			float64(needed.cpu)/float64(nanoCPUsPerCPU), needed.memory/bytesPerMiB))
	}
	memories := spread(share.memory, bytesPerMiB, memoryFloors, weights)
	cpus := spread(share.cpu, shareCPUStep, cpuFloors, memories)
	parts := make([]hostingShare, len(members))
	for index := range members {
		parts[index] = hostingShare{cpu: cpus[index], memory: memories[index]}
	}
	return parts, nil
}

// splitPart shares an app's part between its containers: half equally and half by the memory they use, never under
// what one needs now. The part must cover the app's floor.
func splitPart(part hostingShare, containers []placementContainer) []hostingShare {
	var used int64
	for _, container := range containers {
		used += container.used
	}
	cpuFloors, memoryFloors, weights := make([]int64, len(containers)), make([]int64, len(containers)), make([]int64, len(containers))
	for index, container := range containers {
		cpuFloors[index], memoryFloors[index] = shareCPUStep, container.memoryFloor()
		weights[index] = max(1, used+int64(len(containers))*container.used)
	}
	memories := spread(part.memory, bytesPerMiB, memoryFloors, weights)
	cpus := spread(part.cpu, shareCPUStep, cpuFloors, weights)
	limits := make([]hostingShare, len(containers))
	for index := range containers {
		limits[index] = hostingShare{cpu: cpus[index], memory: memories[index]}
	}
	return limits
}

// spread divides total in proportion to positive weights, rounded down to whole steps. Whoever would get less than
// their floor gets their floor, and the others divide what is left. The floors must be whole steps that fit in total.
func spread(total, step int64, floors, weights []int64) []int64 {
	parts := make([]int64, len(weights))
	atFloor := make([]bool, len(weights))
	for {
		left, weight := total, int64(0)
		for index := range weights {
			if atFloor[index] {
				left -= floors[index]
			} else {
				weight += weights[index]
			}
		}
		settled := true
		for index := range weights {
			if atFloor[index] {
				continue
			}
			high, low := bits.Mul64(uint64(left), uint64(weights[index]))
			quotient, _ := bits.Div64(high, low, uint64(weight))
			parts[index] = int64(quotient) / step * step
			if parts[index] < floors[index] {
				parts[index], atFloor[index], settled = floors[index], true, false
			}
		}
		if settled {
			return parts
		}
	}
}

// holdsShare reports whether Docker keeps an app's containers within its share, which a stopped app always is, and
// whether they get all of it but what rounding leaves.
func holdsShare(containers []placementContainer, share hostingShare) (held, full bool) {
	active := activeContainers(containers)
	if len(active) == 0 {
		return false, false
	}
	stopped := !active[0].running
	var total hostingShare
	for _, container := range active {
		if container.limits.cpu == 0 || container.limits.memory == 0 {
			return stopped, false
		}
		total.cpu += container.limits.cpu
		total.memory += container.limits.memory
	}
	count := int64(len(active))
	within := total.memory <= share.memory && total.cpu <= share.cpu+count*shareCPUTolerance
	full = within && total.memory > share.memory-count*bytesPerMiB && total.cpu > share.cpu-count*shareCPUStep
	return within || stopped, full
}

func roundUp(value, step int64) int64 {
	return (value + step - 1) / step * step
}
