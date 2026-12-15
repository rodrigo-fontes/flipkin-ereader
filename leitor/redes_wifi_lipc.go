package main

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// lipc-hash-prop emits indexed blocks with quoted strings and scalars.
// Parse only the fields used by the list. No profile passwords are read.
var (
	wifiHashEntry = regexp.MustCompile(`\{((?:"(?:[^"\\]|\\.)*"|[^"{}])*)\}`)
	wifiHashField = regexp.MustCompile(`([a-zA-Z_][a-zA-Z0-9_]*)\s*=\s*("(?:[^"\\]|\\.)*"|[^\s,;}]+)`)
)

func parseOasisWiFiNetworks(raw string) ([]wifiNetwork, error) {
	text := strings.TrimSpace(raw)
	entries := wifiHashEntry.FindAllStringSubmatch(text, -1)
	if len(entries) == 0 && text != "" && text != "[]" {
		// Some firmware builds put one hash per line without braces.
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "essid=") || strings.Contains(line, "essid =") {
				entries = append(entries, []string{line, line})
			}
		}
		if len(entries) == 0 {
			return nil, errors.New("resposta de redes não reconhecida")
		}
	}
	var networks []wifiNetwork
	indices := make(map[string]int)
	for _, entry := range entries {
		var network wifiNetwork
		for _, field := range wifiHashField.FindAllStringSubmatch(entry[1], -1) {
			value := field[2]
			if value[0] == '"' {
				var err error
				value, err = strconv.Unquote(value)
				if err != nil {
					continue
				}
			}
			switch field[1] {
			case "essid":
				network.name = value
			case "known":
				network.saved = value == "yes"
			case "connected":
				network.connected = value == "yes"
			}
		}
		if !validWiFiName(network.name) {
			continue
		}
		if i, ok := indices[network.name]; ok {
			networks[i].saved = networks[i].saved || network.saved
			networks[i].connected = networks[i].connected || network.connected
			continue
		}
		indices[network.name] = len(networks)
		networks = append(networks, network)
	}
	return networks, nil
}

func supplicantProfiles(saved string) map[string]wifiNetwork {
	profiles := make(map[string]wifiNetwork)
	for _, line := range strings.Split(saved, "\n")[1:] {
		fields := strings.SplitN(line, "\t", 4)
		if len(fields) != 4 {
			continue
		}
		name := supplicantName(fields[1])
		profiles[name] = wifiNetwork{name: name, saved: true, connected: strings.Contains(fields[3], "[CURRENT]")}
	}
	return profiles
}

func parseSupplicantNetworks(scan, saved string) ([]wifiNetwork, error) {
	rows := strings.Split(strings.TrimRight(scan, "\r\n"), "\n")
	if len(rows) == 0 || !strings.HasPrefix(strings.ToLower(rows[0]), "bssid") {
		return nil, errors.New("resposta de busca do Wi-Fi inválida")
	}
	profiles := supplicantProfiles(saved)
	var networks []wifiNetwork
	seen := make(map[string]bool)
	for _, line := range rows[1:] {
		fields := strings.SplitN(line, "\t", 5)
		if len(fields) != 5 {
			continue
		}
		name := supplicantName(fields[4])
		if !validWiFiName(name) || seen[name] {
			continue
		}
		seen[name] = true
		network := profiles[name]
		network.name = name
		networks = append(networks, network)
	}
	return networks, nil
}

func supplicantName(raw string) string {
	if !strings.Contains(raw, `\`) {
		return raw
	}
	if name, err := strconv.Unquote(`"` + strings.ReplaceAll(raw, `"`, `\"`) + `"`); err == nil {
		return name
	}
	return raw
}

func supplicantAssociation(status string) (name string, connected, known bool) {
	for _, line := range strings.Split(status, "\n") {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "=")
		if !ok {
			continue
		}
		switch key {
		case "ssid":
			name = supplicantName(value)
		case "wpa_state":
			connected, known = value == "COMPLETED", value != ""
		}
	}
	if !connected {
		name = ""
	}
	return name, connected, known
}

func validWiFiName(name string) bool {
	return name != "" && len(name) <= 32 && utf8.ValidString(name) && !strings.ContainsFunc(name, unicode.IsControl)
}
