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
