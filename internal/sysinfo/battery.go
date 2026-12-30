package sysinfo

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type BatteryInfo struct {
	Percent     int
	Charging    bool
	Discharging bool
	Available   bool
}

// ReadBattery reads battery percentage and charging status from Linux /sys/class/power_supply.
func ReadBattery() BatteryInfo {
	entries, err := os.ReadDir("/sys/class/power_supply")
	if err != nil {
		return BatteryInfo{}
	}
	for _, e := range entries {
		base := filepath.Join("/sys/class/power_supply", e.Name())
		typeBytes, err := os.ReadFile(filepath.Join(base, "type"))
		if err != nil {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(string(typeBytes)), "Battery") {
			continue
		}
		capBytes, err := os.ReadFile(filepath.Join(base, "capacity"))
		if err != nil {
			continue
		}
		pct, err := strconv.Atoi(strings.TrimSpace(string(capBytes)))
		if err != nil {
			continue
		}
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		charging := false
		discharging := false
		if stBytes, err := os.ReadFile(filepath.Join(base, "status")); err == nil {
			st := strings.TrimSpace(string(stBytes))
			charging = strings.EqualFold(st, "Charging")
			discharging = strings.EqualFold(st, "Discharging")
		}
		return BatteryInfo{
			Percent:     pct,
			Charging:    charging,
			Discharging: discharging,
			Available:   true,
		}
	}
	return BatteryInfo{}
}
