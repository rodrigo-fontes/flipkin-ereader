package main

import "image"

func portraitChanged(current, reading string, locked bool) bool {
	return !locked && (reading == "U" || reading == "D") && reading != current
}

// Só as telas desenhadas pelo FlipKin Reader são redesenhadas. Quando o USB está ativo,
// o quadro do descanso anterior nunca pode cobrir a interface USB nativa.
func orientationTransitionFrame(asleep, usb, usbDisplayHeld bool, sleep, usbScreen *image.Gray) *image.Gray {
	if usb {
		if usbDisplayHeld {
			return usbScreen
		}
		return nil
	}
	if asleep {
		return sleep
	}
	return nil
}

func needsRotation(logical, native string, base, current int) bool {
	nativeTurned := base >= 0 && current >= 0 && (current+4-base)%4 == 2
	return (logical != native) != nativeTurned
}

// SubImage mantém o stride da imagem original. Inverta só os pixels visíveis.
func rotateGray180(dst, src *image.Gray) {
	bounds := src.Bounds()
	end := len(dst.Pix)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		start := src.PixOffset(bounds.Min.X, y)
		for _, pixel := range src.Pix[start : start+bounds.Dx()] {
			end--
			dst.Pix[end] = pixel
		}
	}
}
