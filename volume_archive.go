package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func archiveVolumes(ctx context.Context, stage string, volumes []string, helper string, workers int) error {
	if len(volumes) == 0 {
		return nil
	}
	if workers > len(volumes) {
		workers = len(volumes)
	}
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu       sync.Mutex
		next     int
		firstErr error
		wg       sync.WaitGroup
	)
	worker := func() {
		defer wg.Done()
		for {
			mu.Lock()
			if next >= len(volumes) || firstErr != nil {
				mu.Unlock()
				return
			}
			volume := volumes[next]
			next++
			mu.Unlock()
			fmt.Println("Archiving volume:", volume)
			path := filepath.Join(stage, "volumes", volume+".tar")
			if err := dockerops.ArchiveVolume(workCtx, volume, path, helper); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("archive volume %s: %w", volume, err)
					cancel()
				}
				mu.Unlock()
				return
			}
		}
	}
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go worker()
	}
	wg.Wait()
	return firstErr
}
