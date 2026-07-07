package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

const apiVersion = "v1.47"

// DockerClient fetches container info from the Docker daemon via unix socket.
type DockerClient interface {
	ListContainers() ([]ContainerSummary, error)
	GetContainerStats(id string) (*ContainerStats, error)
}

// Client talks to the Docker daemon over a unix socket.
type Client struct {
	http    *http.Client
	baseURL string
}

// NewClient creates a Client that dials the given unix socket path.
func NewClient(socketPath string) *Client {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
		},
	}
	return &Client{
		http:    &http.Client{Transport: transport, Timeout: 10 * time.Second},
		baseURL: "http://localhost",
	}
}

// NewClientFromEnv creates a Client using DOCKER_SOCKET env var,
// defaulting to /var/run/docker.sock.
func NewClientFromEnv() *Client {
	sock := os.Getenv("DOCKER_SOCKET")
	if sock == "" {
		sock = "/var/run/docker.sock"
	}
	return NewClient(sock)
}

// ListContainers returns all containers (running and stopped).
func (c *Client) ListContainers() ([]ContainerSummary, error) {
	resp, err := c.http.Get(c.baseURL + "/" + apiVersion + "/containers/json?all=1")
	if err != nil {
		return nil, fmt.Errorf("docker list containers: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("docker API returned %d", resp.StatusCode)
	}
	var containers []ContainerSummary
	if err := json.NewDecoder(resp.Body).Decode(&containers); err != nil {
		return nil, fmt.Errorf("decode container list: %w", err)
	}
	return containers, nil
}

// GetContainerStats returns a single non-streaming stats snapshot for the
// given container ID.
func (c *Client) GetContainerStats(id string) (*ContainerStats, error) {
	url := fmt.Sprintf("%s/%s/containers/%s/stats?stream=false", c.baseURL, apiVersion, id)
	resp, err := c.http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("docker stats %s: %w", id, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("docker stats API returned %d", resp.StatusCode)
	}
	var stats ContainerStats
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
		return nil, fmt.Errorf("decode stats: %w", err)
	}
	return &stats, nil
}
