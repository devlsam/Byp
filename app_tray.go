package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const trayBadgeCanvasSize = 128

// buildConnectedTrayIcon downscales basePNG to 128x128 with premultiplied-alpha
// box filtering and overlays a crisp anti-aliased green status circle in the
// bottom-right corner with a thin transparent cutout halo around it.
func buildConnectedTrayIcon(basePNG []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(basePNG))
	if err != nil {
		return nil, fmt.Errorf("decode base tray png: %w", err)
	}

	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, fmt.Errorf("invalid base tray icon dimensions: %dx%d", srcW, srcH)
	}

	const dstSize = trayBadgeCanvasSize
	dst := image.NewNRGBA(image.Rect(0, 0, dstSize, dstSize))

	// Downscale / resample using premultiplied-alpha area averaging so white icon
	// edges against transparent background never develop dark fringes.
	scaleX := float64(srcW) / float64(dstSize)
	scaleY := float64(srcH) / float64(dstSize)

	for dy := 0; dy < dstSize; dy++ {
		sy0 := int(math.Floor(float64(dy) * scaleY))
		sy1 := int(math.Ceil(float64(dy+1) * scaleY))
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		if sy1 > srcH {
			sy1 = srcH
		}
		for dx := 0; dx < dstSize; dx++ {
			sx0 := int(math.Floor(float64(dx) * scaleX))
			sx1 := int(math.Ceil(float64(dx+1) * scaleX))
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			if sx1 > srcW {
				sx1 = srcW
			}

			var sumR, sumG, sumB, sumA float64
			var count float64
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					nrgba := color.NRGBAModel.Convert(src.At(bounds.Min.X+sx, bounds.Min.Y+sy)).(color.NRGBA)
					a := float64(nrgba.A)
					sumR += float64(nrgba.R) * a
					sumG += float64(nrgba.G) * a
					sumB += float64(nrgba.B) * a
					sumA += a
					count++
				}
			}

			if sumA <= 0 || count <= 0 {
				continue
			}

			avgA := math.Round(sumA / count)
			if avgA < 0 {
				avgA = 0
			} else if avgA > 255 {
				avgA = 255
			}
			dst.SetNRGBA(dx, dy, color.NRGBA{
				R: uint8(math.Min(255, math.Round(sumR/sumA))),
				G: uint8(math.Min(255, math.Round(sumG/sumA))),
				B: uint8(math.Min(255, math.Round(sumB/sumA))),
				A: uint8(avgA),
			})
		}
	}

	// Overlay vibrant emerald-green connected dot (#22C55E) with a smooth cutout halo.
	cx := 0.80 * float64(dstSize)
	cy := 0.80 * float64(dstSize)
	rFill := 0.16 * float64(dstSize)
	rCutout := 0.198 * float64(dstSize)
	const aaWidth = 1.15
	badgeColor := color.NRGBA{R: 34, G: 197, B: 94, A: 255}

	minX := int(math.Max(0, math.Floor(cx-rCutout-2)))
	maxX := int(math.Min(float64(dstSize-1), math.Ceil(cx+rCutout+2)))
	minY := int(math.Max(0, math.Floor(cy-rCutout-2)))
	maxY := int(math.Min(float64(dstSize-1), math.Ceil(cy+rCutout+2)))

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			dist := math.Hypot(px-cx, py-cy)
			if dist > rCutout+aaWidth {
				continue
			}

			// Cutout coverage: 1 inside rCutout, smoothly dropping to 0 at rCutout+aaWidth.
			cutAlpha := clamp01((rCutout + aaWidth*0.5 - dist) / aaWidth)
			// Green fill coverage: 1 inside rFill, smoothly dropping to 0 at rFill+aaWidth.
			fillAlpha := clamp01((rFill + aaWidth*0.5 - dist) / aaWidth)

			bg := dst.NRGBAAt(x, y)
			keepBg := float64(bg.A) / 255.0 * (1.0 - cutAlpha)
			outA := fillAlpha + keepBg
			if outA <= 0.001 {
				dst.SetNRGBA(x, y, color.NRGBA{})
				continue
			}

			outR := (float64(badgeColor.R)*fillAlpha + float64(bg.R)*keepBg) / outA
			outG := (float64(badgeColor.G)*fillAlpha + float64(bg.G)*keepBg) / outA
			outB := (float64(badgeColor.B)*fillAlpha + float64(bg.B)*keepBg) / outA
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Min(255, math.Round(outR))),
				G: uint8(math.Min(255, math.Round(outG))),
				B: uint8(math.Min(255, math.Round(outB))),
				A: uint8(math.Min(255, math.Round(outA*255.0))),
			})
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, fmt.Errorf("encode connected tray png: %w", err)
	}
	return out.Bytes(), nil
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (a *AppService) attachSystemTray(tray *application.SystemTray, baseIcon []byte) {
	if tray == nil {
		return
	}

	connectedIcon, err := buildConnectedTrayIcon(baseIcon)
	if err != nil || len(connectedIcon) == 0 {
		connectedIcon = baseIcon
	}

	a.trayMu.Lock()
	a.systemTray = tray
	a.trayIconIdle = baseIcon
	a.trayIconConnected = connectedIcon
	connected := a.isConnected()
	a.trayInitialized = true
	a.lastTrayConnected = connected
	if connected {
		tray.SetIcon(connectedIcon)
		tray.SetTooltip("BYP Client - Connected")
	} else {
		tray.SetIcon(baseIcon)
		tray.SetTooltip("BYP Client")
	}
	a.trayMu.Unlock()
}

func (a *AppService) scheduleTraySync() {
	go a.syncTrayStatus()
}

func (a *AppService) syncTrayStatus() {
	a.trayMu.Lock()
	defer a.trayMu.Unlock()

	if a.systemTray == nil {
		return
	}
	if a.ctx != nil && a.ctx.Err() != nil {
		return
	}

	connected := a.isConnected()
	if a.trayInitialized && connected == a.lastTrayConnected {
		return
	}

	a.trayInitialized = true
	a.lastTrayConnected = connected
	if connected {
		if len(a.trayIconConnected) > 0 {
			a.systemTray.SetIcon(a.trayIconConnected)
		}
		a.systemTray.SetTooltip("BYP Client - Connected")
	} else {
		if len(a.trayIconIdle) > 0 {
			a.systemTray.SetIcon(a.trayIconIdle)
		}
		a.systemTray.SetTooltip("BYP Client")
	}
}

