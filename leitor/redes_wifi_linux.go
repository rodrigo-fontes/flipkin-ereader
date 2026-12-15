package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const oasisWiFiService = "com.lab126.wifid"

func readOasisWiFiHash(ctx context.Context, property string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "lipc-hash-prop", "-n", oasisWiFiService, property).Output()
	return string(raw), err
}

func pollOasisWiFi(ctx context.Context, interval time.Duration, done func(context.Context) (bool, error)) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			ok, err := done(ctx)
			if err != nil || ok {
				return err
			}
		}
	}
}

func scanOasisWiFi(parent context.Context) ([]wifiNetwork, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	if err := writeOasisProperty(ctx, oasisWiFiService, "scan", ""); err != nil {
		return nil, fmt.Errorf("iniciar a busca: %w", err)
	}
	start := time.Now()
	if err := pollOasisWiFi(ctx, 250*time.Millisecond, func(ctx context.Context) (bool, error) {
		state, err := readOasisProperty(ctx, oasisWiFiService, "scanState")
		return strings.EqualFold(state, "idle") && time.Since(start) >= 600*time.Millisecond, err
	}); err != nil {
		return nil, fmt.Errorf("aguardar a busca: %w", err)
	}
	raw, err := readOasisWiFiHash(ctx, "scanList")
	if err != nil {
		return nil, fmt.Errorf("ler a lista: %w", err)
	}
	networks, err := parseOasisWiFiNetworks(raw)
	if err != nil {
		return nil, err
	}
	if status, err := readOasisProperty(ctx, oasisWiFiService, "cmState"); err == nil && status == "CONNECTED" {
		current, err := readOasisWiFiHash(ctx, "currentEssid")
		if connected, parseErr := parseOasisWiFiNetworks(current); err == nil && parseErr == nil && len(connected) > 0 {
			name := connected[0].name
			for i := range networks {
				networks[i].connected = networks[i].name == name
			}
			if !slices.ContainsFunc(networks, func(network wifiNetwork) bool { return network.name == name }) {
				networks = append([]wifiNetwork{{name: name, saved: true, connected: true}}, networks...)
			}
		}
	}
	return networks, nil
}

func connectSavedOasisWiFi(parent context.Context, name string) error {
	if name == "" || len(name) > 32 || strings.IndexByte(name, 0) >= 0 {
		return errors.New("nome de rede inválido")
	}
	ctx, cancel := context.WithTimeout(parent, 18*time.Second)
	defer cancel()
	if err := writeOasisProperty(ctx, "com.lab126.cmd", "ensureConnection", "wifi:"+name); err != nil {
		return err
	}
	return pollOasisWiFi(ctx, 400*time.Millisecond, func(ctx context.Context) (bool, error) {
		status, err := readOasisProperty(ctx, oasisWiFiService, "cmState")
		if err != nil || status != "CONNECTED" {
			return false, nil
		}
		raw, err := readOasisWiFiHash(ctx, "currentEssid")
		if err != nil {
			return false, nil
		}
		networks, err := parseOasisWiFiNetworks(raw)
		return slices.ContainsFunc(networks, func(network wifiNetwork) bool { return network.name == name }), err
	})
}
