// Package sensors reads the hardware sensors that the kernel exposes in
// /sys. They are visible inside unprivileged containers on the same machine.
package sensors

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Fans that report less are treated as not connected.
const minimumFanSpeed = 1

type Reading struct {
	// Processors holds the temperature of each processor in degrees Celsius.
	Processors []float64
	// Disks holds temperatures by device name, for example "nvme0n1".
	Disks map[string]float64
	// Fans holds speeds in revolutions per minute.
	Fans []float64
	// Power is the consumption of the machine in watts, or nil when unknown.
	Power *float64
}

// Reader reads below Root, which is "/sys" outside of tests.
type Reader struct {
	Root string
}

func (r Reader) Read() Reading {
	reading := Reading{Processors: []float64{}, Fans: []float64{}, Disks: map[string]float64{}}
	chips, _ := filepath.Glob(filepath.Join(r.Root, "class/hwmon/hwmon*"))
	slices.SortFunc(chips, func(a, b string) int { return chipNumber(a) - chipNumber(b) })

	for _, chip := range chips {
		switch text(filepath.Join(chip, "name")) {
		case "coretemp", "k10temp", "zenpower", "cpu_thermal":
			if temperature, ok := processorTemperature(chip); ok {
				reading.Processors = append(reading.Processors, temperature)
			}
		case "nvme", "drivetemp":
			if temperature, ok := number(filepath.Join(chip, "temp1_input")); ok {
				for _, disk := range blockDevices(chip) {
					reading.Disks[disk] = temperature / 1000
				}
			}
		case "power_meter":
			if microwatts, ok := number(filepath.Join(chip, "power1_average")); ok && reading.Power == nil {
				watts := microwatts / 1e6
				reading.Power = &watts
			}
		}
		fans, _ := filepath.Glob(filepath.Join(chip, "fan*_input"))
		for _, fan := range fans {
			if speed, ok := number(fan); ok && speed >= minimumFanSpeed {
				reading.Fans = append(reading.Fans, speed)
			}
		}
	}
	return reading
}

// Model returns the product name of the machine, or an empty string.
func (r Reader) Model() string {
	dmi := filepath.Join(r.Root, "class/dmi/id")
	product := text(filepath.Join(dmi, "product_name"))
	if product == "" || strings.EqualFold(product, "To Be Filled By O.E.M.") || strings.EqualFold(product, "System Product Name") {
		return text(filepath.Join(dmi, "board_name"))
	}
	return product
}

// Uptime tells how long the kernel has been running.
func Uptime() (time.Duration, error) {
	var info syscall.Sysinfo_t
	err := syscall.Sysinfo(&info)
	return time.Duration(info.Uptime) * time.Second, err
}

// processorTemperature prefers the sensor of the whole package and falls back
// to the hottest core.
func processorTemperature(chip string) (float64, bool) {
	inputs, _ := filepath.Glob(filepath.Join(chip, "temp*_input"))
	hottest, found := 0.0, false
	for _, input := range inputs {
		value, ok := number(input)
		if !ok {
			continue
		}
		label := text(strings.TrimSuffix(input, "_input") + "_label")
		if strings.HasPrefix(label, "Package id") || label == "Tdie" {
			return value / 1000, true
		}
		hottest, found = max(hottest, value/1000), true
	}
	return hottest, found
}

func blockDevices(chip string) []string {
	var names []string
	for _, pattern := range []string{"device/block/*", "device/nvme*n*"} {
		matches, _ := filepath.Glob(filepath.Join(chip, pattern))
		for _, match := range matches {
			names = append(names, filepath.Base(match))
		}
	}
	return names
}

func chipNumber(path string) int {
	value, _ := strconv.Atoi(strings.TrimPrefix(filepath.Base(path), "hwmon"))
	return value
}

func text(path string) string {
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

func number(path string) (float64, bool) {
	value, err := strconv.ParseFloat(text(path), 64)
	return value, err == nil
}
