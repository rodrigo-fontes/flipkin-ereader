package main

import "image"

const (
	keyForward = 104
	keyBack    = 109
)

type axis struct{ minimum, maximum int32 }
type touchInfo struct{ x, y axis }

func pageDirection(key uint16, orientation string) int {
	if (key == keyForward) != (orientation == "D") {
		return 1
	}
	return -1
}

func logicalTouch(raw image.Point, limits touchInfo, orientation string) image.Point {
	x := normalize(raw.X, limits.x, width)
	y := normalize(raw.Y, limits.y, height)
	if limits.x.maximum-limits.x.minimum > limits.y.maximum-limits.y.minimum {
		x, y = normalize(raw.Y, limits.y, width), normalize(raw.X, limits.x, height)
	}
	if orientation == "D" {
		x, y = width-1-x, height-1-y
	}
	return image.Pt(x, y)
}

func normalize(value int, limits axis, size int) int {
	return max(0, min(size-1, (value-int(limits.minimum))*(size-1)/int(limits.maximum-limits.minimum)))
}
