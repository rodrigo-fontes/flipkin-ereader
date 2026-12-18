package main

import (
	"context"
	"image"
	"image/color"
	"log"
	"runtime/debug"
	"time"

	"golang.org/x/image/font"
)

type settingsIcon uint8

const (
	iconWiFi settingsIcon = iota
	iconLight
	iconBluetooth
	iconSync
	iconBattery
	iconBatteryHealth
	iconVersion
	iconStorage
	iconRestart
	iconAirplane
	iconReading
	iconLanguage
	iconDark
	iconOrientation
	iconClock
	iconTouchLock
	iconSettings
	iconAccount
)

const quickHandleDuration = 5 * time.Second

var (
	quickHandle    = image.Rect(380, 0, 884, 144)
	quickTab       = image.Rect(580, 19, 684, 65)
	quickPanel     = image.Rect(0, 0, width, 818)
	quickClose     = image.Rect(right-226, 14, right, 121)
	quickLight     = image.Rect(margin, 133, 716, 355)
	quickAuto      = image.Rect(744, 133, right, 355)
	quickWiFi      = image.Rect(margin, 416, 618, 546)
	quickAirplane  = image.Rect(646, 416, right, 546)
	quickSync      = image.Rect(margin, 574, 618, 706)
	quickSettings  = image.Rect(646, 574, right, 706)
	quickText      = image.Rect(0, 574, 0, 706)
	quickBluetooth = image.Rect(margin, 734, 618, 864)
)

func paintSettingsText(canvas *image.Gray, style *typography, text string, x, baseline, maxWidth int) {
	for i, line := range clippedLines(style.detail, text, maxWidth) {
		write(canvas, style.detail, x, baseline+i*46, line, ink)
	}
}

func paintSettingsRowIcon(canvas *image.Gray, area image.Rectangle, icon settingsIcon, shade color.Gray) int {
	y := area.Min.Y + (area.Dy()-90)/2
	badge := image.Rect(area.Min.X+8, y, area.Min.X+98, y+90)
	paintSettingsIcon(canvas, badge, icon, shade)
	return badge.Max.X + 26
}

func paintSettingsRowRule(canvas *image.Gray, area image.Rectangle) {
	rect(canvas, image.Rect(area.Min.X, area.Max.Y-2, area.Max.X, area.Max.Y), rule)
}

func paintSettingsEntry(canvas *image.Gray, style *typography, area image.Rectangle, title, detail string, icon settingsIcon, pressed image.Rectangle) {
	shade := plainAction(canvas, area, area == pressed)
	x := paintSettingsRowIcon(canvas, area, icon, shade)
	width := area.Max.X - x - 81
	baseline := centeredBaseline(style.ui, area)
	if detail != "" {
		baseline = area.Min.Y + 62
	}
	write(canvas, style.ui, x, baseline, ellipsis(style.ui, title, width), shade)
	for i, line := range clippedLines(style.settingsDetail, detail, width) {
		write(canvas, style.settingsDetail, x, area.Min.Y+106+34*i, line, shade)
	}
	arrow(canvas, area.Max.X-52, area.Min.Y+(area.Dy()-21)/2, false, shade, 3)
	paintSettingsRowRule(canvas, area)
}

func paintSettingsInfo(canvas *image.Gray, style *typography, area image.Rectangle, title, value string, icon settingsIcon) {
	x := paintSettingsRowIcon(canvas, area, icon, ink)
	baseline := centeredBaseline(style.ui, area)
	value = ellipsis(style.detail, value, area.Dx()/3)
	valueX := area.Max.X - measure(style.detail, value)
	write(canvas, style.ui, x, baseline, ellipsis(style.ui, title, valueX-x-22), ink)
	write(canvas, style.detail, valueX, baseline, value, ink)
	paintSettingsRowRule(canvas, area)
}

