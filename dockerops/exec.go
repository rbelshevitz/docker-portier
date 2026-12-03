// Package dockerops contains the process boundary used to talk to Docker.
package dockerops

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
)

// Info is the Docker daemon information used by preflight checks.
type Info struct {
	ServerVersion   string     `json:"ServerVersion"`
	OSType          string     `json:"OSType"`
	Architecture    string     `json:"Architecture"`
	Driver          string     `json:"Driver"`
	RootDir         string     `json:"DockerRootDir"`
	Rootless        bool       `json:"Rootless"`
	SecurityOptions []string   `json:"SecurityOptions"`
	DriverStatus    [][]string `json:"DriverStatus"`
}

// InspectInfo reads structured information about the Docker daemon.
func InspectInfo(ctx context.Context) (Info, error) {
	data, err := Output(ctx, "", "docker", "info", "--format", "{{json .}}")
	if err != nil {
		return Info{}, err
	}
	var info Info
	if err := json.Unmarshal([]byte(data), &info); err != nil {
		return Info{}, err
	}
	return info, nil
}

func Run(ctx context.Context, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func Output(ctx context.Context, dir, name string, args ...string) (string, error) {
	data, err := OutputBytes(ctx, dir, name, args...)
	return string(data), err
}

func OutputBytes(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

func Compose(ctx context.Context, dir, project string, args ...string) error {
	commandArgs := append([]string{"compose", "-p", project}, args...)
	return Run(ctx, dir, "docker", commandArgs...)
}

func ContextInfo(ctx context.Context) (name, host string, local bool) {
	name, _ = Output(ctx, "", "docker", "context", "show")
	name = strings.TrimSpace(name)
	if name == "" {
		name = "default"
	}
	data, err := Output(ctx, "", "docker", "context", "inspect", name)
	if err != nil {
		return name, "", true
	}
	var rows []struct {
		Endpoints map[string]struct {
			Host string `json:"Host"`
		} `json:"Endpoints"`
	}
	if json.Unmarshal([]byte(data), &rows) == nil && len(rows) > 0 {
		host = rows[0].Endpoints["docker"].Host
	}
	return name, host, host == "" || strings.HasPrefix(host, "unix://")
}
