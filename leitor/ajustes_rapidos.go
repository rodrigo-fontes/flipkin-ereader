package main

import (
	"context"
	"image"
	"image/color"
	"log"
	"runtime/debug"
	"strings"
	"sync"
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
	iconCover
	iconClock
	iconTouchLock
	iconSettings
	iconAccount
	iconLink
	iconClose
	iconLock
	iconShift
	iconErase
	iconCheck
	iconAlert
	iconInfo
	iconSearch
	iconRestore
	iconClearScreen
	iconScanAgain
)

var (
	quickHandle    = image.Rect(0, 0, width, 144)
	quickTab       = image.Rect(572, 24, 692, 64)
	quickPanel     = image.Rect(0, 0, width, 960)
	quickClose     = image.Rect(980, 40, right, 160)
	quickLight     = image.Rect(margin, 212, 768, 408)
	quickAuto      = image.Rect(784, 212, right, 408)
	quickWiFi      = image.Rect(margin, 464, 624, 604)
	quickAirplane  = image.Rect(640, 464, right, 604)
	quickSync      = image.Rect(margin, 660, 624, 780)
	quickSettings  = image.Rect(640, 660, right, 780)
	quickBluetooth = image.Rect(margin, 796, 624, 936)
	quickRotation  = image.Rect(640, 796, right, 936)

	quickPendingArea  = image.Rect(width/2-140, 0, width/2+140, bodyArea.Min.Y)
	readingQuickStrip = image.Rect(0, 0, width, bodyArea.Min.Y)
	readingQuickTab   = image.Rect(quickTab.Min.X-24, 0, quickTab.Max.X+24, readingQuickStrip.Max.Y)
)

func paintSettingsText(canvas *image.Gray, style *typography, text string, x, baseline, maxWidth int) {
	paintSettingsTextMax(canvas, style, text, x, baseline, maxWidth, 2)
}

func paintSettingsTextMax(canvas *image.Gray, style *typography, text string, x, baseline, maxWidth, maxRows int) int {
	lines := clippedLinesMax(style.detail, text, maxWidth, maxRows)
	for i, line := range lines {
		write(canvas, style.detail, x, baseline+i*46, line, ink)
	}
	return len(lines)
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
	paintSettingsSwitchDetail(canvas, style, area, title, icon, enabled, available, pressed, "")
}

func paintSettingsSwitchDetail(canvas *image.Gray, style *typography, area image.Rectangle, title string, icon settingsIcon, enabled, available bool, pressed image.Rectangle, detail string) {
	shade := muted
	if available {
		shade = plainAction(canvas, area, area == pressed)
	}
	x := paintSettingsRowIcon(canvas, area, icon, shade)
	y := area.Min.Y + (area.Dy()-56)/2
	toggle := image.Rect(area.Max.X-134, y, area.Max.X-14, y+56)
	titleBaseline := centeredBaseline(style.ui, area)
	if detail != "" {
		titleBaseline = area.Min.Y + 62
	}
	write(canvas, style.ui, x, titleBaseline, ellipsis(style.ui, title, toggle.Min.X-x-22), shade)
	if detail != "" {
		write(canvas, style.settingsDetail, x, area.Min.Y+106, ellipsis(style.settingsDetail, detail, toggle.Min.X-x-22), shade)
	}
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
	paintControlIcon(canvas, area, icon, shade)
}

