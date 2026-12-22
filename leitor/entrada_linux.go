package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	evSync = 0
	evKey  = 1
	evAbs  = 3

	keyForward  = 104
	keyBack     = 109
	keyPower    = 116
	buttonTouch = 330
	absX        = 0
	absY        = 1
	absPressure = 24
	absSlot     = 47
	absMTX      = 53
	absMTY      = 54
	absTracking = 57
	synReport   = 0
	synDropped  = 3
	ioctlGrab   = 0x40044590
)

type inputEvent struct {
	enqueuedAt   time.Time
	key          uint16
	tap          *image.Point
	rawTouch     *touchInfo
	touchDown    bool
	touchMove    bool
	touchDragged bool
	touchLost    bool
	orientation  string
	err          error
}

type axis struct{ minimum, maximum int32 }
type touchInfo struct{ x, y axis }

type device struct {
	file          *os.File
	touch         *touchInfo
	multitouch    bool
	pageKeys      bool
	power         bool
	accelerometer bool
}

func inputDevices() ([]device, error) {
	nodes, err := filepath.Glob("/dev/input/event*")
	if err != nil {
		return nil, err
	}
	var devices []device
	var hasTouch, hasKeys bool
	for _, node := range nodes {
		dev, err := inspectDevice(node)
		if err != nil {
			log.Printf("entrada %s: %v", node, err)
			continue
		}
		if dev.touch == nil && !dev.pageKeys && !dev.power && !dev.accelerometer {
			dev.file.Close()
			continue
		}
		devices = append(devices, dev)
		hasTouch = hasTouch || dev.touch != nil
		hasKeys = hasKeys || dev.pageKeys
	}
	if !hasTouch || !hasKeys {
		for _, dev := range devices {
			dev.file.Close()
		}
		return nil, fmt.Errorf("entradas do Oasis indisponíveis (toque=%t, páginas=%t)", hasTouch, hasKeys)
	}
	for _, dev := range devices {
		// Não bloqueia o botão Power nem o acelerômetro do firmware.
		if dev.touch != nil || (dev.pageKeys && !dev.power) {
			if err := ioctl(dev.file.Fd(), ioctlGrab, 1); err != nil {
				for _, opened := range devices {
					opened.file.Close()
				}
				return nil, fmt.Errorf("reservar %s: %w", dev.file.Name(), err)
			}
		}
		log.Printf("entrada %s toque=%v páginas=%t power=%t acelerômetro=%t", dev.file.Name(), dev.touch, dev.pageKeys, dev.power, dev.accelerometer)
	}
	return devices, nil
}

func inspectDevice(node string) (device, error) {
	file, err := os.OpenFile(node, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return device{}, err
	}
	dev := device{file: file}
	defer func() {
		if err != nil {
			file.Close()
		}
	}()
	keys, err := eventBits(file, evKey, 96)
	if err != nil {
		return device{}, err
	}
	absolute, err := eventBits(file, evAbs, 8)
	if err != nil {
		return device{}, err
	}
	dev.pageKeys = bit(keys, keyForward) && bit(keys, keyBack)
	dev.power = bit(keys, keyPower)

	name := make([]byte, 128)
	if readInput(file, 0x06, name) == nil {
		normalized := strings.ToLower(strings.TrimRight(string(name), "\x00"))
		dev.accelerometer = bit(absolute, absPressure) && (strings.Contains(normalized, "accel") ||
			strings.Contains(normalized, "bma") || strings.Contains(normalized, "gsensor"))
	}

	x, y := absX, absY
	dev.multitouch = bit(absolute, absMTX) && bit(absolute, absMTY)
	if dev.multitouch {
		x, y = absMTX, absMTY
	} else if !bit(keys, buttonTouch) || !bit(absolute, x) || !bit(absolute, y) {
		return dev, nil
	}
	dev.touch = new(touchInfo)
	dev.touch.x, err = axisLimits(file, x)
	if err != nil {
		return device{}, err
	}
	dev.touch.y, err = axisLimits(file, y)
	return dev, err
}

func eventBits(file *os.File, event, length int) ([]byte, error) {
	bits := make([]byte, length)
	return bits, readInput(file, 0x20+event, bits)
}

func bit(bitmap []byte, index int) bool {
	return bitmap[index/8]&(1<<(index%8)) != 0
}

func axisLimits(file *os.File, code int) (axis, error) {
	buffer := make([]byte, 24)
	err := readInput(file, 0x40+code, buffer)
	a := axis{int32(binary.LittleEndian.Uint32(buffer[4:])), int32(binary.LittleEndian.Uint32(buffer[8:]))}
	if err == nil && a.minimum >= a.maximum {
		err = errors.New("eixo de toque inválido")
	}
	return a, err
}

func portraitFromInput(value int32) string {
	switch value {
	case 15:
		return "U"
	case 16:
		return "D"
	default:
		return ""
	}
}

