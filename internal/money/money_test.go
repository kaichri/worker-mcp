package money

import (
	"math"
	"testing"
)

func TestParseUSDRoundsUp(t *testing.T) {
	cases := map[string]int64{
		"0":            0,
		"1":            1_000_000_000,
		"0.0000048":    4800,
		"0.000000001":  1,
		"0.0000000011": 2,
		" 0.25 ":       250_000_000,
		"12.345678901": 12_345_678_901,
	}
	for in, want := range cases {
		got, err := ParseUSD(in)
		if err != nil {
			t.Fatalf("ParseUSD(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("ParseUSD(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseUSDFloorRoundsDown(t *testing.T) {
	cases := map[string]int64{
		"0":            0,
		"0.0000000019": 1,
		"1.9999999999": 1_999_999_999,
	}
	for in, want := range cases {
		got, err := ParseUSDFloor(in)
		if err != nil {
			t.Fatalf("ParseUSDFloor(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("ParseUSDFloor(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseRejectsInvalid(t *testing.T) {
	for _, in := range []string{"", " ", "-0.1", "abc", "1e", "0x10", "1.2.3"} {
		if _, err := ParseUSD(in); err == nil {
			t.Errorf("ParseUSD(%q) accepted an invalid value", in)
		}
		if _, err := ParseUSDFloor(in); err == nil {
			t.Errorf("ParseUSDFloor(%q) accepted an invalid value", in)
		}
	}
	if _, err := ParseUSD("99999999999999999999999999999999999999999"); err == nil {
		t.Error("ParseUSD accepted an out of range value")
	}
}

func TestFormatUSD(t *testing.T) {
	cases := map[int64]string{
		0:              "0",
		1:              "0.000000001",
		4800:           "0.0000048",
		1_000_000_000:  "1",
		250_000_000:    "0.25",
		12_345_678_901: "12.345678901",
		-250_000_000:   "-0.25",
	}
	for in, want := range cases {
		if got := FormatUSD(in); got != want {
			t.Errorf("FormatUSD(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatParseRoundTrip(t *testing.T) {
	for _, nano := range []int64{0, 1, 999, 1_000_000, 4800, 123_456_789_012} {
		parsed, err := ParseUSD(FormatUSD(nano))
		if err != nil {
			t.Fatalf("ParseUSD(FormatUSD(%d)): %v", nano, err)
		}
		if parsed != nano {
			t.Errorf("round trip of %d gave %d", nano, parsed)
		}
	}
}

func TestTokenCost(t *testing.T) {
	// 0.10 USD and 0.40 USD per million tokens.
	const inputPrice, outputPrice = 100_000_000, 400_000_000
	got, err := TokenCost(24, inputPrice)
	if err != nil {
		t.Fatal(err)
	}
	if got != 2400 {
		t.Errorf("TokenCost(24, input) = %d, want 2400", got)
	}
	got, err = TokenCost(6, outputPrice)
	if err != nil {
		t.Fatal(err)
	}
	if got != 2400 {
		t.Errorf("TokenCost(6, output) = %d, want 2400", got)
	}
	got, err = TokenCost(1, inputPrice)
	if err != nil {
		t.Fatal(err)
	}
	if got != 100 {
		t.Errorf("TokenCost rounds up: got %d, want 100", got)
	}
	if _, err := TokenCost(-1, inputPrice); err == nil {
		t.Error("negative tokens accepted")
	}
	if _, err := TokenCost(1, -1); err == nil {
		t.Error("negative price accepted")
	}
}

func TestTokenCostOverflow(t *testing.T) {
	if _, err := TokenCost(math.MaxInt64, math.MaxInt64); err == nil {
		t.Error("overflowing token cost accepted")
	}
}

func TestSum(t *testing.T) {
	got, err := Sum(1, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got != 6 {
		t.Errorf("Sum = %d, want 6", got)
	}
	if _, err := Sum(1, -1); err == nil {
		t.Error("negative value accepted")
	}
	if _, err := Sum(math.MaxInt64, 1); err == nil {
		t.Error("overflowing sum accepted")
	}
}
