package system

import (
	"context"
	"strconv"
	"strings"

	"kit.getarcane.app/acfs"
)

const (
	// HwmonSysfsPath is where Linux lists its hardware sensors; containers see it too.
	HwmonSysfsPath = "/sys/class/hwmon"
	// maxSensorsPerChip bounds the temp<N>_* files read on one chip.
	maxSensorsPerChip = 32
)

// cpuSensors are the sensor chips that measure the processor, best first, each with the reading
// that stands for the whole processor ("" takes the chip's first reading).
var cpuSensors = []struct{ chip, label string }{
	{"coretemp", "Package id 0"}, // Intel
	{"k10temp", "Tctl"},          // AMD
	{"zenpower", "Tdie"},         // AMD, out-of-tree driver
	{"cpu_thermal", ""},          // Raspberry Pi and other ARM boards
	{"soc_thermal", ""},
}

// CPUTemperature returns the processor temperature in °C, from the Linux hardware sensors.
// ok is false where there is no such sensor (another system, a virtual machine).
func CPUTemperature(ctx context.Context) (celsius float64, ok bool) {
	return cpuTemperatureFrom(ctx, HwmonSysfsPath)
}

func cpuTemperatureFrom(ctx context.Context, root string) (float64, bool) {
	entries, err := acfs.Host{}.List(ctx, root)
	if err != nil {
		return 0, false
	}
	// The first chip of each kind: a second socket reads about the same.
	chips := make(map[string]string, len(entries))
	for _, entry := range entries {
		dir := root + "/" + entry.Name
		name, readErr := acfs.Host{}.ReadFile(ctx, dir+"/name")
		if readErr != nil {
			continue
		}
		if chip := strings.TrimSpace(string(name)); chips[chip] == "" {
			chips[chip] = dir
		}
	}
	for _, sensor := range cpuSensors {
		if dir := chips[sensor.chip]; dir != "" {
			if celsius, found := chipTemperature(ctx, dir, sensor.label); found {
				return celsius, true
			}
		}
	}
	return 0, false
}

// chipTemperature reads the chip's sensor with that label, or its first reading when the label is
// empty or missing.
func chipTemperature(ctx context.Context, dir, label string) (float64, bool) {
	first, haveFirst := 0.0, false
	for i := 1; i <= maxSensorsPerChip; i++ {
		base := dir + "/temp" + strconv.Itoa(i)
		celsius, found := readMillidegrees(ctx, base+"_input")
		if !found {
			continue
		}
		if label == "" {
			return celsius, true
		}
		if !haveFirst {
			first, haveFirst = celsius, true
		}
		name, err := acfs.Host{}.ReadFile(ctx, base+"_label")
		if err == nil && strings.TrimSpace(string(name)) == label {
			return celsius, true
		}
	}
	return first, haveFirst
}

// readMillidegrees reads a sysfs temperature, given in thousandths of a degree Celsius.
func readMillidegrees(ctx context.Context, path string) (float64, bool) {
	data, err := acfs.Host{}.ReadFile(ctx, path)
	if err != nil {
		return 0, false
	}
	value, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return 0, false
	}
	return float64(value) / 1000, true
}

// amdTemperature reads the "edge" sensor of an AMD card, under its device directory.
func amdTemperature(ctx context.Context, devicePath string) (float64, bool) {
	entries, err := acfs.Host{}.List(ctx, devicePath+"/hwmon")
	if err != nil {
		return 0, false
	}
	for _, entry := range entries {
		if celsius, found := chipTemperature(ctx, devicePath+"/hwmon/"+entry.Name, "edge"); found {
			return celsius, true
		}
	}
	return 0, false
}