func physicalPortrait(devices []device) string {
	var buffer [24]byte
	for _, dev := range devices {
		if dev.accelerometer && readInput(dev.file, 0x40+absPressure, buffer[:]) == nil {
			if orientation := portraitFromInput(int32(binary.LittleEndian.Uint32(buffer[:4]))); orientation != "" {
				return orientation
			}
		}
	}
	return ""
}

func readInput(file *os.File, number int, buffer []byte) error {
	code := uintptr(0x80004500) | uintptr(len(buffer))<<16 | uintptr(number)
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), code, uintptr(unsafe.Pointer(&buffer[0])))
	if errno != 0 {
		return errno
	}
	return nil
}

func ioctl(fd, code, arg uintptr) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, code, arg)
	if errno != 0 {
		return errno
	}
	return nil
}

func (dev device) events(done <-chan struct{}, output chan<- inputEvent) {
	send := func(event inputEvent) {
		event.enqueuedAt = time.Now()
		select {
		case output <- event:
		case <-done:
		}
	}

	timeBytes := int(unsafe.Sizeof(syscall.Timeval{}))
	buf := make([]byte, timeBytes+8)
	var touch touchState
	var lastMove time.Time
	for {
		select {
		case <-done:
			return
		default:
		}
		if _, err := io.ReadFull(dev.file, buf); err != nil {
			send(inputEvent{err: fmt.Errorf("%s: %w", dev.file.Name(), err)})
			return
		}
		kind := binary.LittleEndian.Uint16(buf[timeBytes:])
		code := binary.LittleEndian.Uint16(buf[timeBytes+2:])
		value := int32(binary.LittleEndian.Uint32(buf[timeBytes+4:]))
		if kind == evKey && value == 1 && ((dev.pageKeys && (code == keyForward || code == keyBack)) || (dev.power && code == keyPower)) {
			send(inputEvent{key: code})
		}
		if dev.accelerometer && kind == evAbs && code == absPressure {
			if orientation := portraitFromInput(value); orientation != "" {
				send(inputEvent{orientation: orientation})
			}
		}
		if dev.touch != nil {
			firstDrag := false
			if kind == evSync && code == synReport && touch.pressSent && !touch.dragged {
				start := logicalTouch(touch.pressAt, *dev.touch, "U")
				at := logicalTouch(touch.point, *dev.touch, "U")
				touch.dragged = movedBeyondQuickTap(start, at)
				firstDrag = touch.dragged
			}
			if tap := touch.update(kind, code, value, dev.multitouch); tap != nil {
				send(inputEvent{tap: tap, rawTouch: dev.touch, touchDragged: touch.dragged})
			} else if kind == evSync && code == synReport {
				if point := touch.pressPoint(); point != nil {
					send(inputEvent{tap: point, rawTouch: dev.touch, touchDown: true})
				} else if touch.down && touch.pressSent {
					origin := logicalTouch(touch.moveAt, *dev.touch, "U")
					point := logicalTouch(touch.point, *dev.touch, "U")
					if firstDrag || movedForHighlight(origin, point) && len(output) == 0 && time.Since(lastMove) >= 90*time.Millisecond {
						// Preserve a primeira saída da tolerância de deslize. Os
						// demais pontos podem esperar um quadro livre no e-ink.
						touch.moveAt = touch.point
						lastMove = time.Now()
						point := touch.point
						send(inputEvent{tap: &point, rawTouch: dev.touch, touchMove: true})
					}
				}
			} else if kind == evSync && code == synDropped {
				send(inputEvent{touchLost: true})
			}
		}
	}
}

type touchState struct {
	slot      int32
	point     image.Point
	haveX     bool
	haveY     bool
	down      bool
	released  bool
	pressSent bool
	pressAt   image.Point
	moveAt    image.Point
	dragged   bool
}

func (t *touchState) update(kind, code uint16, value int32, multi bool) *image.Point {
	switch {
	case kind == evSync && code == synDropped:
		*t = touchState{}
	case kind == evSync && code == synReport:
		if t.released {
			t.released = false
			if t.haveX && t.haveY {
				point := t.point
				return &point
			}
		}
	case kind == evAbs && code == absSlot:
		t.slot = value
	case kind == evKey && code == buttonTouch && !multi:
		t.contact(value != 0)
	case kind == evAbs && t.slot == 0:
		switch {
		case multi && code == absTracking:
			t.contact(value >= 0)
		case (multi && code == absMTX) || (!multi && code == absX):
			t.point.X, t.haveX = int(value), true
		case (multi && code == absMTY) || (!multi && code == absY):
			t.point.Y, t.haveY = int(value), true
		}
	}
	return nil
}

func (t *touchState) pressPoint() *image.Point {
	if !t.down || t.pressSent || !t.haveX || !t.haveY {
		return nil
	}
	t.pressSent = true
	t.pressAt, t.moveAt = t.point, t.point
	point := t.point
	return &point
}

func (t *touchState) contact(down bool) {
	if down && !t.down {
		t.haveX, t.haveY, t.released = false, false, false
		t.pressSent, t.dragged = false, false
	}
	if !down && t.down {
		t.released = true
	}
	t.down = down
}
