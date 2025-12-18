package core

import (
	"image"
	"image/color"
	"image/draw"
	"math/rand"
	"testing"
)

// naiveApplyBlur is the original implementation for comparison
func naiveApplyBlur(img image.Image, radius int) *image.RGBA {
	if radius <= 0 {
		return toRGBA(img)
	}

	if radius > maxBlurRadius {
		radius = maxBlurRadius
	}

	src := toRGBA(img)
	bounds := src.Bounds()
	dst := image.NewRGBA(bounds)
	srcPix := src.Pix
	dstPix := dst.Pix
	stride := src.Stride

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			var r, g, b, a uint32

			yStart := m(y-radius, bounds.Min.Y)
			yEnd := i(y+radius, bounds.Max.Y-1)
			xStart := m(x-radius, bounds.Min.X)
			xEnd := i(x+radius, bounds.Max.X-1)

			actualArea := (yEnd - yStart + 1) * (xEnd - xStart + 1)

			for ky := yStart; ky <= yEnd; ky++ {
				for kx := xStart; kx <= xEnd; kx++ {
					idx := (ky-bounds.Min.Y)*stride + (kx-bounds.Min.X)*4
					r += uint32(srcPix[idx])
					g += uint32(srcPix[idx+1])
					b += uint32(srcPix[idx+2])
					a += uint32(srcPix[idx+3])
				}
			}

			dstIdx := (y-bounds.Min.Y)*stride + (x-bounds.Min.X)*4
			dstPix[dstIdx] = uint8(r / uint32(actualArea))
			dstPix[dstIdx+1] = uint8(g / uint32(actualArea))
			dstPix[dstIdx+2] = uint8(b / uint32(actualArea))
			dstPix[dstIdx+3] = uint8(a / uint32(actualArea))
		}
	}
	return dst
}

func TestApplyBlurCorrectness(t *testing.T) {
	// 1. Setup deterministic input
	w, h := 64, 64 // Small enough for fast test, large enough for meaningful blur
	img := image.NewRGBA(image.Rect(0, 0, w, h))

	// Seed random generator for deterministic noise
	rng := rand.New(rand.NewSource(12345))

	// Fill with random noise
	for i := 0; i < len(img.Pix); i++ {
		img.Pix[i] = uint8(rng.Intn(256))
	}

	// Add some structure (white circle)
	draw.Draw(img, image.Rect(20, 20, 44, 44), &image.Uniform{color.White}, image.Point{}, draw.Src)

	radius := 5

	// 2. Run both implementations
	expected := naiveApplyBlur(img, radius)
	actual := applyBlur(img, radius)

	// 3. Compare results
	bounds := img.Bounds()
	diffCount := 0
	maxDiff := 0
	totalPixels := w * h

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r1, g1, b1, a1 := expected.At(x, y).RGBA()
			r2, g2, b2, a2 := actual.At(x, y).RGBA()

			// RGBA() returns values in [0, 65535] (premultiplied if applicable, but we are using NRGBA-ish logic in applyBlur)
			// Our implementations work on uint8 directly.
			// Let's compare the underlying Pix bytes if possible, or convert back to uint8.
			// Since we are using *image.RGBA, we can access Pix directly or use the return values shifted.

			// Shift back to 8-bit
			ur1, ug1, ub1, ua1 := uint8(r1>>8), uint8(g1>>8), uint8(b1>>8), uint8(a1>>8)
			ur2, ug2, ub2, ua2 := uint8(r2>>8), uint8(g2>>8), uint8(b2>>8), uint8(a2>>8)

			dr := abs(int(ur1) - int(ur2))
			dg := abs(int(ug1) - int(ug2))
			db := abs(int(ub1) - int(ub2))
			da := abs(int(ua1) - int(ua2))

			// Due to integer arithmetic differences (order of operations), we allow a small tolerance.
			// Naive: sum / area
			// Separable: (sum_x / len_x) / len_y
			// This can introduce rounding errors.
			// Tolerance of 2 is very safe. 1 is often enough.
			tolerance := 2

			if dr > tolerance || dg > tolerance || db > tolerance || da > tolerance {
				diffCount++
				if dr > maxDiff {
					maxDiff = dr
				}
				if dg > maxDiff {
					maxDiff = dg
				}
				if db > maxDiff {
					maxDiff = db
				}
				if da > maxDiff {
					maxDiff = da
				}

				// Log first few failures
				if diffCount <= 5 {
					t.Logf("Mismatch at (%d, %d): Old(%d,%d,%d,%d) vs New(%d,%d,%d,%d)",
						x, y, ur1, ug1, ub1, ua1, ur2, ug2, ub2, ua2)
				}
			}
		}
	}

	// 4. Report and Assert
	t.Logf("Total pixels: %d", totalPixels)
	t.Logf("Pixels with diff > %d: %d", 2, diffCount)
	t.Logf("Max difference encountered: %d", maxDiff)

	// We expect very high similarity.
	// If diffCount is 0, they are practically identical.
	// If maxDiff is small (e.g., < 5), the visual result is indistinguishable.

	if diffCount > 0 {
		// Calculate percentage of different pixels
		percentDiff := float64(diffCount) / float64(totalPixels) * 100
		t.Logf("Percentage of pixels with diff > 2: %.2f%%", percentDiff)

		// If more than 1% of pixels are different, or if max diff is huge, fail.
		if percentDiff > 1.0 {
			t.Errorf("Images differ significantly: %.2f%% pixels mismatch", percentDiff)
		}

		if maxDiff > 10 {
			t.Errorf("Max pixel difference too high: %d", maxDiff)
		}
	} else {
		t.Log("Images are identical within tolerance.")
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
