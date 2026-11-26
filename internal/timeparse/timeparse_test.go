package timeparse

import (
	"math"
	"testing"
)

func TestParseValid(t *testing.T) {
	cases := map[string]float64{
		"83":       83,
		"1:23":     83,
		"1:23.5":   83.5,
		"1:23,5":   83.5,
		"01:02:03": 3723,
		"0:00.25":  0.25,
		"90s":      90,
		"1m30s":    90,
		"1h2m3s":   3723,
		"1m30":     90,
		" 12.345 ": 12.345,
		"2.0004":   2.0,
	}
	for text, want := range cases {
		got, err := Parse(text)
		if err != nil || math.Abs(got-want) > 1e-9 {
			t.Errorf("Parse(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	for _, text := range []string{"", "abc", "1:", ":5", "1:2:3:4", "1:75", "1:60:00", "-5", "nan", "inf", "1e400", "1:x", "1:-5"} {
		if got, err := Parse(text); err == nil {
			t.Errorf("Parse(%q) = %v, want error", text, got)
		}
	}
	for _, v := range []float64{-1, math.NaN(), math.Inf(1)} {
		if _, err := Number(v); err == nil {
			t.Errorf("Number(%v) должно вернуть ошибку", v)
		}
	}
	if got, _ := Number(2.5); got != 2.5 {
		t.Errorf("Number(2.5) = %v", got)
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		got, want string
	}{
		{Format(83.5), "1:23.50"},
		{Format(3723.25), "1:02:03.25"},
		{Format(0), "0:00.00"},
		{Compact(12.34), "12.3s"},
		{Compact(125), "2m05s"},
		{Compact(3723.5), "1h02m03.5s"},
		{Compact(59.99), "1m00s"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}
