package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSupply(t *testing.T, root, name string, fields map[string]string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for property, value := range fields {
		if err := os.WriteFile(filepath.Join(dir, property), []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSaudeDaBateriaUsaSomenteCapacidadesComparaveis(t *testing.T) {
	for _, tt := range []struct {
		name   string
		fields map[string]string
		want   int
	}{
		{"carga máxima", map[string]string{"charge_full": "830000", "charge_full_design": "1000000", "capacity": "24"}, 83},
		{"energia máxima", map[string]string{"energy_full": "3060000", "energy_full_design": "3700000"}, 83},
		{"só carga atual", map[string]string{"capacity": "83", "charge_now": "830000", "charge_full_design": "1000000"}, -1},
		{"unidades diferentes", map[string]string{"energy_full": "830000", "charge_full_design": "1000000"}, -1},
		{"nominal ausente", map[string]string{"charge_full": "830000"}, -1},
		{"valor que arredonda para zero", map[string]string{"charge_full": "1000", "charge_full_design": "1000000"}, -1},
		{"energia válida após carga inválida", map[string]string{"charge_full": "1000", "charge_full_design": "1000000", "energy_full": "3060000", "energy_full_design": "3700000"}, 83},
		{"acessório externo", map[string]string{"scope": "Device", "charge_full": "830000", "charge_full_design": "1000000"}, -1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			tt.fields["type"] = "Battery"
			writeSupply(t, root, "bat", tt.fields)
			if got := batteryHealthFromSupply(root); got != tt.want {
				t.Fatalf("saúde = %d, esperava %d", got, tt.want)
			}
		})
	}
	root := t.TempDir()
	fields := map[string]string{"type": "Battery", "charge_full": "800000", "charge_full_design": "1000000"}
	writeSupply(t, root, "bat0", fields)
	writeSupply(t, root, "bat1", fields)
	if got := batteryHealthFromSupply(root); got >= 0 {
		t.Fatalf("estimativa para uma bateria ambígua: %d", got)
	}
}
