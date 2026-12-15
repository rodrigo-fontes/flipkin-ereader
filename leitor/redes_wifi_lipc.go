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
		return nil, errors.New("resposta de redes não reconhecida")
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
		if network.name == "" || len(network.name) > 32 || !utf8.ValidString(network.name) || strings.ContainsFunc(network.name, unicode.IsControl) {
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
