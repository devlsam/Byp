package main

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestBuildConnectedTrayIcon(t *testing.T) {
	baseBytes, err := os.ReadFile("build/appicon.png")
	if err != nil {
		t.Fatalf("read build/appicon.png: %v", err)
	}

	outBytes, err := buildConnectedTrayIcon(baseBytes)
	if err != nil {
		t.Fatalf("buildConnectedTrayIcon failed: %v", err)
	}

	outImg, err := png.Decode(bytes.NewReader(outBytes))
	if err != nil {
		t.Fatalf("decode output png: %v", err)
	}

	if b := outImg.Bounds(); b.Dx() != trayBadgeCanvasSize || b.Dy() != trayBadgeCanvasSize {
		t.Fatalf("unexpected output bounds: %v, want %dx%d", b, trayBadgeCanvasSize, trayBadgeCanvasSize)
	}

	// Verify green status circle center at (102, 102) = 0.80 * 128.
	center := color.NRGBAModel.Convert(outImg.At(102, 102)).(color.NRGBA)
	if center.A != 255 || center.G <= 180 || center.G <= center.R || center.G <= center.B {
		t.Fatalf("expected vibrant opaque green at badge center (102,102), got %+v", center)
	}

	// Verify base icon at the corresponding relative coordinate (0.80 * 1024 = 819, 819) has no green badge.
	baseImg, err := png.Decode(bytes.NewReader(baseBytes))
	if err != nil {
		t.Fatalf("decode base png: %v", err)
	}
	basePx := color.NRGBAModel.Convert(baseImg.At(819, 819)).(color.NRGBA)
	if basePx.A > 20 && basePx.G > basePx.R+20 && basePx.G > basePx.B+20 {
		t.Fatalf("expected original appicon not to contain green badge at (819,819), got %+v", basePx)
	}

	// Verify white logo area outside the bottom-right badge remains intact and bright white.
	// At (64, 64) on appicon.png? Let's sample a point known to be inside the upper blade or center-right/left blade:
	// From appicon.png, the upper lightning stroke passes through around (512, 300) -> (64, 38).
	foundWhite := false
	for y := 20; y < 80; y++ {
		for x := 20; x < 90; x++ {
			px := color.NRGBAModel.Convert(outImg.At(x, y)).(color.NRGBA)
			if px.A > 200 && px.R > 200 && px.G > 200 && px.B > 200 {
				foundWhite = true
				break
			}
		}
		if foundWhite {
			break
		}
	}
	if !foundWhite {
		t.Fatalf("expected crisp white logo pixels outside badge region, none found")
	}
}

