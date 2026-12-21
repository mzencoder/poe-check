package vision

import "image"

// readTier is for an already matched Transmutation, Augmentation, Regal,
// Exalted or Chaos icon. The base variant has no glyph. The other two
// share the same art, with a right-aligned II or III drawn by the game.
func readTier(frame *image.RGBA, icon image.Rectangle) (int, bool) {
	w, h := icon.Dx(), icon.Dy()
	if frame == nil || w < 26 || h < 26 || w > 256 || h > 256 ||
		w*10 < h*9 || h*10 < w*9 || !icon.In(frame.Bounds()) {
		return 0, false
	}

	// At 36 px the glyph is seven pixels tall with a pitch of three.
	// Scan slightly beyond both ends so a small alignment error does
	// not shorten the measured strokes.
	right := icon.Min.X + (87*w+50)/100
	slack := max(4, w/20)
	top := icon.Min.Y + 2*h/3 - slack
	bottom := min(icon.Max.Y, icon.Min.Y+7*h/8+slack)
	reach := max(2, (w+9)/18)
	minRun := max(4, (h*14+50)/100)

	var centers [3]int // twice the x coordinate, including half-pixel centers
	count, width := 0, 0
	partial, partialLeft := false, -1
	// Reserve the right margin for the frame around the slot. Allow
	// a little more slack inward than outward to avoid the gold edge.
	end := min(frame.Bounds().Max.X-reach, right+max(2, w/16)+1)
	for x := icon.Min.X + w*56/100; x <= end; x++ {
		run, longest := 0, 0
		if x < end {
			for y := top; y < bottom; y++ {
				if tierStroke(frame, x, y, reach) {
					run++
					longest = max(longest, run)
				} else {
					run = 0
				}
			}
		}
		if longest > (h*24+50)/100 { // a continuous cell border
			longest = 0
		}
		if longest >= minRun {
			width++
			continue
		}
		if longest >= (minRun+1)/2 {
			partial = partial || x >= right-slack
			if width == 0 && count == 0 {
				partialLeft = x - icon.Min.X
			}
		}
		if width > 0 {
			if count == len(centers) || width > reach+1 {
				return 0, false
			}
			centers[count] = 2*x - width - 1
			count++
			width = 0
		}
	}
	if count == 0 && !partial {
		return 1, true
	}
	if count < 2 || centers[count-1] < 2*(right-slack) {
		return 0, false
	}
	for i := 1; i < count; i++ {
		pitch := centers[i] - centers[i-1]
		if pitch*100 < 13*w || pitch*100 > 21*w {
			return 0, false
		}
	}
	// A partly obscured third stroke must not turn a Perfect into a Greater.
	if count == 2 && partialLeft >= 0 {
		gap := centers[0] - 2*(icon.Min.X+partialLeft)
		if gap*100 >= 11*w && gap*100 <= 22*w {
			return 0, false
		}
	}
	return count, true
}

// The glyph has a dark outline on both sides, even over bright item art.
// Check contrast locally because the stash filter dims the text as well.
func tierStroke(frame *image.RGBA, x, y, reach int) bool {
	c := frame.RGBAAt(x, y)
	lo, hi := min(c.R, c.G, c.B), max(c.R, c.G, c.B)
	if lo < 38 || hi-lo > 36 {
		return false
	}
	for _, step := range []int{-1, 1} {
		edge := false
		for i := 1; i <= reach; i++ {
			p := frame.RGBAAt(x+i*step, y)
			if (int(p.R)+2*int(p.G)+int(p.B))/4 <= int(lo)-18 {
				edge = true
				break
			}
		}
		if !edge {
			return false
		}
	}
	return true
}
