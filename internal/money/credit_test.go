package money

import "testing"

func TestParseCreditsRoundsUp(t *testing.T) {
	cases := map[string]int64{
		"0":            0,
		"1":            1_000_000_000,
		"0.25":         250_000_000,
		"0.000000001":  1,
		"0.0000000011": 2,
		" 3.5 ":        3_500_000_000,
		"12.345678901": 12_345_678_901,
	}
	for in, want := range cases {
		got, err := ParseCredits(in)
		if err != nil {
			t.Fatalf("ParseCredits(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("ParseCredits(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseCreditsRejectsInvalid(t *testing.T) {
	for _, in := range []string{"", " ", "-0.1", "abc", "1e", "0x10", "1.2.3"} {
		if _, err := ParseCredits(in); err == nil {
			t.Errorf("ParseCredits(%q) accepted an invalid value", in)
		}
	}
	if _, err := ParseCredits("99999999999999999999999999999999999999999"); err == nil {
		t.Error("ParseCredits accepted an out of range value")
	}
}

func TestFormatCredits(t *testing.T) {
	cases := map[int64]string{
		0:              "0",
		1:              "0.000000001",
		120_000_000:    "0.12",
		500_000_000:    "0.5",
		1_000_000_000:  "1",
		12_345_678_901: "12.345678901",
		-250_000_000:   "-0.25",
	}
	for in, want := range cases {
		if got := FormatCredits(in); got != want {
			t.Errorf("FormatCredits(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestCreditRoundTripUsesItsOwnScale(t *testing.T) {
	if NanoPerCredit != 1_000_000_000 {
		t.Fatalf("NanoPerCredit = %d", NanoPerCredit)
	}
	for _, nano := range []int64{0, 1, 999, 120_000_000, 1_000_000_000, 123_456_789_012} {
		parsed, err := ParseCredits(FormatCredits(nano))
		if err != nil {
			t.Fatalf("ParseCredits(FormatCredits(%d)): %v", nano, err)
		}
		if parsed != nano {
			t.Errorf("round trip of %d gave %d", nano, parsed)
		}
	}
}
