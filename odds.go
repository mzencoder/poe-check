package main

import "maps"

type magnitudeRoll struct {
	kind damageType
	roll roll
}

// Counts assume independent, uniform integer rolls within each copied range.
// Only values affecting weapon DPS matter. Keep counts unnormalized until the
// end, so ordinary items can be checked against a brute force enumeration.
type divineOdds struct {
	total, better, worse, gain float64
	reaches                    [101]float64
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

// Combine equal outcomes as we go. This lets a bow with several different
// flat damage rolls be evaluated without enumerating billions of full items.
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

func (budget *oddsBudget) convolve(a, b histogram) histogram {
	if !budget.spend(len(a) * len(b)) {
		return nil
	}
	out := histogram{}
	for x, nx := range a {
		for y, ny := range b {
			out[x+y] += nx * ny
		}
	}
	return out
}

// A local percentage is shared by both endpoints of a damage type.
// Apply it to each endpoint before rounding and summing, as in baseWeapon.apply.
func (budget *oddsBudget) damage(k damageType, lo, hi, inc histogram, elem int) histogram {
	out := histogram{}
	var t totals
	t.inc[elemental] = elem
	for pct, np := range inc {
		if !budget.spend(len(lo) * len(hi)) {
			return nil
		}
		t.inc[k] = pct
		f := t.factor(k, 20)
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
	var o divineOdds
	budget := oddsBudget(1500000)
	if !d.variable() || len(w.magnitudeRolls) > 16 {
		return o
	}
	// Condition on each magnitude roll once for the WHOLE item, including
	// fractured mods that can scale. The minimum slot is our working copy.
	mags := maps.Clone(w.magnitudes)
	var visit func([]magnitudeRoll) bool
	visit = func(rest []magnitudeRoll) bool {
		if len(rest) == 0 {
			return budget.count(w.mods, mags, b, d, &o)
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
	if !visit(w.magnitudeRolls) {
		return divineOdds{}
	}
	for i := 99; i >= 0; i-- {
		o.reaches[i] += o.reaches[i+1]
	}
	return o
}

func (budget *oddsBudget) count(mods []modifier, mags map[damageType]roll, b baseWeapon, d dpsRange, o *divineOdds) bool {
	var lo, hi [kinds]histogram
	var inc [speed + 1]histogram
	for k, p := range b.damage {
		lo[k], hi[k] = histogram{p.low: 1}, histogram{p.high: 1}
	}
	for k := range inc {
		inc[k] = histogram{0: 1}
	}
	for _, m := range mods {
		k, scale := m.kind, m.multiplier(minimum, mags)
		if m.percent {
			inc[k] = budget.addRoll(inc[k], m.value, scale)
		} else {
			lo[k] = budget.addRoll(lo[k], m.value, scale)
			hi[k] = budget.addRoll(hi[k], m.upper, scale)
		}
		if *budget < 0 {
			return false
		}
	}

	// Global elemental damage is another shared roll, not one per element.
	for elem, weight := range inc[elemental] {
		sum := histogram{0: 1}
		for k := physical; k < kinds; k++ {
			part := budget.damage(k, lo[k], hi[k], inc[k], elem)
			sum = budget.convolve(sum, part)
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
