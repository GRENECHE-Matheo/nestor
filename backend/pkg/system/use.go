package system

import (
	"errors"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"

	"kit.getarcane.app/sys/cgroup"
)

// DiskUsage reads the disk that holds path, or the main one when it cannot be read.
func DiskUsage(path string) (*disk.UsageStat, error) {
	usage, err := disk.Usage(path)
	if err == nil && usage.Total > 0 {
		return usage, nil
	}
	return disk.Usage("/")
}

// MemoryUsage returns the memory in use on this machine, and all of it.
func MemoryUsage() (used, total uint64, err error) {
	info, err := mem.VirtualMemory()
	if err != nil {
		return 0, 0, err
	}
	// gopsutil counts ZFS ARC as used memory; treat the reclaimable portion as cache, matching btop/htop.
	return info.Used - min(info.Used, cgroup.ZFSARCReclaimable()), info.Total, nil
}

// CPUTime returns how long the processors of this machine have worked, and could have worked, since it started.
func CPUTime() (busy, total time.Duration, err error) {
	times, err := cpu.Times(false)
	if err != nil {
		return 0, 0, err
	}
	if len(times) == 0 {
		return 0, 0, errors.New("no processor time available")
	}
	all := times[0]
	// The time of virtual machines is part of the user time already.
	worked := all.User + all.System + all.Nice + all.Irq + all.Softirq + all.Steal
	seconds := func(value float64) time.Duration { return time.Duration(value * float64(time.Second)) }
	return seconds(worked), seconds(worked + all.Idle + all.Iowait), nil
}
