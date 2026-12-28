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
// Decode only the fields used by the list. Ignore credential fields.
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
		var secured string
		for _, field := range wifiHashField.FindAllStringSubmatch(entry[1], -1) {
			switch field[1] {
			case "essid", "known", "connected", "key_mgmt", "smethod", "secured", "rssi":
			default:
				continue
			}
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
			case "key_mgmt", "smethod":
				if security := detectWiFiSecurity(value); security != wifiUnknown {
					network.security = security
				}
			case "rssi":
				network.signalDBm = wifiSignal(value)
			case "secured":
				secured = value
			}
		}
		if network.security == wifiUnknown && secured == "no" {
			network.security = wifiOpen
		}
		if !validWiFiName(network.name) {
			continue
		}
		if i, ok := indices[network.name]; ok {
			networks[i].saved = networks[i].saved || network.saved
			networks[i].connected = networks[i].connected || network.connected
			if networks[i].security == wifiUnknown {
				networks[i].security = network.security
			}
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
		network.security = detectWiFiSecurity(fields[3])
		network.signalDBm = wifiSignal(fields[2])
		networks = append(networks, network)
	}
	return networks, nil
}

func detectWiFiSecurity(raw string) wifiSecurity {
	flags := strings.ToUpper(strings.ReplaceAll(raw, "_", "-"))
	switch {
	case strings.Contains(flags, "EAP"), strings.Contains(flags, "WEP"), strings.Contains(flags, "OWE"):
		return wifiOther
	case strings.Contains(flags, "WPA2-PSK"), flags == "WPA2", strings.Contains(flags, "RSN-PSK"):
		return wifiWPA2
	case strings.Contains(flags, "SAE"), strings.Contains(flags, "WPA3"):
		return wifiOther
	case strings.Contains(flags, "WPA-PSK"), flags == "WPA":
		return wifiWPA
	case flags == "OPEN", flags == "NONE", flags == "[ESS]", flags == "[WPS][ESS]":
		return wifiOpen
	default:
		return wifiUnknown
	}
}

func supplicantName(raw string) string {
	if !strings.Contains(raw, `\`) {
		return raw
	}
	// O wpa_cli já escapa as aspas. Só proteja aspas literais se o
	// formato original não for decodificável, sem reprocessar o resultado.
	if name, err := strconv.Unquote(`"` + raw + `"`); err == nil {
		return name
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

func wifiSignal(value string) int {
	dbm, err := strconv.Atoi(value)
	if err != nil || dbm >= 0 || dbm < -127 {
		return 0
	}
	return dbm
}
