package main

import (
	"image"
	"strings"
	"unicode/utf8"
)

type keyboard struct {
	upper, symbols bool
}

var (
	keyboardInput  = image.Rect(margin, 336, right, 456)
	keyboardArea   = image.Rect(margin, 580, right, 1172)
	keyboardSubmit = image.Rect(margin, 1196, right, 1316)
	keyShift       = image.Rect(margin, 940, 229, 1052)
	keyErase       = image.Rect(1035, 940, right, 1052)
	keySymbols     = image.Rect(margin, 1060, 344, 1172)
	keySpace       = image.Rect(352, 1060, right, 1172)
)

func (k keyboard) keys(visit func(string, image.Rectangle)) {
	rows := [4]string{"1234567890", "qwertyuiop", "asdfghjkl", "zxcvbnm"}
	starts := [4]int{margin, margin, margin + 57, margin + 173}
	if k.symbols {
		rows = [4]string{"!@#$%^&*()", "-_=+[]{}\\|", ";:'\",.<>/?", "`~"}
		starts[2] = margin
	}
	for i, row := range rows {
		if k.upper && !k.symbols {
			row = strings.ToUpper(row)
		}
		for j, key := range row {
			x, y := starts[i]+j*114, 580+i*120
			visit(string(key), image.Rect(x, y, x+106, y+112))
		}
	}
}

func (k keyboard) keyAt(p image.Point) (image.Rectangle, byte) {
	for _, area := range []image.Rectangle{keySymbols, keyErase, keySpace, keyShift} {
		if p.In(area) && !(area == keyShift && k.symbols) {
			return area, 0
		}
	}
	var hit image.Rectangle
	var char byte
	k.keys(func(key string, area image.Rectangle) {
		if p.In(area) {
			hit, char = area, key[0]
		}
	})
	return hit, char
}

func (k keyboard) paint(canvas *image.Gray, style *typography, space string, pressed image.Rectangle) {
	k.keys(func(key string, area image.Rectangle) {
		if area.Overlaps(canvas.Bounds()) {
			centeredButton(canvas, style.action, area, key, area == pressed)
		}
	})
	mode := "#+="
	if k.symbols {
		mode = "abc"
	}
	centeredButton(canvas, style.action, keySymbols, mode, keySymbols == pressed)
	centeredButton(canvas, style.ui, keySpace, space, keySpace == pressed)
	for _, key := range []struct {
		area image.Rectangle
		icon settingsIcon
	}{{keyShift, iconShift}, {keyErase, iconErase}} {
		active := key.area == keyShift && k.upper && !k.symbols
		shade := lightButtons.paint(canvas, key.area, buttonReady)
		if active != (pressed == key.area) {
			rect(canvas, key.area, ink)
			shade = white
		}
		if key.area == keyShift && k.symbols {
			shade = muted
		}
		center := key.area.Min.Add(key.area.Size().Div(2))
		paintControlIcon(canvas, image.Rect(-28, -28, 28, 28).Add(center), key.icon, shade)
	}
}

func paintIconAction(canvas *image.Gray, style *typography, area image.Rectangle, label string, icon settingsIcon, pressed bool) {
	face := style.ui
	shade := lightButtons.paint(canvas, area, buttonPressState(pressed))
	if icon == iconSearch {
		face = style.action
		shade = lightButtons.paintPrimary(canvas, area, buttonPressState(pressed))
	}
	const iconSize = 48
	extra := iconSize + buttonIconGap
	label = ellipsis(face, label, area.Dx()-extra-48)
	x := area.Min.X + (area.Dx()-measure(face, label)-extra)/2
	y := area.Min.Y + (area.Dy()-iconSize)/2
	paintControlIcon(canvas, image.Rect(x, y, x+iconSize, y+iconSize), icon, shade)
	write(canvas, face, x+extra, centeredBaseline(face, area), label, shade)
}

func paintInputValue(canvas *image.Gray, style *typography, text string, x int) {
	write(canvas, style.action, x, centeredBaseline(style.action, keyboardInput), text, ink)
	cursor := x + measure(style.action, text) + 6
	rect(canvas, image.Rect(cursor, 370, cursor+4, 422), ink)
}

func (k *keyboard) edit(point image.Point, text *string, limit int) bool {
	key, char := k.keyAt(point)
	switch key {
	case keyErase:
		_, size := utf8.DecodeLastRuneInString(*text)
		*text = (*text)[:len(*text)-size]
	case keyShift:
		k.upper = !k.upper
	case keySymbols:
		k.symbols = !k.symbols
	default:
		if key == keySpace {
			char = ' '
		}
		if char == 0 || len(*text) >= limit {
			return false
		}
		*text += string(char)
	}
	return true
}
