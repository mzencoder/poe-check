package ledger

import (
	"math"
	"math/bits"
	"strings"
)

func paymentCurrency(name string) bool {
	return name == "Divine Orb" || name == "Chaos Orb" || name == "Exalted Orb"
}

func (i Item) validPurchase() bool {
	if i.PaidCurrency == "" {
		return i.PaidAmount == 0 // legacy prices and unconfirmed offers
	}
	if !paymentCurrency(i.PaidCurrency) || i.PaidAmount < 0 || i.Temporary {
		return false
	}
	if i.PaidAmount == 0 || i.PaidCurrency == "Divine Orb" {
		return i.Base == i.PaidAmount && !i.BaseUnknown && !i.BaseEstimated
	}
	return i.BaseUnknown != i.BaseEstimated
}

// Purchase records the amount actually paid, separately from its Divine
// equivalent. Both amount and rate use Scale. A zero ID creates a new craft
// and optionally records its original weapon copy in the same transaction.
func (b *Book) Purchase(id int64, name string, amount int64, currency string, rate int64, seed ...string) error {
	if amount < 0 || rate < 0 || !paymentCurrency(currency) || len(seed) > 1 || id != 0 && len(seed) != 0 {
		return ErrInvalid
	}
	apply := func(i *Item) error {
		i.Name = strings.TrimSpace(name)
		// Editing the label must not revalue a confirmed purchase, even
		// if the current exchange rate has changed or is unavailable.
		if !i.BaseUnknown && i.PaidCurrency == currency && i.PaidAmount == amount {
			return nil
		}
		i.PaidCurrency, i.PaidAmount = currency, amount
		i.Temporary = false
		return i.convertPurchase(rate)
	}
	if id != 0 {
		return b.change(id, false, apply)
	}
	item := Item{Entries: []Entry{}}
	if len(seed) == 1 {
		item.Seed = seed[0]
	}
	if err := apply(&item); err != nil {
		return err
	}
	return b.add(item)
}

func (i *Item) convertPurchase(rate int64) error {
	if i.PaidCurrency == "Divine Orb" || i.PaidAmount == 0 {
		i.Base, i.BaseUnknown, i.BaseEstimated = i.PaidAmount, false, false
		return nil
	}
	if rate == 0 {
		i.Base, i.BaseUnknown, i.BaseEstimated = 0, true, false
		return nil
	}
	// Compute (amount * rate + Scale/2) / Scale with a 128-bit intermediate:
	// the product can exceed int64 even when the rounded result fits.
	hi, lo := bits.Mul64(uint64(i.PaidAmount), uint64(rate))
	lo, carry := bits.Add64(lo, Scale/2, 0)
	hi += carry
	if hi >= Scale {
		return ErrOverflow
	}
	base, _ := bits.Div64(hi, lo, Scale)
	if base > math.MaxInt64 {
		return ErrOverflow
	}
	i.Base, i.BaseUnknown, i.BaseEstimated = int64(base), false, true
	return nil
}

// ResolvePurchases locks in the first available quote for each outstanding
// purchase. All matching open items are saved together.
func (b *Book) ResolvePurchases(rates map[string]int64) error {
	var next *Book
	for index, item := range b.Items {
		if item.Done || !item.BaseUnknown || item.PaidCurrency == "" {
			continue
		}
		rate := rates[item.PaidCurrency]
		if rate <= 0 {
			continue
		}
		if next == nil {
			next = b.draft()
		}
		if err := next.Items[index].convertPurchase(rate); err != nil {
			return err
		}
	}
	if next == nil {
		return nil
	}
	return b.commit(next)
}
