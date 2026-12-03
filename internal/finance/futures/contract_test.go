package futures

import (
	"testing"
	"time"
)

func TestContractMultiplier(t *testing.T) {
	cases := map[string]float64{"IC2703": 200, "IM2703": 200, "IF2703": 300, "IH2703": 300}
	for code, want := range cases {
		got, err := ContractMultiplier(code)
		if err != nil || got != want {
			t.Errorf("ContractMultiplier(%s) = %v, %v; want %v", code, got, err, want)
		}
	}
	if _, err := ContractMultiplier("RB2703"); err == nil {
		t.Fatal("expected unsupported contract error")
	}
}

func TestContractExpiryUsesThirdFriday(t *testing.T) {
	cases := map[string]string{
		"IC2703": "2027-03-19",
		"IC2706": "2027-06-18",
		"IF2612": "2026-12-18",
	}
	for code, want := range cases {
		got, err := ContractExpiry(code)
		if err != nil || got.Format(time.DateOnly) != want {
			t.Errorf("ContractExpiry(%s) = %s, %v; want %s", code, got.Format(time.DateOnly), err, want)
		}
	}
}

func TestNextContractRollsQuarterly(t *testing.T) {
	cases := map[string]string{
		"IC2703": "IC2706",
		"IC2706": "IC2709",
		"IC2709": "IC2712",
		"IC2712": "IC2803",
	}
	for code, want := range cases {
		got, err := NextContract(code)
		if err != nil || got != want {
			t.Errorf("NextContract(%s) = %s, %v; want %s", code, got, err, want)
		}
	}
}
