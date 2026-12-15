package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Report remaining full capacity relative to design capacity. The two
// numbers must come from the same battery and use the same physical unit.
func batteryHealthFromSupply(root string) int {
	supplies, err := os.ReadDir(root)
	if err != nil {
		return -1
	}
	estimate := -1
	for _, supply := range supplies {
		dir := filepath.Join(root, supply.Name())
		if supplyValue(dir, "type") != "Battery" || supplyValue(dir, "scope") == "Device" || supplyValue(dir, "present") == "0" {
			continue
		}
		for _, unit := range []string{"charge", "energy"} {
			full, fullErr := strconv.ParseUint(supplyValue(dir, unit+"_full"), 10, 32)
			design, designErr := strconv.ParseUint(supplyValue(dir, unit+"_full_design"), 10, 32)
			if fullErr != nil || designErr != nil || full == 0 || design == 0 || full > design+design/5 {
				continue
			}
			percent := min(100, int((full*100+design/2)/design))
			if percent == 0 {
				continue
			}
			if estimate >= 0 {
				return -1
			}
			estimate = percent
			break
		}
	}
	return estimate
}

func supplyValue(dir, property string) string {
	value, err := os.ReadFile(filepath.Join(dir, property))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(value))
}