func paintSettingsSwitch(canvas *image.Gray, style *typography, area image.Rectangle, title string, icon settingsIcon, enabled, available bool, pressed image.Rectangle) {
	shade := muted
	if available {
		shade = plainAction(canvas, area, area == pressed)
	}
	x := paintSettingsRowIcon(canvas, area, icon, shade)
	y := area.Min.Y + (area.Dy()-56)/2
	toggle := image.Rect(area.Max.X-134, y, area.Max.X-14, y+56)
	write(canvas, style.ui, x, centeredBaseline(style.ui, area), ellipsis(style.ui, title, toggle.Min.X-x-22), shade)
	inner, fill := white, shade
	if enabled {
		inner, fill = shade, white
	}
	rect(canvas, toggle, shade)
	rect(canvas, toggle.Inset(4), inner)
	knobX := toggle.Min.X + 13
	if enabled {
		knobX = toggle.Max.X - 47
	}
	rect(canvas, image.Rect(knobX, toggle.Min.Y+12, knobX+34, toggle.Max.Y-12), fill)
	paintSettingsRowRule(canvas, area)
}

func paintSettingsIcon(canvas *image.Gray, area image.Rectangle, icon settingsIcon, shade color.Gray) {
	rect(canvas, image.Rect(area.Min.X, area.Min.Y, area.Max.X, area.Min.Y+3), shade)
	rect(canvas, image.Rect(area.Min.X, area.Max.Y-3, area.Max.X, area.Max.Y), shade)
	rect(canvas, image.Rect(area.Min.X, area.Min.Y, area.Min.X+3, area.Max.Y), shade)
	rect(canvas, image.Rect(area.Max.X-3, area.Min.Y, area.Max.X, area.Max.Y), shade)
	center := area.Min.Add(image.Pt(area.Dx()/2, area.Dy()/2))
	stroke := func(points ...image.Point) {
		for i := 1; i < len(points); i++ {
			from, to := points[i-1], points[i]
			delta := to.Sub(from)
			steps := max(absSetting(delta.X), absSetting(delta.Y), 1)
			for j := 0; j <= steps; j++ {
				p := center.Add(from).Add(image.Pt(delta.X*j/steps, delta.Y*j/steps))
				rect(canvas, image.Rectangle{Min: p.Sub(image.Pt(2, 2)), Max: p.Add(image.Pt(3, 3))}, shade)
			}
		}
	}
	p := image.Pt
	switch icon {
	case iconWiFi:
		stroke(p(-29, -10), p(-15, -20), p(0, -24), p(15, -20), p(29, -10))
		stroke(p(-20, 2), p(-9, -6), p(0, -8), p(9, -6), p(20, 2))
		stroke(p(-10, 13), p(0, 8), p(10, 13))
		stroke(p(-2, 23), p(2, 23))
	case iconLight:
		stroke(p(-13, 0), p(-9, -9), p(0, -13), p(9, -9), p(13, 0), p(9, 9), p(0, 13), p(-9, 9), p(-13, 0))
		for _, q := range []image.Point{p(1, 0), p(-1, 0), p(0, 1), p(0, -1), p(1, 1), p(-1, -1), p(1, -1), p(-1, 1)} {
			stroke(q.Mul(17), q.Mul(25))
		}
	case iconBluetooth:
		stroke(p(-19, -16), p(18, 16), p(0, 29), p(0, -29), p(18, -16), p(-19, 16))
	case iconSync, iconRestart:
		stroke(p(-23, -4), p(-18, -16), p(-6, -23), p(11, -21), p(23, -9))
		stroke(p(23, -23), p(23, -9), p(9, -9))
		stroke(p(23, 4), p(18, 16), p(6, 23), p(-11, 21), p(-23, 9))
		stroke(p(-23, 23), p(-23, 9), p(-9, 9))
	case iconBattery:
		stroke(p(-25, -15), p(18, -15), p(18, 15), p(-25, 15), p(-25, -15))
		stroke(p(23, -7), p(23, 7))
		stroke(p(-16, 0), p(5, 0))
	case iconBatteryHealth:
		stroke(p(-26, -15), p(19, -15), p(19, 15), p(-26, 15), p(-26, -15))
		stroke(p(25, -6), p(25, 6))
		stroke(p(-19, 0), p(-12, 0), p(-7, -8), p(0, 8), p(5, 0), p(12, 0))
	case iconVersion:
		stroke(p(-18, -26), p(7, -26), p(20, -13), p(20, 26), p(-18, 26), p(-18, -26))
		stroke(p(7, -25), p(7, -13), p(19, -13))
		stroke(p(-9, -3), p(11, -3))
		stroke(p(-9, 8), p(11, 8))
		stroke(p(-9, 18), p(6, 18))
	case iconStorage:
		stroke(p(-24, 0), p(-15, -22), p(15, -22), p(24, 0), p(24, 19), p(-24, 19), p(-24, 0), p(24, 0))
		stroke(p(11, 9), p(15, 9))
	case iconLanguage:
		stroke(p(-25, 20), p(-12, -21), p(1, 20))
		stroke(p(-21, 8), p(-3, 8))
		stroke(p(6, -5), p(17, -5), p(24, 2), p(24, 20), p(12, 20), p(6, 14), p(12, 8), p(24, 8))
	case iconSettings:
		paintSettingsGear(canvas, center.Sub(image.Pt(settingsGearSize/2, settingsGearSize/2)), shade)
	case iconAccount:
		stroke(p(-9, -19), p(0, -24), p(9, -19), p(11, -9), p(5, -2), p(-5, -2), p(-11, -9), p(-9, -19))
		stroke(p(-22, 21), p(-18, 11), p(-9, 6), p(9, 6), p(18, 11), p(22, 21))
	case iconReading:
		stroke(p(-25, -20), p(-4, -20), p(0, -14), p(4, -20), p(25, -20), p(25, 19), p(4, 19), p(0, 25), p(-4, 19), p(-25, 19), p(-25, -20))
		stroke(p(0, -14), p(0, 25))
	case iconDark:
		stroke(p(5, -25), p(-11, -23), p(-23, -10), p(-25, 4), p(-17, 19), p(-3, 25), p(13, 22), p(25, 10), p(11, 11), p(0, 3), p(-4, -11), p(5, -25))
	case iconOrientation:
		stroke(p(-25, -8), p(-20, -20), p(-7, -26), p(9, -24), p(21, -13))
		stroke(p(21, -24), p(21, -13), p(10, -13))
		stroke(p(25, 8), p(20, 20), p(7, 26), p(-9, 24), p(-21, 13))
		stroke(p(-21, 24), p(-21, 13), p(-10, 13))
	case iconClock:
		stroke(p(-25, 0), p(-17, -17), p(0, -25), p(17, -17), p(25, 0), p(17, 17), p(0, 25), p(-17, 17), p(-25, 0))
		stroke(p(0, -14), p(0, 0), p(13, 0))
	case iconTouchLock:
		stroke(p(-19, -3), p(19, -3), p(19, 25), p(-19, 25), p(-19, -3))
		stroke(p(-11, -4), p(-11, -16), p(-5, -24), p(5, -24), p(11, -16), p(11, -4))
		stroke(p(0, 8), p(0, 15))
	case iconAirplane:
		stroke(p(0, -25), p(0, 24))
		stroke(p(-29, 6), p(0, -6), p(29, 6))
		stroke(p(-12, 25), p(0, 18), p(12, 25))
	}
}

