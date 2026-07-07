package api

import (
	"encoding/json"
	"log"
	"net/http"

	"service-manager/internal/system"
)

// SystemInfo is the JSON shape returned to the frontend.
type SystemInfo struct {
	MemTotalKB  uint64  `json:"memTotalKB"`
	MemUsedKB   uint64  `json:"memUsedKB"`
	MemFreeKB   uint64  `json:"memFreeKB"`
	MemUsedPct  float64 `json:"memUsedPct"`
	BuffersKB   uint64  `json:"buffersKB"`
	CachedKB    uint64  `json:"cachedKB"`
	SlabKB      uint64  `json:"slabKB"`
	SwapTotalKB uint64  `json:"swapTotalKB"`
	SwapUsedKB  uint64  `json:"swapUsedKB"`
}

// NewSystemHandler returns a handler for GET /api/system.
func NewSystemHandler(reader system.MetricsReader) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		info, err := reader.ReadMemInfo()
		if err != nil {
			log.Printf("read meminfo: %v", err)
			http.Error(w, "metrics unavailable", http.StatusServiceUnavailable)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(SystemInfo{ //nolint:errcheck
			MemTotalKB:  info.TotalKB,
			MemUsedKB:   info.UsedKB,
			MemFreeKB:   info.AvailableKB,
			MemUsedPct:  info.UsedPct(),
			BuffersKB:   info.BuffersKB,
			CachedKB:    info.CachedKB,
			SlabKB:      info.SlabKB,
			SwapTotalKB: info.SwapTotalKB,
			SwapUsedKB:  info.SwapUsedKB(),
		})
	})
}
