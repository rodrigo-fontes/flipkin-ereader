package main

import (
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

var errWiFiNotSaved = errors.New("a rede conectou, mas não foi possível salvar o perfil local")

type wifiProfile struct {
	Name     string       `json:"ssid"`
	Security wifiSecurity `json:"security"`
	Key      string       `json:"key,omitempty"`
}

func newWiFiProfile(network wifiNetwork, password string) (wifiProfile, error) {
	if !validWiFiName(network.name) || !network.security.canJoin() {
		return wifiProfile{}, errors.New("tipo de rede indisponível")
	}
	profile := wifiProfile{Name: network.name, Security: network.security}
	if network.security == wifiOpen {
		return profile, nil
	}
	if !validWiFiPassword(password) {
		return wifiProfile{}, errors.New("senha incompatível com WPA")
	}
	if len(password) == 64 {
		profile.Key = password
		return profile, nil
	}
	derived, err := pbkdf2.Key(sha1.New, password, []byte(network.name), 4096, 32)
	if err != nil {
		return wifiProfile{}, errors.New("não foi possível preparar a chave Wi-Fi")
	}
	profile.Key = hex.EncodeToString(derived)
	clear(derived)
	return profile, nil
}

func (p wifiProfile) nativeRecord() string {
	name := strconv.Quote(p.Name)
	if p.Security == wifiOpen {
		return fmt.Sprintf("{essid=%s, smethod=\"open\", secured=\"no\", store_nw_user_pref=(0)}\n", name)
	}
	method := "wpa2"
	if p.Security == wifiWPA {
		method = "wpa"
	}
	return fmt.Sprintf("{essid=%s, smethod=%q, secured=\"yes\", psk=%q, store_nw_user_pref=(0)}\n", name, method, p.Key)
}

func wifiProfilePath(dir, name string) string {
	return filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(name))))
}

func loadWiFiProfile(dir, name string) (wifiProfile, error) {
	raw, err := os.ReadFile(wifiProfilePath(dir, name))
	if err != nil {
		return wifiProfile{}, err
	}
	var profile wifiProfile
	if err := json.Unmarshal(raw, &profile); err != nil {
		return wifiProfile{}, err
	}
	if profile.Name != name || !profile.Security.canJoin() ||
		(profile.Security == wifiOpen && profile.Key != "") ||
		(profile.Security != wifiOpen && (len(profile.Key) != 64 || !validWiFiPassword(profile.Key))) {
		return wifiProfile{}, errors.New("perfil local de Wi-Fi inválido")
	}
	return profile, nil
}

func rememberWiFiProfile(dir string, profile wifiProfile) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return writeAtomic(dir, wifiProfilePath(dir, profile.Name), func(file *os.File) error {
		return json.NewEncoder(file).Encode(profile)
	})
}
