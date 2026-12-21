package main

import "maps"

type magnitudeRoll struct {
	kind damageType
	roll roll
}

// Counts assume independent, uniform integer rolls within each copied range.
// Only values affecting the selected DPS matter. Keep counts unnormalized until the
// end, so ordinary items can be checked against a brute force enumeration.
type divineOdds struct {
	modCount, rollCount        int // variable damage and speed modifiers and their independent rolls
	total, better, worse, gain float64
	reaches                    [101]float64 // position between minimum and maximum
}

func (o *divineOdds) add(d dpsRange, value int, weight float64) {
	o.total += weight
	o.gain += float64(value-d.now) * weight
	switch {
	case value > d.now:
		o.better += weight
	case value < d.now:
		o.worse += weight
	}
	// Bucket by the unrounded position. A roll of 79.99% misses 80%.
	bucket := 100 * (value - d.lo) / (d.hi - d.lo)
	o.reaches[bucket] += weight
}

// Combine equal outcomes as we go, preserving their multiplicities.
type histogram map[int]float64

// Limit work on the window thread for malformed or unusually complex items.
// If the cap is exceeded, discard the entire estimate.
type oddsBudget int

func (budget *oddsBudget) spend(n int) bool {
	*budget -= oddsBudget(n)
	return *budget >= 0
}

func (budget *oddsBudget) addRoll(h histogram, r roll, scale int) histogram {
	if !budget.spend(len(h) * (r[maximum] - r[minimum] + 1)) {
		return nil
	}
	out := histogram{}
	for base, count := range h {
		for n := r[minimum]; n <= r[maximum]; n++ {
			out[base+n*scale/100] += count
		}
	}
	return out
}

// A local percentage is shared by both endpoints of physical damage.
// Apply it to each endpoint before rounding and summing, as in baseWeapon.apply.
func (budget *oddsBudget) damage(lo, hi, inc histogram, kind damageType, common int) histogram {
	out := histogram{}
	var t totals
	t.inc[elemental] = common
	for pct, np := range inc {
		if !budget.spend(len(lo) * len(hi)) {
			return nil
		}
		t.inc[kind] = pct
		f := t.factor(kind, 20)
		for a, na := range lo {
			left := roundRatio(a*f, 10000)
			for b, nb := range hi {
				out[left+roundRatio(b*f, 10000)] += np * na * nb
			}
		}
	}
	return out
}

func divineDistribution(w weapon, b baseWeapon, d dpsRange) divineOdds {
	return distributionFor(w, b, d, physical)
}

func distributionFor(w weapon, b baseWeapon, d dpsRange, kind damageType) divineOdds {
	var o divineOdds
	budget := oddsBudget(1500000)
	if !d.variable() {
		return o
	}
	// Ignore all other damage types, even when they have large roll ranges.
	var mods []modifier
	var scaled [speed + 1]bool
	for _, m := range w.mods {
		if m.kind == kind || m.kind == speed || (kind == elemental && m.kind >= fire && m.kind <= lightning && w.seen.damage[m.kind].high > 0) {
			mods = append(mods, m)
			changed := false
			for _, r := range [...]roll{m.value, m.upper} {
				if r[minimum] != r[maximum] {
					o.rollCount++
					changed = true
				}
			}
			if changed {
				o.modCount++
			}
			if m.explicit && !m.unscalable {
				scaled[m.kind] = true
				if m.kind >= fire && m.kind <= lightning {
					scaled[elemental] = true
				}
			}
		}
	}
	var rolls []magnitudeRoll
	for _, m := range w.magnitudeRolls {
		if scaled[m.kind] {
			rolls = append(rolls, m)
		}
	}
	if len(rolls) > 16 {
		return divineOdds{}
	}
	o.modCount += len(rolls)
	o.rollCount += len(rolls)
	// Condition on each magnitude roll once for the WHOLE item, including
	// fractured mods that can scale. The minimum slot is our working copy.
	mags := maps.Clone(w.magnitudes)
	var visit func([]magnitudeRoll) bool
	visit = func(rest []magnitudeRoll) bool {
		if len(rest) == 0 {
			return budget.count(mods, mags, b, d, &o, kind)
		}
		m := rest[0]
		original := mags[m.kind]
		for v := m.roll[minimum]; v <= m.roll[maximum]; v++ {
			next := original
			next[minimum] += v - m.roll[minimum]
			mags[m.kind] = next
			if !visit(rest[1:]) {
				return false
			}
		}
		mags[m.kind] = original
		return true
	}
	if !visit(rolls) {
		return divineOdds{}
	}
	for i := 99; i >= 0; i-- {
		o.reaches[i] += o.reaches[i+1]
	}
	return o
}

// Convolve independent damage sums. Equal sums retain their full weight.
func (budget *oddsBudget) combine(a, b histogram) histogram {
	if !budget.spend(len(a) * len(b)) {
		return nil
	}
	h := histogram{}
	for x, n := range a {
		for y, m := range b {
			h[x+y] += n * m
		}
	}
	return h
}

func (budget *oddsBudget) count(mods []modifier, mags map[damageType]roll, b baseWeapon, d dpsRange, o *divineOdds, kind damageType) bool {
	first, last := kind, kind
	if kind == elemental {
		first, last = fire, lightning
	}
	var lo, hi [kinds]histogram
	var inc [speed + 1]histogram
	for k := first; k <= last; k++ {
		p := b.damage[k]
		lo[k], hi[k] = histogram{p.low: 1}, histogram{p.high: 1}
		inc[k] = histogram{0: 1}
	}
	inc[elemental], inc[speed] = histogram{0: 1}, histogram{0: 1}
	for _, m := range mods {
		scale := m.multiplier(minimum, mags)
		k := m.kind
		if m.percent || k == speed {
			inc[k] = budget.addRoll(inc[k], m.value, scale)
		} else {
			lo[k] = budget.addRoll(lo[k], m.value, scale)
			hi[k] = budget.addRoll(hi[k], m.upper, scale)
		}
		if *budget < 0 {
			return false
		}
	}
	// A single elemental percentage roll affects all three types at once.
	// Round each endpoint separately, then apply one shared attack speed.
	for common, weight := range inc[elemental] {
		var sum histogram
		for k := first; k <= last; k++ {
			h := budget.damage(lo[k], hi[k], inc[k], k, common)
			if k == first {
				sum = h
			} else {
				sum = budget.combine(sum, h)
			}
			if *budget < 0 {
				return false
			}
		}
		if !budget.spend(len(inc[speed]) * len(sum)) {
			return false
		}
		for speedBonus, count := range inc[speed] {
			aps := roundRatio(b.speedBase*(100+speedBonus), b.speedDivisor)
			for damage, n := range sum {
				o.add(d, damage*aps, weight*count*n)
			}
		}
	}
	return true
}
