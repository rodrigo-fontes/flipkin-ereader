package main

import (
	"cmp"
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	audioSinkUUID = "0000110b-0000-1000-8000-00805f9b34fb"
	bluezDevice   = "org.bluez.Device1"
	bluezAdapter  = "org.bluez.Adapter1"
)

type headphone struct {
	path                     dbus.ObjectPath
	address, name            string
	paired, connected, route bool
}

type bluezTree map[dbus.ObjectPath]map[string]map[string]dbus.Variant

type bluezCall func(context.Context, dbus.ObjectPath, string, ...any) *dbus.Call

func (call bluezCall) devices(ctx context.Context) (dbus.ObjectPath, []headphone, error) {
	var tree bluezTree
	if call(ctx, "/", "org.freedesktop.DBus.ObjectManager.GetManagedObjects").Store(&tree) != nil {
		return "", nil, errDiscovery
	}
	var adapter dbus.ObjectPath
	for path, node := range tree {
		if node[bluezAdapter]["Powered"].Value() == true {
			if adapter != "" {
				return "", nil, errDiscovery
			}
			adapter = path
		}
	}
	if adapter == "" {
		return "", nil, errDiscovery
	}
	var devices []headphone
	for path, node := range tree {
		props := node[bluezDevice]
		if props["Adapter"].Value() != adapter || props["Blocked"].Value() == true {
			continue
		}
		address, _ := props["Address"].Value().(string)
		mac, err := net.ParseMAC(address)
		if err != nil || len(mac) != 6 {
			continue
		}
		name, _ := props["Alias"].Value().(string)
		if name == "" {
			name = "Bluetooth"
		}
		ids, _ := props["UUIDs"].Value().([]string)
		class, _ := props["Class"].Value().(uint32)
		paired, known := props["Paired"].Value().(bool)
		// Durante a busca clássica o serviço pode não estar resolvido ainda.
		if !known || (!slices.Contains(ids, audioSinkUUID) && class&0x1f00 != 0x0400) {
			continue
		}
		devices = append(devices, headphone{path, strings.ToUpper(mac.String()), name, paired || props["Bonded"].Value() == true, props["Connected"].Value() == true, false})
	}
	return adapter, devices, nil
}

func (call bluezCall) headphones(ctx context.Context, scan bool, chosen headphone) ([]headphone, error) {
	adapter, list, err := call.devices(ctx)
	if err != nil {
		return nil, err
	}
	if scan {
		if call(ctx, adapter, bluezAdapter+".StartDiscovery").Err != nil {
			return list, errDiscovery
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Second):
		}
		if call(ctx, adapter, bluezAdapter+".StopDiscovery").Err != nil {
			return nil, errDiscovery
		}
		_, list, err = call.devices(ctx)
		return list, err
	}
	if chosen.address == "" {
		return list, nil
	}
	// Reconsulta a identidade antes de parear. Um vínculo existente nunca é
	// apagado, renegociado, marcado como confiável ou desconectado pelo Reader.
	for _, d := range list {
		if d.address != chosen.address || d.path != chosen.path {
			continue
		}
		if !d.paired {
			if chosen.paired || call(ctx, d.path, bluezDevice+".Pair").Err != nil {
				return list, errHeadphones
			}
		}
		// O agente padrão do sistema atende Pair. Não aceita um PIN pelo usuário.
		call(ctx, d.path, bluezDevice+".ConnectProfile", audioSinkUUID)
		_, list, err = call.devices(ctx)
		if err == nil {
			for _, current := range list {
				if current.address == chosen.address && current.paired && current.connected {
					return list, nil
				}
			}
		}
		return list, errHeadphones
	}
	return list, errHeadphones
}

type audioProbe struct {
	phones []headphone
	err    error
}

func probeHeadphones(parent context.Context, scan bool, chosen headphone) audioProbe {
	ctx, cancel := context.WithTimeout(parent, 35*time.Second)
	defer cancel()
	res := audioProbe{err: errDiscovery}
	// Uma conexão privada limita a duração da descoberta à vida desta consulta.
	if bus, err := dbus.ConnectSystemBus(dbus.WithContext(ctx)); err == nil {
		defer bus.Close()
		call := bluezCall(func(ctx context.Context, path dbus.ObjectPath, method string, args ...any) *dbus.Call {
			return bus.Object("org.bluez", path).CallWithContext(ctx, method, dbus.FlagNoAutoStart, args...)
		})
		res.phones, res.err = call.headphones(ctx, scan, chosen)
	}
	// Mesmo sem acesso a Device1, uma saída A2DP do firmware pode ser escolhida.
	for attempt := 0; ctx.Err() == nil; attempt++ {
		p, err := openPulse(ctx)
		if err != nil {
			res.err = errors.Join(res.err, err)
			break
		}
		sinks, err := p.sinks()
		p.close()
		if err != nil {
			res.err = errors.Join(res.err, err)
			break
		}
		if attempt < 8 && chosen.address != "" && res.err == nil && sinks[chosen.address] == nil {
			select {
			case <-ctx.Done():
				return res
			case <-time.After(400 * time.Millisecond):
				continue
			}
		}
		for i, d := range res.phones {
			res.phones[i].route = sinks[d.address] != nil && d.connected
			delete(sinks, d.address)
		}
		for addr, s := range sinks {
			res.phones = append(res.phones, headphone{address: addr, name: s.Device, route: true})
		}
		break
	}
	slices.SortFunc(res.phones, func(a, b headphone) int {
		if a.route != b.route {
			if a.route {
				return -1
			}
			return 1
		}
		if a.paired != b.paired {
			if a.paired {
				return -1
			}
			return 1
		}
		if a.name != b.name {
			return cmp.Compare(a.name, b.name)
		}
		return cmp.Compare(a.address, b.address)
	})
	return res
}
