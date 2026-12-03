package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func stopExportProject(ctx context.Context, projectDir, projectName, journalPath string, journal *operationJournal, opts exportOptions) (running bool, stopped bool, graceful bool, captureMode string, err error) {
	running, err = dockerops.ComposeHasContainers(ctx, projectDir, projectName)
	if err != nil {
		return
	}
	var containerIDs []string
	containerIDs, err = dockerops.ComposeContainerIDs(ctx, projectDir, projectName)
	if err != nil {
		return
	}
	running = len(containerIDs) > 0
	captureMode = "already-stopped"
	if !opts.NoStop && running {
		_ = updateOperationJournal(journalPath, journal, "stopping", nil)
		fmt.Println("WARNING: export will stop the running Compose project to capture a consistent snapshot; it will be started again after archive verification.")
		fmt.Println("Use --no-stop only when the application provides its own consistency guarantees.")
		fmt.Println("Stopping project for a consistent snapshot...")
		stopped = true
		if opts.StopTimeout < 1 {
			err = errors.New("stop-timeout must be at least 1 second")
			return
		}
		if err = dockerops.Compose(ctx, projectDir, projectName, "stop", "--timeout", strconv.Itoa(opts.StopTimeout)); err != nil {
			return
		}
		graceful, err = dockerops.ContainersStoppedGracefully(ctx, containerIDs)
		if err != nil {
			return
		}
		if !graceful {
			err = errors.New("export stopped a container forcefully or it was OOM-killed; refusing to claim a consistent snapshot")
			return
		}
		journal.StoppedByPortier = true
		journal.StopObservedNoForce = true
		captureMode = "stopped-without-force-observed"
	} else if opts.NoStop && running {
		fmt.Println("WARNING: --no-stop leaves the running project active; the archive may contain an inconsistent application state.")
		captureMode = "no-stop-running"
	}
	return
}
