package system_test

import (
	"strings"
	"testing"

	"service-manager/internal/system"
)

const sampleMemInfo = `MemTotal:       2048000 kB
MemFree:         300000 kB
MemAvailable:   1024000 kB
Buffers:          50000 kB
Cached:          400000 kB
Slab:             30000 kB
SwapTotal:       524288 kB
SwapFree:        262144 kB
`

func TestParseMemInfo(t *testing.T) {
	cases := []struct {
		name          string
		input         string
		wantErr       bool
		wantTotal     uint64
		wantAvail     uint64
		wantUsed      uint64
		wantBuffers   uint64
		wantCached    uint64
		wantSlab      uint64
		wantSwapTotal uint64
		wantSwapFree  uint64
	}{
		{
			name:          "standard meminfo",
			input:         sampleMemInfo,
			wantTotal:     2048000,
			wantAvail:     1024000,
			wantUsed:      2048000 - 1024000,
			wantBuffers:   50000,
			wantCached:    400000,
			wantSlab:      30000,
			wantSwapTotal: 524288,
			wantSwapFree:  262144,
		},
		{
			name:    "missing MemAvailable returns error",
			input:   "MemTotal: 1024000 kB\nMemFree: 512000 kB\n",
			wantErr: true,
		},
		{
			name:    "empty input returns error",
			input:   "",
			wantErr: true,
		},
		{
			name:      "MemAvailable greater than MemTotal — no underflow",
			input:     "MemTotal: 1000 kB\nMemAvailable: 2000 kB\n",
			wantTotal: 1000,
			wantAvail: 2000,
			wantUsed:  0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			info, err := system.ParseMemInfo(strings.NewReader(tc.input))
			if tc.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if info.TotalKB != tc.wantTotal {
				t.Errorf("TotalKB: got %d, want %d", info.TotalKB, tc.wantTotal)
			}
			if info.AvailableKB != tc.wantAvail {
				t.Errorf("AvailableKB: got %d, want %d", info.AvailableKB, tc.wantAvail)
			}
			if info.UsedKB != tc.wantUsed {
				t.Errorf("UsedKB: got %d, want %d", info.UsedKB, tc.wantUsed)
			}
			if info.BuffersKB != tc.wantBuffers {
				t.Errorf("BuffersKB: got %d, want %d", info.BuffersKB, tc.wantBuffers)
			}
			if info.CachedKB != tc.wantCached {
				t.Errorf("CachedKB: got %d, want %d", info.CachedKB, tc.wantCached)
			}
			if info.SlabKB != tc.wantSlab {
				t.Errorf("SlabKB: got %d, want %d", info.SlabKB, tc.wantSlab)
			}
			if info.SwapTotalKB != tc.wantSwapTotal {
				t.Errorf("SwapTotalKB: got %d, want %d", info.SwapTotalKB, tc.wantSwapTotal)
			}
			if info.SwapFreeKB != tc.wantSwapFree {
				t.Errorf("SwapFreeKB: got %d, want %d", info.SwapFreeKB, tc.wantSwapFree)
			}
		})
	}
}

func TestSwapUsedKB(t *testing.T) {
	cases := []struct {
		name     string
		info     system.MemInfo
		wantSwap uint64
	}{
		{
			name:     "normal swap usage",
			info:     system.MemInfo{SwapTotalKB: 1024, SwapFreeKB: 256},
			wantSwap: 768,
		},
		{
			name:     "no swap configured",
			info:     system.MemInfo{SwapTotalKB: 0, SwapFreeKB: 0},
			wantSwap: 0,
		},
		{
			name:     "fully used swap",
			info:     system.MemInfo{SwapTotalKB: 1024, SwapFreeKB: 0},
			wantSwap: 1024,
		},
		{
			name:     "swap free exceeds total — no underflow",
			info:     system.MemInfo{SwapTotalKB: 100, SwapFreeKB: 200},
			wantSwap: 0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.info.SwapUsedKB()
			if got != tc.wantSwap {
				t.Errorf("SwapUsedKB() = %d, want %d", got, tc.wantSwap)
			}
		})
	}
}

func TestParseMemInfoNoSwap(t *testing.T) {
	input := "MemTotal: 2048000 kB\nMemAvailable: 1024000 kB\n"
	info, err := system.ParseMemInfo(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.SwapTotalKB != 0 {
		t.Errorf("SwapTotalKB: got %d, want 0 when absent", info.SwapTotalKB)
	}
	if info.SwapUsedKB() != 0 {
		t.Errorf("SwapUsedKB(): got %d, want 0 when no swap", info.SwapUsedKB())
	}
}

func TestUsedPct(t *testing.T) {
	cases := []struct {
		name    string
		info    system.MemInfo
		wantPct float64
	}{
		{
			name:    "normal usage",
			info:    system.MemInfo{TotalKB: 1000, AvailableKB: 250, UsedKB: 750},
			wantPct: 75.0,
		},
		{
			name:    "exact quarter",
			info:    system.MemInfo{TotalKB: 4000, UsedKB: 1000},
			wantPct: 25.0,
		},
		{
			name:    "zero total returns 0",
			info:    system.MemInfo{},
			wantPct: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.info.UsedPct()
			if got != tc.wantPct {
				t.Errorf("UsedPct: got %.4f, want %.4f", got, tc.wantPct)
			}
		})
	}
}
