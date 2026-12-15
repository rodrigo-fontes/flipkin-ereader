package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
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

func scanOasisWiFiLIPC(parent context.Context) ([]wifiNetwork, error) {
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
		count, countErr := readOasisSetting(ctx, oasisWiFiService, "scanListCount")
		if countErr != nil || count != 0 {
			return nil, fmt.Errorf("interpretar a lista LIPC (%d bytes, contador %d): %w", len(raw), count, err)
		}
	}
	saved, _ := oasisSupplicant(ctx, "list_networks")
	profiles := supplicantProfiles(saved)
	security := make(map[string]wifiSecurity)
	if raw, err := oasisSupplicant(ctx, "scan_results"); err == nil {
		cached, _ := parseSupplicantNetworks(raw, "")
		for _, network := range cached {
			security[network.name] = network.security
		}
	}
	for i := range networks {
		name := networks[i].name
		networks[i].saved = networks[i].saved || profiles[name].saved
		if networks[i].security == wifiUnknown {
			networks[i].security = security[name]
		}
	}
	return networks, nil
}

func scanOasisWiFi(ctx context.Context) ([]wifiNetwork, error) {
	networks, primary := scanOasisWiFiLIPC(ctx)
	if (primary != nil || len(networks) == 0) && ctx.Err() == nil {
		if fallback, err := scanSupplicantWiFi(ctx); err == nil {
			networks = fallback
		} else if primary != nil {
			return nil, errors.Join(primary, fmt.Errorf("lista alternativa: %w", err))
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	name, connected, err := oasisWiFiAssociation(ctx)
	if err != nil || connected && !validWiFiName(name) {
		return networks, nil
	}
	listed := false
	for i := range networks {
		networks[i].connected = connected && networks[i].name == name
		networks[i].saved = networks[i].saved || networks[i].connected
		listed = listed || networks[i].connected
	}
	if connected && !listed {
		networks = append([]wifiNetwork{{name: name, saved: true, connected: true}}, networks...)
	}
	return networks, nil
}

func oasisSupplicant(ctx context.Context, command string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "wpa_cli", "-i", "wlan0", command).Output()
	return string(raw), err
}

func oasisWiFiAssociation(ctx context.Context) (string, bool, error) {
	if status, err := oasisSupplicant(ctx, "status"); err == nil {
		if name, connected, known := supplicantAssociation(status); known {
			return name, connected, nil
		}
	}
	status, err := readOasisProperty(ctx, oasisWiFiService, "cmState")
	if err != nil || status != "CONNECTED" {
		return "", false, err
	}
	current, err := readOasisWiFiHash(ctx, "currentEssid")
	if networks, parseErr := parseOasisWiFiNetworks(current); err == nil && parseErr == nil && len(networks) > 0 {
		return networks[0].name, true, nil
	}
	return "", true, nil
}

func disconnectOasisWiFi(ctx context.Context) error {
	if reply, err := oasisSupplicant(ctx, "disconnect"); err == nil && strings.TrimSpace(reply) == "OK" {
		return nil
	}
	if err := writeOasisProperty(ctx, oasisWiFiService, "cmDisconnect", ""); err == nil {
		return nil
	}
	return writeOasisProperty(ctx, oasisWiFiService, "cmd", "DISCONNECT")
}

func scanSupplicantWiFi(parent context.Context) ([]wifiNetwork, error) {
	if _, err := exec.LookPath("wpa_cli"); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(parent, 6*time.Second)
	defer cancel()
	value, err := oasisSupplicant(ctx, "scan")
	if err != nil {
		return nil, err
	}
	if response := strings.TrimSpace(value); response != "OK" && response != "FAIL-BUSY" {
		return nil, errors.New("o rádio recusou a busca direta")
	}
	saved, _ := oasisSupplicant(ctx, "list_networks")
	var networks []wifiNetwork
	start := time.Now()
	err = pollOasisWiFi(ctx, 650*time.Millisecond, func(ctx context.Context) (bool, error) {
		raw, err := oasisSupplicant(ctx, "scan_results")
		if err != nil {
			return false, err
		}
		networks, err = parseSupplicantNetworks(raw, saved)
		return time.Since(start) >= 1300*time.Millisecond && (len(networks) > 0 || time.Since(start) >= 3*time.Second), err
	})
	return networks, err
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
		current, connected, err := oasisWiFiAssociation(ctx)
		return err == nil && connected && current == name, nil
	})
}

func joinOasisWiFi(ctx context.Context, network wifiNetwork, password string) error {
	profile, err := oasisWiFiProfile(network, password)
	if err != nil {
		return err
	}
	saved, err := oasisSupplicant(ctx, "list_networks")
	checked := err == nil && strings.HasPrefix(saved, "network id")
	if checked && supplicantProfiles(saved)[network.name].saved {
		return connectSavedOasisWiFi(ctx, network.name)
	}
	setup, stop := context.WithTimeout(ctx, 3*time.Second)
	command := exec.CommandContext(setup, "lipc-hash-prop", oasisWiFiService, "createProfile")
	command.Stdin = strings.NewReader(profile)
	err = command.Run()
	stop()
	if err != nil {
		return errors.New("o Kindle não aceitou o novo perfil")
	}
	err = connectSavedOasisWiFi(ctx, network.name)
	if err != nil && checked {
		// Remove somente o perfil recém-criado e permite tentar outra senha.
		if deleteErr := writeOasisProperty(context.WithoutCancel(ctx), oasisWiFiService, "deleteProfile", network.name); deleteErr != nil {
			return errors.Join(err, errors.New("não foi possível desfazer o perfil recém-criado"))
		}
	}
	return err
}
