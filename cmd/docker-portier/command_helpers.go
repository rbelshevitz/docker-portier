package main

import (
	"context"
	"errors"
	"os"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func writeCommandOutput(ctx context.Context, path string, args ...string) error {
	if len(args) == 0 {
		return errors.New("command is required")
	}
	data, err := commandOutputBytes(ctx, "", args[0], args[1:]...)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func commandOutput(ctx context.Context, dir, name string, args ...string) (string, error) {
	return dockerops.Output(ctx, dir, name, args...)
}

func commandOutputBytes(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	return dockerops.OutputBytes(ctx, dir, name, args...)
}

func run(ctx context.Context, dir, name string, args ...string) error {
	return dockerops.Run(ctx, dir, name, args...)
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
