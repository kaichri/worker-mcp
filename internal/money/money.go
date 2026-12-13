// Package money converts between decimal USD strings and integer nano-USD.
package money

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// NanoPerUSD is the fixed scale of all internal cost values.
const NanoPerUSD = 1_000_000_000

// NanoPerCredit is the fixed scale of all internal credit values. Credits are a
// separate unit and are never converted into USD.
const NanoPerCredit = 1_000_000_000

var errRange = errors.New("value out of range")

// decimalPattern accepts plain decimals with an optional short exponent and
// rejects everything big.Rat would otherwise read, such as hex or fractions.
var decimalPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]{1,3})?$`)

// ParseUSD converts a non-negative decimal USD string into nano-USD, rounding up.
func ParseUSD(s string) (int64, error) { return parseScaled(s, NanoPerUSD, true) }

// ParseUSDFloor converts a non-negative decimal USD string into nano-USD, rounding down.
func ParseUSDFloor(s string) (int64, error) { return parseScaled(s, NanoPerUSD, false) }

// ParseCredits converts a non-negative decimal credit string into nano-credits,
// rounding up so that a reported amount is never booked below its value.
func ParseCredits(s string) (int64, error) { return parseScaled(s, NanoPerCredit, true) }

func parseScaled(s string, scale int64, ceil bool) (int64, error) {
	r, err := decimal(s)
	if err != nil {
		return 0, err
	}
	r.Mul(r, big.NewRat(scale, 1))
	n := new(big.Int).Quo(r.Num(), r.Denom())
	if ceil {
		n = ceilRat(r)
	}
	if !n.IsInt64() {
		return 0, errRange
	}
	return n.Int64(), nil
}

func decimal(s string) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 40 || !decimalPattern.MatchString(s) {
		return nil, errors.New("invalid decimal")
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, errors.New("invalid decimal")
	}
	return r, nil
}

func ceilRat(r *big.Rat) *big.Int {
	q, m := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if m.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

// FormatUSD renders nano-USD as an exact decimal string without trailing zeros.
func FormatUSD(nano int64) string { return formatScaled(nano, NanoPerUSD) }

// FormatCredits renders nano-credits as an exact decimal string without trailing zeros.
func FormatCredits(nano int64) string { return formatScaled(nano, NanoPerCredit) }

func formatScaled(nano, scale int64) string {
	sign := ""
	if nano < 0 {
		sign = "-"
		nano = -nano
	}
	s := fmt.Sprintf("%d.%09d", nano/scale, nano%scale)
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	return sign + s
}

// TokenCost returns ceil(tokens * priceNanoPerMTok / 1e6).
func TokenCost(tokens, priceNanoPerMTok int64) (int64, error) {
	if tokens < 0 || priceNanoPerMTok < 0 {
		return 0, errors.New("negative input")
	}
	n := new(big.Int).Mul(big.NewInt(tokens), big.NewInt(priceNanoPerMTok))
	n.Add(n, big.NewInt(999_999))
	n.Quo(n, big.NewInt(1_000_000))
	if !n.IsInt64() {
		return 0, errRange
	}
	return n.Int64(), nil
}

// Sum adds nano amounts and reports overflow instead of wrapping.
func Sum(values ...int64) (int64, error) {
	total := new(big.Int)
	for _, v := range values {
		if v < 0 {
			return 0, errors.New("negative value")
		}
		total.Add(total, big.NewInt(v))
	}
	if !total.IsInt64() {
		return 0, errRange
	}
	return total.Int64(), nil
}