func paintControlIcon(canvas *image.Gray, area image.Rectangle, icon settingsIcon, shade color.Gray) {
	if paintEditorialIcon(canvas, area, icon, shade) {
		return
	}
	center := area.Min.Add(image.Pt(area.Dx()/2, area.Dy()/2))
	stroke := func(points ...image.Point) {
		for i := 1; i < len(points); i++ {
			from, to := points[i-1], points[i]
			delta := to.Sub(from)
			steps := max(absSetting(delta.X), absSetting(delta.Y), 1)
			for j := 0; j <= steps; j++ {
				x, y := from.X+delta.X*j/steps, from.Y+delta.Y*j/steps
				point := center.Add(image.Pt(x*area.Dx()/72, y*area.Dy()/72))
				rect(canvas, image.Rectangle{Min: point.Sub(image.Pt(2, 2)), Max: point.Add(image.Pt(3, 3))}, shade)
			}
		}
	}
	p := image.Pt
	switch icon {
	case iconSearch:
		stroke(p(-23, -8), p(-20, -17), p(-10, -23), p(1, -23), p(10, -16), p(13, -5), p(10, 5), p(0, 12), p(-11, 11), p(-20, 5), p(-23, -8))
		stroke(p(8, 7), p(25, 25))
	case iconInfo:
		stroke(p(0, -30), p(20, -22), p(30, 0), p(20, 22), p(0, 30), p(-20, 22), p(-30, 0), p(-20, -22), p(0, -30))
		stroke(p(0, -13), p(0, -12))
		stroke(p(0, -2), p(0, 14))
	case iconAlert:
		stroke(p(-28, 24), p(0, -26), p(28, 24), p(-28, 24))
		stroke(p(0, -8), p(0, 6))
		stroke(p(0, 14), p(0, 15))
	case iconLock:
		stroke(p(-22, -4), p(22, -4), p(22, 27), p(-22, 27), p(-22, -4))
		stroke(p(-14, -4), p(-14, -19), p(-7, -27), p(7, -27), p(14, -19), p(14, -4))
		stroke(p(0, 8), p(0, 15))
	case iconShift:
		stroke(p(-26, 2), p(0, -25), p(26, 2), p(13, 2), p(13, 23), p(-13, 23), p(-13, 2), p(-26, 2))
	case iconErase:
		stroke(p(-30, 0), p(-12, -21), p(29, -21), p(29, 21), p(-12, 21), p(-30, 0))
		stroke(p(0, -9), p(17, 9))
		stroke(p(0, 9), p(17, -9))
	case iconClose:
		stroke(p(-22, -22), p(22, 22))
		stroke(p(-22, 22), p(22, -22))
	case iconLink:
		stroke(p(-3, -17), p(8, -27), p(21, -27), p(28, -20), p(28, -8), p(15, 5))
		stroke(p(3, 17), p(-8, 27), p(-21, 27), p(-28, 20), p(-28, 8), p(-15, -5))
		stroke(p(-10, 10), p(10, -10))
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
		stroke(p(-22, -28), p(15, -28), p(15, -8))
		stroke(p(-22, -28), p(-22, 25), p(-8, 25))
		stroke(p(0, 6), p(26, 6), p(26, 26), p(0, 26), p(0, 6))
		stroke(p(6, 6), p(6, -2), p(11, -6), p(16, -6), p(21, -2), p(21, 6))
	case iconCover:
		stroke(p(-21, -27), p(21, -27), p(21, 27), p(-21, 27), p(-21, -27))
		stroke(p(-13, -27), p(-13, 27))
		stroke(p(-4, -15), p(13, -15))
		stroke(p(-4, -6), p(7, -6))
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

const quickHandleDuration = 5 * time.Second

func (r *reader) paintQuickHandle(canvas *image.Gray) {
	if r.touchLocked || r.settings != settingsClosed && r.settings != settingsQuickPending {
		return
	}
	firstReadingHint := r.reading && r.readingQuickHint
	if r.settings == settingsClosed && r.quickHandleUntil.IsZero() && !firstReadingHint {
		return
	}
	g := r.screenGeometry()
	tab := g.topCenter(quickTab)
	roundedAction(canvas, tab, 20, ink)
	roundedAction(canvas, tab.Inset(3), 17, white)
	paintQuickChevron(canvas, tab, ink, false)
	if r.settings == settingsQuickPending {
		message := r.pairingText("Atualizando…", "Updating…", "Actualizando…")
		centeredText(canvas, r.style.settingsDetail, g.topCenter(quickPendingArea), message, 96, muted)
		return
	}
	if firstReadingHint {
		message := r.pairingText("Toque na alça para abrir os controles.", "Tap the handle to open the controls.", "Toca el control para abrir los ajustes.")
		centeredText(canvas, r.style.settingsDetail, g.strip(), message, 96, muted)
	}
}

func (r *reader) touchQuickHandle(ctx context.Context, point image.Point) error {
	if !r.quickHandleUntil.IsZero() || r.reading && r.readingQuickHint {
		if point.In(r.screenGeometry().topCenter(readingQuickTab)) {
			return r.openQuick(ctx)
		}
		return nil
	}
	if r.reading {
		r.readingQuickHint = !r.deviceOptions.QuickControlsOpened
	}
	r.quickHandleUntil = time.Now().Add(quickHandleDuration)
	if err := r.redrawArea(ctx, r.screenGeometry().strip()); err != nil {
		r.hideQuickHandle()
		return err
	}
	r.quickHandleUntil = time.Now().Add(quickHandleDuration)
	r.quickHandleRedraw = false
	return nil
}

func (r *reader) hideQuickHandle() {
	r.quickHandleUntil = time.Time{}
	r.readingQuickHint = false
}

func (r *reader) expireQuickHandle(ctx context.Context, now time.Time, redraw bool) error {
	if !r.quickHandleUntil.IsZero() && !now.Before(r.quickHandleUntil) {
		if r.reading {
			r.hideQuickHandle()
		} else {
			r.quickHandleUntil = time.Time{}
		}
		r.quickHandleRedraw = true
	}
	if !r.quickHandleRedraw || !redraw || r.settings != settingsClosed || r.touchLocked || r.shelfSearch != nil {
		return nil
	}
	if err := r.redrawArea(ctx, r.screenGeometry().strip()); err != nil {
		return err
	}
	r.quickHandleRedraw = false
	return nil
}

func paintQuickChevron(canvas *image.Gray, area image.Rectangle, shade color.Gray, up bool) {
	center := area.Min.X + area.Dx()/2
	top := area.Min.Y + (area.Dy()-16)/2
	for x := -12; x <= 12; x++ {
		offset := 12 - absSetting(x)
		if up {
			offset = 12 - offset
		}
		rect(canvas, image.Rect(center+x, top+offset, center+x+1, top+offset+4), shade)
	}
}

type regionDisplay interface {
	showRegion(context.Context, *image.Gray, image.Rectangle) error
}

func (r *reader) collapseQuick(ctx context.Context) error {
	r.cancelQuickProbe()
	r.hideQuickHandle()
	r.settings, r.settingsNotice = settingsClosed, ""
	r.syncFromQuick = false
	return r.show(ctx, true)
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
	var reads sync.WaitGroup
	if s.lighting != nil {
		reads.Add(1)
		go func() {
			defer reads.Done()
			s.lighting.refresh(ctx)
		}()
	}
	if s.bluetooth != nil || s.discoverBluetooth != nil {
		reads.Add(1)
		go func() {
			defer reads.Done()
			if s.bluetooth != nil {
				s.bluetooth.refresh(ctx)
			} else {
				s.bluetooth = s.discoverBluetooth(ctx)
			}
		}()
	}
	if s.network != nil {
		s.network.refresh(ctx)
	}
	if s.volume != nil {
		s.volume.refresh(ctx, s.network != nil && s.network.state[wirelessRadio] == 0)
	}
	reads.Wait()
}

func (r *reader) nowQuickSnapshot(snapshot quickDeviceSnapshot) bool {
	changed := r.lighting != nil && snapshot.lighting != nil && (r.lighting.level != snapshot.lighting.level || r.lighting.auto != snapshot.lighting.auto) ||
		r.network != nil && snapshot.network != nil && (r.network.state != snapshot.network.state || r.network.connected != snapshot.network.connected || r.network.connectedName != snapshot.network.connectedName) ||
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
	if r.settings == settingsQuickPending {
		r.settings = settingsClosed
		r.hideQuickHandle()
	}
}

func (r *reader) finishQuickProbe(ctx context.Context, snapshot quickDeviceSnapshot, redraw bool) error {
	opening := r.settings == settingsQuickPending && snapshot.target == settingsQuick
	r.cancelQuickProbe()
	if opening && redraw {
		r.settings = settingsQuick
	}
	if r.settings != snapshot.target {
		return nil
	}
	switch snapshot.target {
	case settingsReady, settingsQuick:
		aboutChanged := false
		if snapshot.target == settingsReady {
			aboutChanged = r.deviceBattery != snapshot.batteryLevel || r.deviceStorageLabel != snapshot.storage
			r.deviceBattery, r.deviceStorageLabel = snapshot.batteryLevel, snapshot.storage
		}
		if r.lightWrites.pending != nil || r.lightWrites.running != nil {
			snapshot.lighting = r.lighting
		}
		if r.wifiRadioBusy {
			snapshot.network = r.network
		}
		if (r.nowQuickSnapshot(snapshot) || aboutChanged || opening) && redraw {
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
	case settingsAutoSync, settingsDisconnectAccount, settingsHighlight:
		before := r.onlineBlock()
		if !r.wifiRadioBusy {
			r.network = snapshot.network
		}
		if redraw && snapshot.target == settingsAutoSync {
			r.startAccountProfile(ctx)
		}
		if redraw && before != r.onlineBlock() {
			return r.show(ctx, false)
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
		case settingsNetwork, settingsAutoSync, settingsDisconnectAccount, settingsHighlight:
			if snapshot.network != nil {
				snapshot.network.refresh(ctx)
			}
		case settingsReady, settingsAbout:
			if target == settingsReady {
				if snapshot.network != nil && snapshot.network.read != nil {
					snapshot.network.refresh(ctx)
				}
				if snapshot.lighting != nil && snapshot.lighting.read != nil {
					snapshot.lighting.refresh(ctx)
				}
			}
			if battery != nil {
				snapshot.batteryLevel = battery(ctx)
			}
			if target == settingsAbout && health != nil && ctx.Err() == nil {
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
	if target == settingsQuick {
		r.settings = settingsQuickPending
		area := r.screenGeometry().topCenter(quickPendingArea)
		if r.reading && r.readingQuickHint {
			area = r.screenGeometry().strip()
		}
		if err := r.redrawArea(ctx, area); err != nil {
			r.cancelQuickProbe()
			return err
		}
	} else if err := r.show(ctx, false); err != nil {
		return err
	}
	results := make(chan quickDeviceSnapshot, 1)
	if target != settingsQuick {
		background, cancel := context.WithCancel(ctx)
		r.quickProbe, r.quickProbeCancel = results, cancel
		go func() { read(background); results <- snapshot }()
		return nil
	}
	background, cancel := context.WithTimeout(ctx, 2*time.Second)
	r.quickProbe, r.quickProbeCancel = results, cancel
	cached := r.quickSnapshot()
	cached.target = settingsQuick
	if cached.network != nil {
		cached.network.connected, cached.network.connectedName = -1, ""
	}
	go func() {
		measured := make(chan quickDeviceSnapshot, 1)
		go func() { read(background); measured <- snapshot }()
		select {
		case current := <-measured:
			if background.Err() == nil {
				results <- current
				return
			}
		case <-background.Done():
		}
		results <- cached
	}()
	return nil
}

func (r *reader) openQuick(ctx context.Context) error {
	r.refreshAccount()
	r.settings, r.settingsNotice = settingsQuick, r.manualSyncNotice
	r.manualSyncNotice = ""
	return r.startSettingsProbe(ctx, settingsQuick)
}

func (r *reader) quickActions() (panel, sync, settings, text image.Rectangle) {
	offset := r.quickVolumeOffset()
	panel = quickPanel
	panel.Max.Y += offset
	if !r.quickFinishArea().Empty() {
		panel.Max.Y += 140
	}
	if !r.reading {
		panel.Max.Y += 56
	}
	panel.Max.Y += 156
	sync, settings = quickSync, quickSettings
	if r.reading {
		sync.Max.X = 432
		text = image.Rect(448, 660, 816, 780)
		settings.Min.X = 832
	}
	shift := image.Pt(0, offset)
	return panel, sync.Add(shift), settings.Add(shift), text.Add(shift)
}

func quickGripArea(panel image.Rectangle) image.Rectangle {
	return image.Rect(quickTab.Min.X, panel.Max.Y-6, quickTab.Max.X, panel.Max.Y+100)
}

func (r *reader) quickSyncAvailable() bool {
	return r.syncAvailable() && (r.testSync != nil || r.onlineBlock() == "") &&
		(!r.reading || r.integrationSync == nil || r.sessionBookLinked())
}

func (r *reader) quickNotice() string {
	if r.settings == settingsSyncing || r.manualSync != nil {
		return r.labels.syncing
	}
	if r.accountDevice().Revoked {
		return r.revokedMessage()
	}
	if r.settingsNotice == "" {
		if r.needsPairing() {
			return r.pairingText("Para sincronizar, pareie o Reader em Ajustes → Conta FlipKin.", "To sync, pair the Reader in Settings → FlipKin account.", "Para sincronizar, empareja el Reader en Ajustes → Cuenta FlipKin.")
		}
		if !r.syncAvailable() {
			return r.labels.controls.syncUnavailable
		}
		if r.reading {
			if lines := r.editionLinkLines(); len(lines) > 1 {
				return strings.Join(lines, ". ")
			}
		}
		if notice := r.onlineBlock(); notice != "" && r.testSync == nil {
			return notice
		}
		if stamp := r.accountDevice().LastSyncAt; stamp != "" {
			prefix := r.pairingText("Última sincronização", "Last sync", "Última sincronización")
			return prefix + ": " + accountDate(r.labels, stamp)
		}
	}
	return r.settingsNotice
}

func (r *reader) quickDetailsArea() image.Rectangle {
	if len(wrap(r.style.settingsDetail, r.quickNotice(), right-136)) <= 3 {
		return image.Rectangle{}
	}
	offset := r.quickVolumeOffset() + 156
	if !r.quickFinishArea().Empty() {
		offset += 140
	}
	return image.Rect(1010, 808+offset, right, 914+offset)
}

func (r *reader) quickCanvas(pressed image.Rectangle) *image.Gray {
	style, labels := r.style, r.labels
	panel, syncArea, settingsArea, textArea := r.quickActions()
	grip := quickGripArea(panel)
	var canvas *image.Gray
	if readerFeatureLandscape && r.reading && r.readingOptions.Landscape {
		canvas = blank()
	} else if r.reading {
		canvas = r.readingCanvasBelow(false, panel.Max.Y+44)
	} else {
		canvas = r.baseCanvas()
	}
	rect(canvas, panel, white)
	rect(canvas, image.Rect(0, panel.Max.Y-6, width, panel.Max.Y), ink)
	pull := image.Rect(grip.Min.X, grip.Min.Y, grip.Max.X, grip.Min.Y+44)
	roundedAction(canvas, pull, 20, ink)
	rect(canvas, image.Rect(pull.Min.X, pull.Min.Y, pull.Max.X, pull.Min.Y+20), ink)
	paintQuickChevron(canvas, pull, white, true)

	write(canvas, style.shelfHeading, margin, 117, r.pairingText("Controles rápidos", "Quick controls", "Controles rápidos"), ink)
	nightLabel := r.pairingText("Noite", "Night", "Noche")
	if r.nightWork != nil {
		centeredButtonState(canvas, style.settingsDetail, quickNight, r.adjustingText(), buttonDisabled)
	} else if r.deviceOptions.Night != nil {
		selectedButton(canvas, style.ui, quickNight, nightLabel, pressed == quickNight)
	} else {
		centeredButton(canvas, style.ui, quickNight, nightLabel, pressed == quickNight)
	}
	r.paintQuickButton(canvas, quickClose, r.pairingText("Fechar", "Close", "Cerrar"), iconClose, false, buttonPressState(pressed == quickClose))
	write(canvas, style.groupLabel, margin, 201, r.pairingText("LUZ", "LIGHT", "LUZ"), muted)
	r.paintLightLevel(canvas, quickLight, pressed)
	auto := -1
	if r.lighting != nil {
		auto = r.lighting.auto
	}
	shade := lightButtons.paint(canvas, quickAuto, buttonPressState(quickAuto == pressed))
	paintControlIcon(canvas, image.Rect(804, 232, 852, 280), iconLight, shade)
	autoLabel := r.pairingText(labels.lighting.auto, "Auto brightness", labels.lighting.auto)
	write(canvas, style.ui, 868, 265, autoLabel, shade)
	paintQuickSwitch(canvas, image.Rect(804, 320, 908, 376), auto == 1, auto >= 0, shade)
	write(canvas, style.settingsDetail, 928, 354, r.settingState(auto >= 0, auto == 1), shade)

	air := r.airplane()
	airKnown := r.network != nil && r.network.state[wirelessRadio] >= 0
	write(canvas, style.groupLabel, margin, 449, r.pairingText("CONEXÃO", "CONNECTION", "CONEXIÓN"), muted)
	wifiState := r.wifiLabel()
	if air {
		wifiState = r.pairingText("Desative o modo avião", "Turn off airplane mode", "Desactiva el modo avión")
	}
	if r.wifiRadioBusy && r.wifiRadioAdjusting == wifiRadio {
		wifiState = r.adjustingText()
	}
	r.paintQuickNetworkTile(canvas, quickWiFi, labels.network.wifi, wifiState, iconWiFi, air, false, false, r.wifiRadioBusy, pressed)
	airplaneState := r.settingState(airKnown, air)
	if r.wifiRadioBusy && r.wifiRadioAdjusting == wirelessRadio {
		airplaneState = r.adjustingText()
	}
	r.paintQuickNetworkTile(canvas, quickAirplane, labels.network.airplane, airplaneState, iconAirplane, false, airKnown, air, r.wifiRadioBusy, pressed)
	if r.quickVolumeOffset() != 0 {
		r.paintQuickVolume(canvas, pressed)
	}
	write(canvas, style.groupLabel, margin, syncArea.Min.Y-15, r.pairingText("AÇÕES", "ACTIONS", "ACCIONES"), muted)
	syncLabel, syncIcon := labels.sync, iconSync
	syncState := buttonDisabled
	if r.quickSyncAvailable() {
		syncState = buttonPressState(pressed == syncArea)
	}
	if r.settings == settingsSyncing || r.manualSync != nil {
		syncLabel = labels.syncing
		syncState = buttonDisabled
		if r.manualSync != nil && !r.manualSyncCancelled {
			syncLabel, syncIcon = labels.cancel, iconClose
			syncState = buttonPressState(pressed == syncArea)
		}
	}
	r.paintQuickButton(canvas, syncArea, syncLabel, syncIcon, false, syncState)
	r.paintQuickButton(canvas, settingsArea, labels.settingsTitle, iconSettings, true, buttonPressState(pressed == settingsArea))
	if r.reading {
		r.paintQuickButton(canvas, textArea, r.pairingText("Texto", "Text", "Texto"), iconReading, true, buttonPressState(pressed == textArea))
	}

	shift := image.Pt(0, r.quickVolumeOffset())
	rotationArea := quickRotation.Add(shift)
	locked := r.deviceOptions.PortraitLock
	r.paintQuickNetworkTile(canvas, rotationArea, r.pairingText("Travar rotação", "Lock rotation", "Bloquear giro"),
		r.settingState(true, locked), iconOrientation, false, true, locked, false, pressed)
	noticeY := rotationArea.Max.Y + 18
	if r.bluetooth != nil {
		area := quickBluetooth.Add(shift)
		known := r.bluetooth.value >= 0 && !air
		enabled := known && r.bluetooth.value == 1
		status := r.settingState(known, enabled)
		if air {
			status = r.pairingText("Modo avião ligado", "Airplane mode on", "Modo avión activo")
		}
		r.paintQuickNetworkTile(canvas, area, labels.controls.bluetooth, status, iconBluetooth, false, known, enabled, false, pressed)
	}
	if area := r.quickFinishArea(); !area.Empty() {
		r.paintQuickButton(canvas, area, r.finishConfirmLabel(), iconCheck, true, buttonPressState(pressed == area))
		noticeY += 140
	}
	if notice := r.quickNotice(); notice != "" {
		icon := iconClock
		if r.reading && r.settingsNotice == "" && r.manualSync == nil && r.settings != settingsSyncing && len(r.editionLinkLines()) > 1 {
			icon = iconReading
		}
		paintControlIcon(canvas, image.Rect(margin, noticeY, margin+56, noticeY+56), icon, ink)
		details := r.quickDetailsArea()
		textRight := right
		if !details.Empty() {
			textRight = details.Min.X - 16
			centeredButton(canvas, style.settingsDetail, details, r.pairingText("Detalhes", "Details", "Detalles"), pressed == details)
		}
		lines := wrap(style.settingsDetail, notice, textRight-136)
		for i, row := range lines[:min(3, len(lines))] {
			write(canvas, style.settingsDetail, 136, noticeY+30+i*42, row.text, ink)
		}
	}
	return canvas
}

func (r *reader) paintQuickButton(canvas *image.Gray, area image.Rectangle, label string, icon settingsIcon, opens bool, state buttonState) {
	style := r.style
	paint := lightButtons.paint
	if icon == iconSync || icon == iconLink {
		paint = lightButtons.paintPrimary
	}
	shade := paint(canvas, area, state)
	iconWidth, gap := 56, buttonIconGap
	if area == quickClose {
		iconWidth, gap = 40, 12
	}
	face := style.action
	if area == quickClose {
		face = style.ui
	}
	extra := iconWidth + gap
	if opens {
		extra += 40 + gap
	}
	label = ellipsis(face, label, area.Dx()-extra-16)
	x := area.Min.X + (area.Dx()-extra-measure(face, label))/2
	center := area.Min.Y + area.Dy()/2
	if icon == iconReading {
		write(canvas, style.action, x, centeredBaseline(style.action, area), "Aa", shade)
	} else {
		paintControlIcon(canvas, image.Rect(x, center-iconWidth/2, x+iconWidth, center+iconWidth/2), icon, shade)
	}
	x += iconWidth + gap
	write(canvas, face, x, centeredBaseline(face, area), label, shade)
	if opens {
		arrow(canvas, x+measure(face, label)+gap+4, center-10, false, shade, 3)
	}
}

func paintQuickSwitch(canvas *image.Gray, area image.Rectangle, on, known bool, shade color.Gray) {
	if !known {
		shade = rule
	}
	rect(canvas, area, shade)
	track, pin := white, shade
	x := area.Min.X + 12
	if on {
		track, pin = shade, white
		x = area.Max.X - 44
	}
	rect(canvas, area.Inset(3), track)
	rect(canvas, image.Rect(x, area.Min.Y+12, x+32, area.Max.Y-12), pin)
}

func centeredText(canvas *image.Gray, face font.Face, area image.Rectangle, text string, baseline int, shade color.Gray) {
	write(canvas, face, area.Min.X+(area.Dx()-measure(face, text))/2, baseline, text, shade)
}

func (r *reader) adjustingText() string {
	return r.pairingText("Ajustando…", "Adjusting…", "Ajustando…")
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

func (r *reader) paintQuickNetworkTile(canvas *image.Gray, area image.Rectangle, title, state string, icon settingsIcon, hideArrow, known, on, busy bool, pressed image.Rectangle) {
	style := r.style
	button := buttonPressState(pressed == area)
	if busy || (icon == iconBluetooth && !known) {
		button = buttonDisabled
	}
	shade := lightButtons.paint(canvas, area, button)
	iconTop := area.Min.Y + (area.Dy()-56)/2
	paintControlIcon(canvas, image.Rect(area.Min.X+20, iconTop, area.Min.X+76, iconTop+56), icon, shade)
	x, end := area.Min.X+96, area.Max.X-20
	center := area.Min.Y + area.Dy()/2
	switch {
	case icon != iconWiFi:
		toggle := image.Rect(area.Max.X-124, center-28, area.Max.X-20, center+28)
		paintQuickSwitch(canvas, toggle, on, known, shade)
		end = toggle.Min.X - 8
	case !hideArrow:
		arrow(canvas, area.Max.X-60, center-10, false, shade, 3)
		end = area.Max.X - 70
	}
	write(canvas, style.ui, x, area.Min.Y+53, ellipsis(style.ui, title, end-x), shade)
	write(canvas, style.settingsDetail, x, area.Min.Y+95, ellipsis(style.settingsDetail, state, end-x), shade)
}

func (r *reader) touchQuick(ctx context.Context, point image.Point) error {
	panel, syncArea, settingsArea, textArea := r.quickActions()
	rotationArea := quickRotation.Add(image.Pt(0, r.quickVolumeOffset()))
	switch {
	case point.In(quickClose), point.In(quickGripArea(panel)), !point.In(panel):
		return r.collapseQuick(ctx)
	case point.In(r.quickFinishArea()):
		r.cancelQuickProbe()
		if err := r.confirmSetting(ctx, r.quickFinishArea()); err != nil {
			return err
		}
		return r.openBookFinish(ctx)
	case point.In(quickNight):
		return r.toggleNight(ctx)
	case point.In(rotationArea):
		options := r.deviceOptions
		options.PortraitLock = !options.PortraitLock
		if err := r.setDeviceOptions(options); err != nil {
			r.settingsNotice = r.labels.readingControls.failed
			return r.show(ctx, false)
		}
		return r.redrawArea(ctx, rotationArea)
	case point.In(r.quickDetailsArea()):
		r.cancelQuickProbe()
		r.accountDetailsBack = settingsQuick
		r.settings = settingsQuickDetails
		return r.show(ctx, false)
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
			if r.manualSyncCancelled {
				return nil
			}
			r.cancelManualSync()
			return r.show(ctx, false)
		}
		if !r.quickSyncAvailable() {
			return nil
		}
		r.cancelQuickProbe()
		if err := r.confirmSetting(ctx, syncArea); err != nil {
			return err
		}
		if _, native := r.panel.(regionDisplay); !native {
			if notice := r.syncBlock(ctx); notice != "" {
				r.settingsNotice = notice
				return r.show(ctx, false)
			}
		}
		r.captureReading()
		return r.syncFromSettings(ctx)
	case point.In(quickWiFi):
		if r.wifiRadioBusy {
			return nil
		}
		if r.network != nil && r.network.state == [2]int{1, 1} && r.network.scan != nil {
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
	if r.testSync != nil {
		return ""
	}
	if r.network != nil {
		r.network.refresh(ctx)
	}
	return r.onlineBlock()
}

var readerBuildID string

func displayedReaderVersion() string {
	if readerVersion != "0.0.0" {
		return readerVersion
	}
	if readerBuildID != "" {
		return readerBuildID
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
	if r.settings == settingsClosed && r.shelfSearch == nil {
		area := quickHandle
		if r.reading {
			area = r.screenGeometry().strip()
		}
		if !r.reading && start.In(area) && vertical && shift.Y > 115 {
			return true, r.openQuick(ctx)
		}
		if (start.In(area) || end.In(area)) && movedBeyondQuickTap(start, end) {
			return true, nil
		}
	}
	if r.settings == settingsQuick || r.settings == settingsSyncing && r.syncFromQuick {
		panel, _, _, _ := r.quickActions()
		if start.In(quickGripArea(panel)) && vertical && shift.Y < -36 {
			return true, r.collapseQuick(ctx)
		}
	}
	if r.reading && r.settings == settingsClosed && start.Y >= bodyArea.Min.Y && start.Y < r.screenGeometry().footerTop() && !vertical && absSetting(shift.X) > 120 {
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
