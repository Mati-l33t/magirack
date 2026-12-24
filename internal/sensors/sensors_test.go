package sensors

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, "class/hwmon", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRead(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"hwmon0/name": "acpitz", "hwmon0/temp1_input": "8300",
		// Without a package sensor the hottest core counts.
		"hwmon2/name": "coretemp", "hwmon2/temp2_input": "41000", "hwmon2/temp2_label": "Core 0",
		"hwmon2/temp3_input": "47000", "hwmon2/temp3_label": "Core 1",
		"hwmon10/name": "coretemp", "hwmon10/temp1_input": "52000", "hwmon10/temp1_label": "Package id 1",
		"hwmon10/temp2_input": "55000", "hwmon10/temp2_label": "Core 0",
		"hwmon3/name": "power_meter", "hwmon3/power1_average": "201000000",
		"hwmon4/name": "nvme", "hwmon4/temp1_input": "38850", "hwmon4/device/nvme0n1/size": "1",
		"hwmon5/name": "nct6798", "hwmon5/fan1_input": "1250", "hwmon5/fan2_input": "0",
	})
	reading := Reader{Root: root}.Read()

	if want := []float64{47, 52}; !slices.Equal(reading.Processors, want) {
		t.Errorf("Processors = %v, want %v", reading.Processors, want)
	}
	if reading.Power == nil || *reading.Power != 201 {
		t.Errorf("Power = %v, want 201", reading.Power)
	}
	if reading.Disks["nvme0n1"] != 38.85 {
		t.Errorf("Disks = %v", reading.Disks)
	}
	if want := []float64{1250}; !slices.Equal(reading.Fans, want) {
		t.Errorf("Fans = %v, want %v", reading.Fans, want)
	}
}

func TestReadWithoutSensors(t *testing.T) {
	reading := Reader{Root: t.TempDir()}.Read()
	if len(reading.Processors) != 0 || len(reading.Fans) != 0 || reading.Power != nil {
		t.Errorf("reading = %+v, want nothing", reading)
	}
}
