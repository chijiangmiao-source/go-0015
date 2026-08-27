package curve

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

const Scale int64 = 1_000_000

type Fixed int64

func ParseFixed(s string) (Fixed, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return 0, fmt.Errorf("empty fixed decimal")
	}
	sign := int64(1)
	if raw[0] == '-' {
		sign = -1
		raw = raw[1:]
	}
	parts := strings.Split(raw, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, fmt.Errorf("invalid fixed decimal %q", s)
	}
	if len(parts) == 2 && len(parts[1]) > 6 {
		return 0, fmt.Errorf("fixed decimal precision exceeds 6 places")
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, err
	}
	frac := int64(0)
	if len(parts) == 2 {
		padded := parts[1] + strings.Repeat("0", 6-len(parts[1]))
		frac, err = strconv.ParseInt(padded, 10, 64)
		if err != nil {
			return 0, err
		}
	}
	return Fixed(sign * (whole*Scale + frac)), nil
}

func MustFixed(s string) Fixed {
	v, err := ParseFixed(s)
	if err != nil {
		panic(err)
	}
	return v
}

func (f Fixed) String() string {
	v := int64(f)
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}
	return fmt.Sprintf("%s%d.%06d", sign, v/Scale, v%Scale)
}

func (f Fixed) MarshalJSON() ([]byte, error) {
	return []byte(strconv.Quote(f.String())), nil
}

func (f *Fixed) UnmarshalJSON(b []byte) error {
	s, err := strconv.Unquote(string(b))
	if err != nil {
		return err
	}
	v, err := ParseFixed(s)
	if err != nil {
		return err
	}
	*f = v
	return nil
}

func Mean(values []Fixed) Fixed {
	if len(values) == 0 {
		return 0
	}
	var sum int64
	for _, v := range values {
		sum += int64(v)
	}
	return Fixed(roundHalfEven(big.NewRat(sum, int64(len(values)))))
}

func roundHalfEven(r *big.Rat) int64 {
	n := new(big.Int).Set(r.Num())
	d := new(big.Int).Set(r.Denom())
	q, rem := new(big.Int).QuoRem(n, d, new(big.Int))
	if rem.Sign() < 0 {
		rem.Neg(rem)
	}
	twice := new(big.Int).Mul(rem, big.NewInt(2))
	cmp := twice.Cmp(d)
	if cmp > 0 || (cmp == 0 && q.Bit(0) == 1) {
		if r.Sign() >= 0 {
			q.Add(q, big.NewInt(1))
		} else {
			q.Sub(q, big.NewInt(1))
		}
	}
	return q.Int64()
}

func InterpolateCycle(previousCycle, currentCycle int, threshold, previous, current Fixed) Fixed {
	if current == threshold {
		return Fixed(int64(currentCycle) * Scale)
	}
	if current == previous {
		return Fixed(int64(currentCycle) * Scale)
	}
	delta := big.NewRat(int64(threshold-previous), int64(current-previous))
	span := big.NewRat(int64(currentCycle-previousCycle)*Scale, 1)
	offset := new(big.Rat).Mul(delta, span)
	base := big.NewRat(int64(previousCycle)*Scale, 1)
	return Fixed(roundHalfEven(new(big.Rat).Add(base, offset)))
}
