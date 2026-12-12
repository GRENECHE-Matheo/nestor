package system

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func writeSensor(t *testing.T, root, hwmon string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(root, hwmon)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content+"\n"), 0o644))
	}
}

func TestCPUTemperatureIntelPackage(t *testing.T) {
	root := t.TempDir()
	writeSensor(t, root, "hwmon0", map[string]string{"name": "acpitz", "temp1_input": "27800"})
	writeSensor(t, root, "hwmon5", map[string]string{
		"name":        "coretemp",
		"temp1_input": "48000", "temp1_label": "Core 0",
		"temp2_input": "51500", "temp2_label": "Package id 0",
	})

	celsius, ok := cpuTemperatureFrom(t.Context(), filepath.ToSlash(root))
	require.True(t, ok)
	require.InDelta(t, 51.5, celsius, 0.001)
}

func TestCPUTemperatureFirstReadingWithoutLabel(t *testing.T) {
	root := t.TempDir()
	writeSensor(t, root, "hwmon0", map[string]string{"name": "cpu_thermal", "temp1_input": "43312"})

	celsius, ok := cpuTemperatureFrom(t.Context(), filepath.ToSlash(root))
	require.True(t, ok)
	require.InDelta(t, 43.312, celsius, 0.001)
}

func TestCPUTemperatureMissingLabelFallsBack(t *testing.T) {
	root := t.TempDir()
	writeSensor(t, root, "hwmon1", map[string]string{"name": "k10temp", "temp3_input": "61000", "temp3_label": "Tccd1"})

	celsius, ok := cpuTemperatureFrom(t.Context(), filepath.ToSlash(root))
	require.True(t, ok)
	require.InDelta(t, 61.0, celsius, 0.001)
}

func TestCPUTemperatureNoSensor(t *testing.T) {
	root := t.TempDir()
	writeSensor(t, root, "hwmon0", map[string]string{"name": "acpitz", "temp1_input": "27800"})

	_, ok := cpuTemperatureFrom(t.Context(), filepath.ToSlash(root))
	require.False(t, ok)

	_, ok = cpuTemperatureFrom(t.Context(), filepath.ToSlash(filepath.Join(root, "absent")))
	require.False(t, ok)
}
