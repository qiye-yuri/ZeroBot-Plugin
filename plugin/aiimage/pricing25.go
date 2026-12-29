package aiimage

import (
	"fmt"
	"math"
)

// Local reservation estimates, separate from usage-based settlement.
func imageOutputTokens(family, quality, size string) (int64, error) {
	// The largest allowed pixel count is attained by a 2880-square image.
	// Square maximizes both grid dimensions; this bounds the auto-size estimate.
	if size == "auto" {
		size = "2880x2880"
	}
	width, height, err := dimensions(size)
	if err != nil {
		return 0, err
	}
	return estimateFrameTokens(family, quality, frameAspect(width, height), width*height)
}

func frameAspect(width, height int64) float64 {
	return float64(max(width, height)) / float64(min(width, height))
}

// Static images and GIF frames use the same grid and whole-token rounding.
func estimateFrameTokens(family, quality string, aspect float64, pixels int64) (int64, error) {
	grids := map[string]int64{"low": 16, "medium": 24, "high": 48, "xhigh": 64, "max": 96, "auto": 96}
	if family == "gpt-image-2" {
		grids = map[string]int64{"low": 16, "medium": 48, "high": 96, "auto": 96}
	}
	grid, ok := grids[quality]
	if !ok {
		return 0, fmt.Errorf("该模型不支持此质量")
	}
	// Match the official calculator's floating-point operation order as well
	// as its half-to-even branch; rational rounding differs at a few sizes.
	ratioGrid := float64(grid) / aspect
	floor := math.Floor(ratioGrid)
	shortGrid := int64(math.Round(ratioGrid))
	if ratioGrid-floor == 0.5 {
		shortGrid = int64(floor) + int64(floor)%2
	}
	tokens := (grid*shortGrid*(2000000+pixels) + 3999999) / 4000000
	if family == "gpt-image-2.6" {
		// Reserve whole tokens. In particular, 196 x 4.2 rounds up to 824 for 1024x1024 low.
		switch quality {
		case "low":
			tokens = (tokens*42 + 9) / 10
		case "medium":
			tokens = (tokens*33 + 9) / 10
		}
	}
	return tokens, nil
}
func image25OutputTokens(quality, size string) (int64, error) {
	return imageOutputTokens("gpt-image-2.5", quality, size)
}
