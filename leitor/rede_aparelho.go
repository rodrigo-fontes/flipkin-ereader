package main

import (
	"context"
	"image"
	"log"
)

type networkRadio uint8

const (
	wirelessRadio networkRadio = iota
	wifiRadio
)

type deviceNetwork struct {
	read  func(context.Context, networkRadio) (int, error)
	write func(context.Context, networkRadio, int) error
	state [2]int
}

func (d *deviceNetwork) refresh(ctx context.Context) {
	for _, radio := range []networkRadio{wirelessRadio, wifiRadio} {
		value, err := d.read(ctx, radio)
		if err != nil || value < 0 || value > 1 {
			value = -1
		}
		d.state[radio] = value
	}
}

type networkWords struct {
	title, wifi, airplane, wifiInAirplane, failed string
}

var (
	networkAirplane = image.Rect(margin, 300, right, 422)
	networkWiFi     = image.Rect(margin, 462, right, 584)
)

func (r *reader) paintNetwork(canvas *image.Gray, pressed image.Rectangle) {
	labels, style := r.labels.network, r.style
	common, state := r.labels.lighting, r.network.state
	airplane := common.unavailable
	switch state[wirelessRadio] {
	case 0:
		airplane = common.enabled
	case 1:
		airplane = common.disabled
	}
	wifi := common.unavailable
	switch {
	case state[wirelessRadio] == 0:
		wifi = labels.wifiInAirplane
	case state[wifiRadio] == 0:
		wifi = common.disabled
	case state[wifiRadio] == 1:
		wifi = common.enabled
	}
	paintNetworkRow(canvas, style, networkAirplane, labels.airplane, airplane, state[wirelessRadio] >= 0, pressed)
	paintNetworkRow(canvas, style, networkWiFi, labels.wifi, wifi, state[wirelessRadio] == 1 && state[wifiRadio] >= 0, pressed)
	footer(canvas, style, common.back, pressed == footerArea)
}

func paintNetworkRow(canvas *image.Gray, style *typography, area image.Rectangle, label, value string, active bool, pressed image.Rectangle) {
	shade := ink
	if active {
		shade = plainAction(canvas, area, area == pressed)
	}
	write(canvas, style.detail, area.Min.X+28, area.Min.Y+77, label, shade)
	write(canvas, style.detail, area.Max.X-28-measure(style.detail, value), area.Min.Y+77, value, shade)
}

func (r *reader) touchNetwork(ctx context.Context, point image.Point) error {
	d := r.network
	var area image.Rectangle
	var radio networkRadio
	switch {
	case point.In(footerArea):
		r.settings = settingsReady
		r.settingsNotice = ""
		return r.show(ctx, false)
	case point.In(networkAirplane) && d.state[wirelessRadio] >= 0:
		area, radio = networkAirplane, wirelessRadio
	case point.In(networkWiFi) && d.state[wirelessRadio] == 1 && d.state[wifiRadio] >= 0:
		area, radio = networkWiFi, wifiRadio
	default:
		return nil
	}
	if err := r.confirmButton(ctx, r.settingsCanvas(area)); err != nil {
		return err
	}
	r.settingsNotice = ""
	value := 1 - d.state[radio]
	err := d.write(ctx, radio, value)
	d.refresh(ctx)
	if err != nil || d.state[radio] != value {
		log.Printf("ajustar rádio %d para %d: estado %d, erro %v", radio, value, d.state[radio], err)
		r.settingsNotice = r.labels.network.failed
	}
	return r.show(ctx, false)
}
