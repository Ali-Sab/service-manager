package api

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"

	"service-manager/internal/docker"
)

// ContainerInfo is the JSON shape returned to the frontend.
type ContainerInfo struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Image            string  `json:"image"`
	State            string  `json:"state"`
	Status           string  `json:"status"`
	MemoryUsageBytes uint64  `json:"memoryUsageBytes"`
	MemoryLimitBytes uint64  `json:"memoryLimitBytes"`
	CPUPercent       float64 `json:"cpuPercent"`
	RestartCount     int     `json:"restartCount"`
}

// NewContainersHandler returns a handler for GET /api/containers.
func NewContainersHandler(client docker.DockerClient) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		containers, err := client.ListContainers()
		if err != nil {
			log.Printf("list containers: %v", err)
			http.Error(w, "docker unavailable", http.StatusServiceUnavailable)
			return
		}

		result := make([]ContainerInfo, len(containers))
		for i, c := range containers {
			result[i] = ContainerInfo{
				ID:           c.ID,
				Name:         c.Name(),
				Image:        c.Image,
				State:        c.State,
				Status:       c.Status,
				RestartCount: c.RestartCount,
			}
		}

		var wg sync.WaitGroup
		for i, c := range containers {
			if c.State != "running" {
				continue
			}
			wg.Add(1)
			go func(i int, id string) {
				defer wg.Done()
				if stats, err := client.GetContainerStats(id); err == nil {
					result[i].MemoryUsageBytes = stats.MemoryStats.RSS()
					result[i].MemoryLimitBytes = stats.MemoryStats.Limit
					result[i].CPUPercent = stats.CPUPercent()
				}
			}(i, c.ID)
		}
		wg.Wait()

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result) //nolint:errcheck
	})
}
