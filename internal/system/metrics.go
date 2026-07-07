package system

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type MemInfo struct {
	TotalKB     uint64
	AvailableKB uint64
	UsedKB      uint64
	BuffersKB   uint64
	CachedKB    uint64
	SlabKB      uint64
	SwapTotalKB uint64
	SwapFreeKB  uint64
}

func (m MemInfo) UsedPct() float64 {
	if m.TotalKB == 0 {
		return 0
	}
	return float64(m.UsedKB) / float64(m.TotalKB) * 100
}

func (m MemInfo) SwapUsedKB() uint64 {
	if m.SwapTotalKB > m.SwapFreeKB {
		return m.SwapTotalKB - m.SwapFreeKB
	}
	return 0
}

// ParseMemInfo reads /proc/meminfo-format text and returns a MemInfo.
func ParseMemInfo(r io.Reader) (MemInfo, error) {
	fields := map[string]uint64{}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		key := strings.TrimSuffix(parts[0], ":")
		val, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			continue
		}
		fields[key] = val
	}
	if err := scanner.Err(); err != nil {
		return MemInfo{}, err
	}

	total, okT := fields["MemTotal"]
	avail, okA := fields["MemAvailable"]
	if !okT || !okA {
		return MemInfo{}, fmt.Errorf("missing required fields in meminfo (MemTotal=%v MemAvailable=%v)", okT, okA)
	}

	var used uint64
	if total > avail {
		used = total - avail
	}
	return MemInfo{
		TotalKB:     total,
		AvailableKB: avail,
		UsedKB:      used,
		BuffersKB:   fields["Buffers"],
		CachedKB:    fields["Cached"],
		SlabKB:      fields["Slab"],
		SwapTotalKB: fields["SwapTotal"],
		SwapFreeKB:  fields["SwapFree"],
	}, nil
}

// MetricsReader is the interface the system handler depends on.
type MetricsReader interface {
	ReadMemInfo() (MemInfo, error)
}

// ProcMetricsReader reads from the real /proc/meminfo.
type ProcMetricsReader struct{}

func (ProcMetricsReader) ReadMemInfo() (MemInfo, error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return MemInfo{}, err
	}
	defer f.Close()
	return ParseMemInfo(f)
}
