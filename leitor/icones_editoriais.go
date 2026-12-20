package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"
)

var editorialIconPaths = map[settingsIcon][]iconPath{
	iconSync:        {iconArc(32, 32, 19, 199, 333), iconPoints(49, 12, 49, 23, 39, 23), iconArc(32, 32, 19, 19, 153), iconPoints(15, 52, 15, 41, 25, 41)},
	iconRestart:     {iconArc(32, 35, 20, -44, 224), iconPoints(32, 9, 32, 30)},
	iconRestore:     {iconArc(32, 32, 20, 220, 532), iconPoints(12, 18, 12, 31, 24, 31), iconPoints(32, 32, 32, 32)},
	iconClearScreen: {iconPoints(39, 12, 10, 12, 10, 52, 54, 52, 54, 33), iconSparkle(47, 20, 9), iconSparkle(34, 33, 5)},
	iconScanAgain:   {iconArc(26, 29, 13, 0, 360), iconPoints(35, 38, 48, 51), iconArc(45, 17, 9, 205, 370), iconPoints(54, 10, 54, 19, 46, 19)},
	iconCheck:       {iconPoints(12, 32, 26, 46, 52, 19)},
}

type editorialIconKey struct {
	icon settingsIcon
	size int
}

var editorialIconMasks sync.Map

func paintEditorialIcon(canvas *image.Gray, area image.Rectangle, icon settingsIcon, shade color.Gray) bool {
	paths, exists := editorialIconPaths[icon]
	if !exists {
		return false
	}
	size := min(area.Dx(), area.Dy())
	if size <= 0 {
		return true
	}
	key := editorialIconKey{icon, size}
	mask, cached := editorialIconMasks.Load(key)
	if !cached {
		mask, _ = editorialIconMasks.LoadOrStore(key, rasterEditorialIcon(size, paths))
	}
	origin := area.Min.Add(image.Pt((area.Dx()-size)/2, (area.Dy()-size)/2))
	bounds := image.Rectangle{Min: origin, Max: origin.Add(image.Pt(size, size))}
	draw.DrawMask(canvas, bounds, image.NewUniform(shade), image.Point{}, mask.(*image.Alpha), image.Point{}, draw.Over)
	return true
}

type iconPoint struct{ x, y float64 }
type iconPath []iconPoint

func iconPoints(coords ...float64) iconPath {
	path := make(iconPath, 0, len(coords)/2)
	for i := 0; i < len(coords); i += 2 {
		path = append(path, iconPoint{coords[i], coords[i+1]})
	}
	return path
}

func iconArc(x, y, radius, from, to float64) iconPath {
	steps := int(math.Ceil(math.Abs(to-from) / 4))
	path := make(iconPath, 0, steps+1)
	for i := 0; i <= steps; i++ {
		angle := (from + (to-from)*float64(i)/float64(steps)) * math.Pi / 180
		path = append(path, iconPoint{x + radius*math.Cos(angle), y + radius*math.Sin(angle)})
	}
	return path
}

func iconSparkle(x, y, size float64) iconPath {
	return iconPoints(x, y-size, x+size*.25, y-size*.25, x+size, y, x+size*.25, y+size*.25, x, y+size, x-size*.25, y+size*.25, x-size, y, x-size*.25, y-size*.25, x, y-size)
}

func rasterEditorialIcon(size int, paths []iconPath) *image.Alpha {
	const sampling = 4
	res := size * sampling
	covered := make([]bool, res*res)
	thickness := 4.0
	if size <= 40 {
		thickness = 3
	}
	radius := thickness * sampling / 2
	scale := float64(res) / 64
	for _, path := range paths {
		for i := 1; i < len(path); i++ {
			a, b := path[i-1], path[i]
			a.x, a.y, b.x, b.y = a.x*scale, a.y*scale, b.x*scale, b.y*scale
			dx, dy := b.x-a.x, b.y-a.y
			denom := dx*dx + dy*dy
			for y := max(0, int(math.Floor(min(a.y, b.y)-radius))); y < min(res, int(math.Ceil(max(a.y, b.y)+radius))); y++ {
				for x := max(0, int(math.Floor(min(a.x, b.x)-radius))); x < min(res, int(math.Ceil(max(a.x, b.x)+radius))); x++ {
					px, py := float64(x)+0.5, float64(y)+0.5
					t := 0.0
					if denom != 0 {
						t = min(1, max(0, ((px-a.x)*dx+(py-a.y)*dy)/denom))
					}
					dx1, dy1 := px-a.x-t*dx, py-a.y-t*dy
					if dx1*dx1+dy1*dy1 <= radius*radius {
						covered[y*res+x] = true
					}
				}
			}
		}
	}
	mask := image.NewAlpha(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			count := 0
			for sy := 0; sy < sampling; sy++ {
				for sx := 0; sx < sampling; sx++ {
					if covered[(y*sampling+sy)*res+x*sampling+sx] {
						count++
					}
				}
			}
			mask.SetAlpha(x, y, color.Alpha{A: uint8(count * 255 / (sampling * sampling))})
		}
	}
	return mask
}
