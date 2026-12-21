package main

import "fmt"

// Damage and percentages are integers. APS is stored in hundredths and
// DPS in 1/200 units to avoid float errors on ties such as 664.175.
type damageType int

const (
	physical damageType = iota
	fire
	cold
	lightning
	chaos
	kinds
	elemental
	speed
)

type pair struct{ low, high int }
type stats struct {
	damage [kinds]pair
	aps    int
}

func (s stats) dps(kind damageType) int {
	if kind == elemental {
		return s.dps(fire) + s.dps(cold) + s.dps(lightning)
	}
	d := s.damage[kind]
	return (d.low + d.high) * s.aps
}

func (s stats) total() int { return s.dps(physical) + s.dps(elemental) + s.dps(chaos) }
func display(units int) string {
	cents := (units + 1) / 2
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

type scenario int

const (
	current scenario = iota
	minimum
	maximum
)

type roll [3]int

type modifier struct {
	kind                 damageType
	percent              bool
	value, upper         roll
	scale                int // additional magnitude in the advanced copy header
	explicit, unscalable bool
}

type weapon struct {
	name, base     string
	quality        int
	runes          bool
	runePhys       int
	seen           stats
	mods           []modifier
	magnitudes     map[damageType]roll
	magnitudeRolls []magnitudeRoll
	reason         string
}

type report struct {
	name, base    string
	quality       int
	runes         bool
	runePhys      int
	now, min, max stats
	at20          [3]stats
	odds, eleOdds divineOdds
	reason        string
}

type dpsRange struct{ lo, now, hi int }

func (r report) dpsAt20() dpsRange {
	return dpsRange{r.at20[minimum].total(), r.at20[current].total(), r.at20[maximum].total()}
}

func (r report) physicalAt20() dpsRange {
	return r.rangeAt20(physical)
}

func (r report) rangeAt20(k damageType) dpsRange {
	return dpsRange{r.at20[minimum].dps(k), r.at20[current].dps(k), r.at20[maximum].dps(k)}
}

func (d dpsRange) variable() bool { return d.hi > d.lo }

// The bar and the roll percentage use the same linear scale. Reserve
// the two endpoints for exact minimum and maximum rolls.
func (d dpsRange) position(width int) int {
	if !d.variable() || d.now <= d.lo {
		return 0
	}
	if d.now >= d.hi {
		return width
	}
	return min(width-1, max(1, roundRatio((d.now-d.lo)*width, d.hi-d.lo)))
}

func (d dpsRange) target(percent int) int {
	// Round up to the first DPS unit that actually reaches the threshold.
	return d.lo + ((d.hi-d.lo)*percent+99)/100
}

type totals struct {
	flat [kinds]pair
	inc  [speed + 1]int
}

// Each explicit value is scaled and truncated separately, including fixed
// values on fractured mods. The fracture locks the raw value, not its effect.
func (m modifier) multiplier(s scenario, magnitudes map[damageType]roll) int {
	scale := 100 + m.scale
	if m.explicit && !m.unscalable {
		var bonus int
		for kind, mag := range magnitudes {
			if kind == m.kind || kind == elemental && m.kind >= fire && m.kind <= lightning {
				bonus += mag[current]
				scale += mag[s] - mag[current]
			}
		}
		if bonus > m.scale {
			return 0
		}
	}
	return scale
}

func (w weapon) aggregate(s scenario) (totals, bool) {
	var t totals
	for _, m := range w.mods {
		scale := m.multiplier(s, w.magnitudes)
		if scale < 1 || scale > 1000 {
			return t, false
		}
		v := m.value[s] * scale / 100
		if m.percent {
			t.inc[m.kind] += v
		} else {
			t.flat[m.kind].low += v
			t.flat[m.kind].high += m.upper[s] * scale / 100
		}
	}
	return t, true
}

func roundRatio(n, d int) int { return (n + d/2) / d }

func (t totals) factor(kind damageType, quality int) int {
	inc := 100 + t.inc[kind]
	switch kind {
	case physical:
		return inc * (100 + quality)
	case fire, cold, lightning:
		inc += t.inc[elemental]
	}
	return inc * 100
}

type baseWeapon struct {
	damage                  [kinds]pair
	speedBase, speedDivisor int
}

// Use integral base damage and verify it by reapplying the actual rolled mods.
// This also avoids a static, patch-specific table of all weapon bases.
func recoverBase(seen stats, t totals, quality int) (baseWeapon, bool) {
	var b baseWeapon
	for k, d := range seen.damage {
		f := t.factor(damageType(k), quality)
		lo := roundRatio(d.low*10000, f) - t.flat[k].low
		hi := roundRatio(d.high*10000, f) - t.flat[k].high
		if lo < 0 || hi < lo {
			return b, false
		}
		b.damage[k] = pair{lo, hi}
	}
	factor := 100 + t.inc[speed]
	aps := roundRatio(seen.aps*100, factor)
	if aps <= 0 {
		return b, false
	}
	// The engine uses attack times in ms. A displayed 1.50 base can mean
	// 667 ms, which gives 1.90, not 1.91, at +27% attack speed.
	// Prefer a normal 0.05 step before inferring an atypical base speed
	// from a single already-rounded tooltip.
	for _, candidate := range []int{roundRatio(seen.aps*100, factor*5) * 5, aps} {
		if candidate == 0 {
			continue
		}
		b.speedBase, b.speedDivisor = 1000, roundRatio(100000, candidate)
		if b.apply(t, quality) == seen {
			return b, true
		}
		b.speedBase, b.speedDivisor = candidate, 100
		if b.apply(t, quality) == seen {
			return b, true
		}
	}
	return b, false
}

func (b baseWeapon) apply(t totals, quality int) stats {
	var out stats
	for k, d := range b.damage {
		f := t.factor(damageType(k), quality)
		out.damage[k] = pair{
			roundRatio((d.low+t.flat[k].low)*f, 10000),
			roundRatio((d.high+t.flat[k].high)*f, 10000),
		}
	}
	out.aps = roundRatio(b.speedBase*(100+t.inc[speed]), b.speedDivisor)
	return out
}

func evaluate(text string) report {
	w := parseWeapon(text)
	r := report{name: w.name, base: w.base, quality: w.quality, now: w.seen, reason: w.reason, runes: w.runes, runePhys: w.runePhys}
	if r.reason != "" {
		return r
	}
	t, ok := w.aggregate(current)
	tmin, loOK := w.aggregate(minimum)
	tmax, hiOK := w.aggregate(maximum)
	if !ok || !loOK || !hiOK {
		r.reason = "Не удалось учесть усиление свойств."
		return r
	}
	b, ok := recoverBase(w.seen, t, w.quality)
	if !ok {
		r.reason = "Расчёт по модам не совпал с описанием оружия."
		return r
	}
	r.min, r.max = b.apply(tmin, w.quality), b.apply(tmax, w.quality)
	if r.min.total() > r.now.total() || r.max.total() < r.now.total() {
		r.min, r.max = stats{}, stats{}
		r.reason = "Значения вне границ тира."
	} else if w.quality == 20 {
		r.at20 = [3]stats{r.now, r.min, r.max}
	} else {
		// Compare every weapon at exactly 20%. Rebuild from the unrounded
		// base so quality never scales elemental damage or stacks twice.
		r.at20 = [3]stats{b.apply(t, 20), b.apply(tmin, 20), b.apply(tmax, 20)}
	}
	if d := r.physicalAt20(); d.variable() {
		r.odds = divineDistribution(w, b, d)
	}
	if d := r.rangeAt20(elemental); d.variable() {
		r.eleOdds = distributionFor(w, b, d, elemental)
	}
	return r
}