func absSetting(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (r *reader) paintQuickHandle(canvas *image.Gray, expanded bool) {
	if !expanded && (r.settings != settingsClosed || r.quickHandleUntil.IsZero()) {
		return
	}
	tab := quickTab
	roundedAction(canvas, tab, tab.Dy()/2, ink)

	const halfWidth, triangleHeight = 17, 19
	center := tab.Min.X + tab.Dx()/2
	top := tab.Min.Y + (tab.Dy()-triangleHeight)/2
	for row := range triangleHeight {
		half := halfWidth - row*(halfWidth-1)/(triangleHeight-1)
		y := top + row
		if expanded {
			y = top + triangleHeight - 1 - row
		}
		rect(canvas, image.Rect(center-half, y, center+half, y+1), white)
	}
}

type regionDisplay interface {
	showRegion(context.Context, *image.Gray, image.Rectangle) error
}

func (r *reader) redrawQuickHandle(ctx context.Context) error {
	if panel, ok := r.panel.(regionDisplay); ok {
		if err := panel.showRegion(ctx, r.displayFrame(r.baseCanvas()), quickTab); err != nil {
			return err
		}
		r.refreshes++
		return nil
	}
	return r.show(ctx, false)
}

func (r *reader) revealQuickHandle(ctx context.Context) error {
	r.quickHandleUntil = time.Now().Add(quickHandleDuration)
	return r.redrawQuickHandle(ctx)
}

func (r *reader) hideQuickHandle(ctx context.Context) error {
	r.quickHandleUntil = time.Time{}
	return r.redrawQuickHandle(ctx)
}

func (r *reader) expireQuickHandle(ctx context.Context, now time.Time, redraw bool) error {
	if r.quickHandleUntil.IsZero() || now.Before(r.quickHandleUntil) {
		return nil
	}
	if redraw && r.settings == settingsClosed {
		return r.hideQuickHandle(ctx)
	}
	r.quickHandleUntil = time.Time{}
	return nil
}

func (r *reader) touchQuickHandle(ctx context.Context) error {
	if r.settings == settingsQuick {
		return r.collapseQuick(ctx)
	}
	if r.quickHandleUntil.IsZero() {
		return r.revealQuickHandle(ctx)
	}
	return r.openQuick(ctx)
}

func (r *reader) collapseQuick(ctx context.Context) error {
	r.cancelQuickProbe()
	r.settings, r.settingsNotice = settingsClosed, ""
	r.quickHandleUntil = time.Now().Add(quickHandleDuration)
	return r.show(ctx, false)
}

type quickDeviceSnapshot struct {
	target                      settingsState
	batteryLevel, batteryHealth int
	storage                     string
	lighting                    *deviceLighting
	network                     *deviceNetwork
	bluetooth                   *deviceBluetooth
	volume                      *deviceVolume
	discoverBluetooth           func(context.Context) *deviceBluetooth
}

func (r *reader) quickSnapshot() quickDeviceSnapshot {
	result := quickDeviceSnapshot{discoverBluetooth: r.discoverBluetooth}
	if r.lighting != nil {
		copy := *r.lighting
		result.lighting = &copy
	}
	if r.network != nil {
		copy := *r.network
		result.network = &copy
	}
	if r.bluetooth != nil {
		copy := *r.bluetooth
		result.bluetooth = &copy
	}
	if r.volume != nil {
		copy := *r.volume
		result.volume = &copy
	}
	return result
}

func (s *quickDeviceSnapshot) refresh(ctx context.Context) {
	if s.lighting != nil {
		s.lighting.refresh(ctx)
	}
	if s.network != nil {
		s.network.refresh(ctx)
	}
	if s.bluetooth != nil {
		s.bluetooth.refresh(ctx)
	} else if s.discoverBluetooth != nil {
		s.bluetooth = s.discoverBluetooth(ctx)
	}
	if s.volume != nil {
		s.volume.refresh(ctx, s.network != nil && s.network.state[wirelessRadio] == 0)
	}
}

func (r *reader) nowQuickSnapshot(snapshot quickDeviceSnapshot) bool {
	changed := r.lighting != nil && snapshot.lighting != nil && (r.lighting.level != snapshot.lighting.level || r.lighting.auto != snapshot.lighting.auto) ||
		r.network != nil && snapshot.network != nil && (r.network.state != snapshot.network.state || r.network.connected != snapshot.network.connected) ||
		(r.bluetooth == nil) != (snapshot.bluetooth == nil) ||
		r.bluetooth != nil && snapshot.bluetooth != nil && r.bluetooth.value != snapshot.bluetooth.value ||
		r.volume != nil && snapshot.volume != nil && r.volume.level != snapshot.volume.level
	r.lighting, r.network, r.bluetooth, r.volume = snapshot.lighting, snapshot.network, snapshot.bluetooth, snapshot.volume
	return changed
}

func (r *reader) cancelQuickProbe() {
	if r.quickProbeCancel != nil {
		r.quickProbeCancel()
	}
	r.quickProbe, r.quickProbeCancel = nil, nil
}

func (r *reader) finishQuickProbe(ctx context.Context, snapshot quickDeviceSnapshot, redraw bool) error {
	r.cancelQuickProbe()
	if r.settings != snapshot.target {
		return nil
	}
	switch snapshot.target {
	case settingsQuick:
		if r.lightWrites.pending != nil || r.lightWrites.running != nil {
			snapshot.lighting = r.lighting
		}
		if r.wifiRadioBusy {
			snapshot.network = r.network
		}
		if r.nowQuickSnapshot(snapshot) && redraw {
			return r.show(ctx, false)
		}
	case settingsLighting:
		if r.lightWrites.pending == nil && r.lightWrites.running == nil {
			r.lighting = snapshot.lighting
		}
		if redraw {
			return r.redrawArea(ctx, image.Rect(margin, lightLevelArea.Min.Y, right, 900))
		}
	case settingsNetwork:
		r.network = snapshot.network
		if redraw {
			return r.showNetwork(ctx)
		}
	case settingsAbout:
		r.deviceBattery, r.deviceBatteryHealth, r.deviceStorageLabel = snapshot.batteryLevel, snapshot.batteryHealth, snapshot.storage
		if redraw {
			return r.redrawArea(ctx, image.Rect(margin, settingsRow(0).Min.Y, right, 1470))
		}
	}
	return nil
}

func (r *reader) startSettingsProbe(ctx context.Context, target settingsState) error {
	r.cancelQuickProbe()
	snapshot := r.quickSnapshot()
	snapshot.target = target
	snapshot.batteryLevel, snapshot.batteryHealth = -1, -1
	battery, health, storage := r.batteryLevel, r.batteryHealth, r.deviceStorage
	read := func(ctx context.Context) {
		switch target {
		case settingsQuick:
			snapshot.refresh(ctx)
		case settingsLighting:
			if snapshot.lighting != nil {
				snapshot.lighting.refresh(ctx)
			}
		case settingsNetwork:
			if snapshot.network != nil {
				snapshot.network.refresh(ctx)
			}
		case settingsAbout:
			if battery != nil {
				snapshot.batteryLevel = battery(ctx)
			}
			if health != nil && ctx.Err() == nil {
				snapshot.batteryHealth = health()
			}
			if storage != nil && ctx.Err() == nil {
				snapshot.storage = storage()
			}
		}
	}
	if _, native := r.panel.(regionDisplay); !native {
		read(ctx)
		if err := r.finishQuickProbe(ctx, snapshot, false); err != nil {
			return err
		}
		if target == settingsNetwork {
			return r.showNetwork(ctx)
		}
		return r.show(ctx, false)
	}
	if err := r.show(ctx, false); err != nil {
		return err
	}
	background, cancel := context.WithCancel(ctx)
	results := make(chan quickDeviceSnapshot, 1)
	r.quickProbe, r.quickProbeCancel = results, cancel
	go func() { read(background); results <- snapshot }()
	return nil
}

func (r *reader) openQuick(ctx context.Context) error {
	r.refreshAccount()
	r.settings, r.settingsNotice = settingsQuick, r.manualSyncNotice
	r.manualSyncNotice = ""
	r.quickHandleUntil = time.Time{}
	return r.startSettingsProbe(ctx, settingsQuick)
}

func (r *reader) quickActions() (panel, sync, settings, text image.Rectangle) {
	offset := r.quickVolumeOffset()
	shift := image.Pt(0, offset)
	panel = quickPanel
	panel.Max.Y += offset
	if r.bluetooth != nil {
		panel.Max.Y += quickBluetooth.Max.Y - quickSync.Max.Y
	}
	sync, settings, text = quickSync, quickSettings, quickText
	if r.reading {
		const gap = 24
		column := (right - margin - 2*gap) / 3
		sync.Max.X = margin + column
		text.Min.X = sync.Max.X + gap
		text.Max.X = text.Min.X + column
		settings.Min.X = text.Max.X + gap
	}
	return panel, sync.Add(shift), settings.Add(shift), text.Add(shift)
}

func (r *reader) quickNotice() string {
	if r.settings == settingsSyncing || r.manualSync != nil {
		return r.labels.syncing
	}
	if r.accountDevice().Revoked {
		return r.revokedMessage()
	}
	return r.settingsNotice
}

func (r *reader) quickCanvas(pressed image.Rectangle) *image.Gray {
	canvas := r.baseCanvas()
	style, labels := r.style, r.labels
	panel, syncArea, settingsArea, textArea := r.quickActions()
	rect(canvas, panel, white)
	rect(canvas, image.Rect(0, panel.Max.Y-7, width, panel.Max.Y), ink)
	if r.quickVolumeOffset() != 0 {
		r.paintQuickVolume(canvas, pressed)
	}
	write(canvas, style.action, margin, 85, r.pairingText("Controles rápidos", "Quick controls", "Controles rápidos"), ink)
	centeredButton(canvas, style.ui, quickClose, r.pairingText("Fechar", "Close", "Cerrar"), pressed == quickClose)
	r.paintLightLevel(canvas, quickLight, pressed)

	air := r.airplane()
	airKnown := r.network != nil && r.network.state[wirelessRadio] >= 0
	wifiOn := r.network != nil && r.network.state[wifiRadio] == 1 && !air
	auto := -1
	if r.lighting != nil {
		auto = r.lighting.auto
	}
	write(canvas, style.detail, margin, 399, r.pairingText("Conexão", "Connection", "Conexión"), ink)
	r.paintQuickTile(canvas, quickWiFi, labels.network.wifi, r.wifiLabel(), iconWiFi, wifiOn, pressed)
	r.paintQuickTile(canvas, quickAirplane, labels.network.airplane, r.settingState(airKnown, air), iconAirplane, air, pressed)
	r.paintQuickTile(canvas, quickAuto, labels.lighting.auto, r.settingState(auto >= 0, auto == 1), iconLight, auto == 1, pressed)
	if r.bluetooth != nil {
		enabled := r.bluetooth.value == 1 && !air
		status := r.settingState(r.bluetooth.value >= 0, enabled)
		if air {
			status = labels.network.wifiInAirplane
		}
		r.paintQuickTile(canvas, quickBluetooth.Add(image.Pt(0, r.quickVolumeOffset())), labels.controls.bluetooth, status, iconBluetooth, enabled, pressed)
	}
	syncLabel := labels.controls.syncNow
	if r.needsPairing() {
		syncLabel = r.pairingText("Conectar app", "Connect app", "Conectar aplicación")
	}
	if r.settings == settingsSyncing || r.manualSync != nil {
		syncLabel = labels.syncing
		if r.manualSync != nil && !r.manualSyncCancelled {
			syncLabel = labels.cancel
		}
	}
	r.paintQuickTile(canvas, syncArea, syncLabel, "", iconSync, false, pressed)
	r.paintQuickTile(canvas, settingsArea, r.pairingText("Todos os ajustes", "All settings", "Todos los ajustes"), "", iconSettings, false, pressed)
	if r.reading {
		r.paintQuickTile(canvas, textArea, labels.readingControls.title, "", iconReading, false, pressed)
	}
	notice := r.quickNotice()
	noticeTop := settingsArea.Max.Y
	if r.bluetooth != nil {
		noticeTop = quickBluetooth.Max.Y + r.quickVolumeOffset()
	}
	paintSettingsText(canvas, style, notice, margin, noticeTop+44, right-margin)
	return canvas
}

func centeredText(canvas *image.Gray, face font.Face, area image.Rectangle, text string, baseline int, shade color.Gray) {
	write(canvas, face, area.Min.X+(area.Dx()-measure(face, text))/2, baseline, text, shade)
}

func (r *reader) settingState(available, on bool) string {
	if !available {
		return r.labels.lighting.unavailable
	}
	if on {
		return r.labels.lighting.enabled
	}
	return r.labels.lighting.disabled
}

func (r *reader) paintQuickTile(canvas *image.Gray, area image.Rectangle, title, state string, icon settingsIcon, on bool, pressed image.Rectangle) {
	style := r.style
	shade, fill, border := ink, white, rule
	if on {
		border = ink
	}
	if pressed == area {
		shade, fill, border = white, ink, ink
	}
	roundedAction(canvas, area, 14, border)
	roundedAction(canvas, area.Inset(3), 11, fill)

	const iconSize = 72
	iconTop := area.Min.Y + (area.Dy()-iconSize)/2
	paintSettingsIcon(canvas, image.Rect(area.Min.X+16, iconTop, area.Min.X+16+iconSize, iconTop+iconSize), icon, shade)
	x := area.Min.X + 104
	availableWidth := area.Max.X - x - 16
	if icon == iconWiFi {
		availableWidth -= 35
		arrow(canvas, area.Max.X-45, area.Min.Y+area.Dy()/2, false, shade, 3)
	}

	titles := clippedLines(style.ui, title, availableWidth)
	details := clippedLines(style.settingsDetail, state, availableWidth)
	var detailHeight int
	if state != "" {
		detailHeight = 38 + (len(details)-1)*34
	}
	baseline := centeredBaseline(style.ui, area) - ((len(titles)-1)*40+detailHeight)/2
	for i, line := range titles {
		write(canvas, style.ui, x, baseline+i*40, line, shade)
	}
	if state != "" {
		baseline += (len(titles)-1)*40 + 38
		for i, line := range details {
			write(canvas, style.settingsDetail, x, baseline+i*34, line, shade)
		}
	}
}

func (r *reader) touchQuick(ctx context.Context, point image.Point) error {
	panel, syncArea, settingsArea, textArea := r.quickActions()
	switch {
	case point.In(quickClose):
		r.cancelQuickProbe()
		r.settings, r.settingsNotice, r.quickHandleUntil = settingsClosed, "", time.Time{}
		return r.show(ctx, false)
	case point.In(quickHandle) || !point.In(panel):
		return r.collapseQuick(ctx)
	case r.quickVolumeOffset() != 0 && (point.In(volumeTrack()) || point.In(volumeDown) || point.In(volumeUp)):
		r.cancelQuickProbe()
		return r.touchVolume(ctx, point)
	case r.reading && point.In(textArea):
		r.cancelQuickProbe()
		return r.startTypography(ctx)
	case point.In(settingsArea):
		return r.selectSettings(ctx, settingsReady, settingsArea)
	case point.In(syncArea):
		if r.manualSync != nil {
			r.cancelManualSync()
			return r.show(ctx, false)
		}
		r.cancelQuickProbe()
		if err := r.confirmSetting(ctx, syncArea); err != nil {
			return err
		}
		if r.needsPairing() {
			return r.startWingPairing(ctx)
		}
		if _, native := r.panel.(regionDisplay); !native || !r.syncAvailable() {
			if notice := r.syncBlock(ctx); notice != "" {
				r.settingsNotice = notice
				return r.show(ctx, false)
			}
		}
		r.captureReading()
		return r.syncFromSettings(ctx)
	case point.In(quickWiFi):
		if r.network != nil && !r.airplane() && r.network.state[wifiRadio] == 1 && r.network.scan != nil {
			return r.startWiFiScan(ctx)
		}
		return r.selectSettings(ctx, settingsNetwork, quickWiFi)
	case point.In(quickAirplane):
		return r.changeRadio(ctx, quickAirplane, wirelessRadio)
	case r.bluetooth != nil && point.In(quickBluetooth.Add(image.Pt(0, r.quickVolumeOffset()))):
		return r.changeBluetooth(ctx, quickBluetooth.Add(image.Pt(0, r.quickVolumeOffset())))
	case point.In(quickAuto):
		return r.changeAutoLight(ctx, quickAuto)
	case point.In(quickLight):
		return r.touchLightLevel(ctx, quickLight, point)
	}
	return nil
}

func (r *reader) syncBlock(ctx context.Context) string {
	if !r.syncAvailable() {
		return r.labels.controls.syncUnavailable
	}
	if r.testSync != nil || r.network == nil {
		return ""
	}
	r.network.refresh(ctx)
	switch {
	case r.airplane():
		return r.labels.controls.airplaneFirst
	case r.network.state[wifiRadio] == 0:
		return r.labels.controls.wifiNeeded
	case r.network.connected == 0:
		return r.labels.controls.connectNeeded
	}
	return ""
}

var wingBuildID string

func wingVersion() string {
	if readerVersion != "0.0.0" {
		return readerVersion
	}
	if wingBuildID != "" {
		return wingBuildID
	}
	if build, ok := debug.ReadBuildInfo(); ok {
		for _, entry := range build.Settings {
			if entry.Key == "vcs.revision" && len(entry.Value) >= 8 {
				return entry.Value[:8]
			}
		}
	}
	return "0.1"
}

type deviceBluetooth struct {
	read  func(context.Context) (int, error)
	write func(context.Context, int) error
	value int
}

func (b *deviceBluetooth) refresh(ctx context.Context) {
	b.value = -1
	if value, err := b.read(ctx); err == nil && (value == 0 || value == 1) {
		b.value = value
	}
}

func (r *reader) paintBluetooth(canvas *image.Gray, pressed image.Rectangle) {
	available := r.bluetooth.value >= 0 && !r.airplane()
	paintSettingsSwitch(canvas, r.style, settingsBluetoothSwitch, r.labels.controls.bluetooth, iconBluetooth, r.bluetooth.value == 1 && available, available, pressed)
	if r.airplane() {
		paintSettingsText(canvas, r.style, r.labels.network.wifiInAirplane, margin, 491, right-margin)
	}
}

func (r *reader) changeBluetooth(ctx context.Context, area image.Rectangle) error {
	if r.bluetooth.value < 0 || r.airplane() {
		return nil
	}
	r.cancelQuickProbe()
	if err := r.confirmSetting(ctx, area); err != nil {
		return err
	}
	next := 1 - r.bluetooth.value
	err := r.bluetooth.write(ctx, next)
	r.bluetooth.value = waitForSettingState(ctx, next, func(ctx context.Context) int {
		r.bluetooth.refresh(ctx)
		return r.bluetooth.value
	})
	r.refreshVolume(ctx)
	r.settingsNotice = ""
	if r.bluetooth.value != next {
		log.Printf("ajustar Bluetooth: %v", err)
		r.settingsNotice = r.labels.network.failed
	}
	return r.show(ctx, false)
}

func movedBeyondQuickTap(start, end image.Point) bool {
	shift := end.Sub(start)
	return shift.X*shift.X+shift.Y*shift.Y > 36*36
}

func (r *reader) settingsGesture(ctx context.Context, start, end image.Point) (bool, error) {
	if r.touchLocked {
		return false, nil
	}
	shift := end.Sub(start)
	vertical := absSetting(shift.Y) > absSetting(shift.X)
	if r.settings == settingsClosed || r.settings == settingsQuick {
		fromHandle, toHandle := start.In(quickHandle), end.In(quickHandle)
		if fromHandle && r.settings == settingsClosed && vertical && shift.Y > 115 {
			return true, r.openQuick(ctx)
		}
		if fromHandle || toHandle {
			if !fromHandle || !toHandle || movedBeyondQuickTap(start, end) {
				return true, nil
			}
			return true, r.touchQuickHandle(ctx)
		}
		if r.settings == settingsClosed && !r.quickHandleUntil.IsZero() {
			return true, r.hideQuickHandle(ctx)
		}
	}
	if r.reading && r.settings == settingsClosed && start.Y >= bodyArea.Min.Y && start.Y < footerArea.Min.Y && !vertical && absSetting(shift.X) > 120 {
		direction := 1
		if shift.X > 0 {
			direction = -1
		}
		return true, r.turn(ctx, direction)
	}
	if r.settings == settingsQuick && r.quickVolumeOffset() != 0 && start.In(volumeTrack()) && !vertical && absSetting(shift.X) > 12 {
		r.cancelQuickProbe()
		return true, r.touchVolume(ctx, end)
	}
	if r.lighting == nil || r.lighting.level < 0 {
		return false, nil
	}
	var area image.Rectangle
	switch r.settings {
	case settingsQuick:
		area = quickLight
	case settingsLighting:
		area = lightLevelArea
	default:
		return false, nil
	}
	_, _, track := lightControls(area)
	if start.In(track) && absSetting(shift.X) > 12 {
		return true, r.changeLighting(ctx, image.Rectangle{}, frontlightLevel, sliderValue(track, end.X))
	}
	return false, nil
}
