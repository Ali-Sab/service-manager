package api_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"service-manager/internal/api"
	"service-manager/internal/system"
)

var errFake = errors.New("fake error")

type stubMetricsReader struct {
	info system.MemInfo
	err  error
}

func (s *stubMetricsReader) ReadMemInfo() (system.MemInfo, error) {
	return s.info, s.err
}

func TestSystemHandler(t *testing.T) {
	cases := []struct {
		name       string
		method     string
		info       system.MemInfo
		err        error
		wantStatus int
		check      func(t *testing.T, result api.SystemInfo)
	}{
		{
			name: "returns memory stats",
			method: http.MethodGet,
			info: system.MemInfo{
				TotalKB:     2048000,
				AvailableKB: 800000,
				UsedKB:      1248000,
				BuffersKB:   50000,
				CachedKB:    400000,
				SlabKB:      30000,
				SwapTotalKB: 524288,
				SwapFreeKB:  262144,
			},
			wantStatus: http.StatusOK,
			check: func(t *testing.T, result api.SystemInfo) {
				if result.MemTotalKB != 2048000 {
					t.Errorf("MemTotalKB: got %d, want 2048000", result.MemTotalKB)
				}
				if result.MemUsedKB != 1248000 {
					t.Errorf("MemUsedKB: got %d, want 1248000", result.MemUsedKB)
				}
				if result.MemUsedPct == 0 {
					t.Error("MemUsedPct should not be zero")
				}
				if result.BuffersKB != 50000 {
					t.Errorf("BuffersKB: got %d, want 50000", result.BuffersKB)
				}
				if result.CachedKB != 400000 {
					t.Errorf("CachedKB: got %d, want 400000", result.CachedKB)
				}
				if result.SlabKB != 30000 {
					t.Errorf("SlabKB: got %d, want 30000", result.SlabKB)
				}
				if result.SwapTotalKB != 524288 {
					t.Errorf("SwapTotalKB: got %d, want 524288", result.SwapTotalKB)
				}
				if result.SwapUsedKB != 262144 {
					t.Errorf("SwapUsedKB: got %d, want 262144", result.SwapUsedKB)
				}
			},
		},
		{
			name:       "read error returns 503",
			method:     http.MethodGet,
			err:        errFake,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "DELETE method returns 405",
			method:     http.MethodDelete,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "POST method returns 405",
			method:     http.MethodPost,
			wantStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubMetricsReader{info: tc.info, err: tc.err}
			h := api.NewSystemHandler(stub)
			req := httptest.NewRequest(tc.method, "/api/system", nil)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Fatalf("status %d, want %d", w.Code, tc.wantStatus)
			}
			if tc.wantStatus == http.StatusOK {
				var result api.SystemInfo
				if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
					t.Fatalf("decode: %v", err)
				}
				if tc.check != nil {
					tc.check(t, result)
				}
			}
		})
	}
}
