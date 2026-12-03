package main

import (
	"context"
	"fmt"
	"os"
)

type exportLifecycle struct {
	journalPath      string
	journal          *operationJournal
	stopped          bool
	gracefulStop     bool
	restoreAttempted bool
}

func newExportLifecycle(output, projectDir, projectName, preHook, postHook string) (*exportLifecycle, error) {
	journalPath, journal, err := prepareExportJournal(output, projectDir, projectName, preHook, postHook)
	if err != nil {
		return nil, err
	}
	return &exportLifecycle{journalPath: journalPath, journal: journal}, nil
}

func (l *exportLifecycle) close(retErr *error) {
	if *retErr != nil {
		l.journal.StoppedByPortier = l.stopped
		l.journal.StopObservedNoForce = l.gracefulStop
		_ = updateOperationJournal(l.journalPath, l.journal, "failed", *retErr)
		return
	}
	_ = os.Remove(l.journalPath)
}

func (l *exportLifecycle) runPreHook(ctx context.Context, hook, projectDir, projectName string) error {
	if hook == "" {
		return nil
	}
	if err := updateOperationJournal(l.journalPath, l.journal, "pre-hook", nil); err != nil {
		return fmt.Errorf("update export journal: %w", err)
	}
	return runExportHook(ctx, hook, projectDir, projectName, "pre-export")
}

func (l *exportLifecycle) stop(ctx context.Context, projectDir, projectName string, opts exportOptions) (running bool, captureMode string, err error) {
	running, l.stopped, l.gracefulStop, captureMode, err = stopExportProject(ctx, projectDir, projectName, l.journalPath, l.journal, opts)
	return
}

func (l *exportLifecycle) restartIfNeeded(projectDir, projectName string) error {
	if !l.stopped || l.restoreAttempted {
		return nil
	}
	l.restoreAttempted = true
	l.journal.RestartAttempted = true
	_ = updateOperationJournal(l.journalPath, l.journal, "restarting", nil)
	if err := restartExportedProject(projectDir, projectName); err != nil {
		_ = updateOperationJournal(l.journalPath, l.journal, "restart-failed", err)
		return fmt.Errorf("restart project after export: %w", err)
	}
	l.journal.RestartCompleted = true
	_ = updateOperationJournal(l.journalPath, l.journal, "restarted", nil)
	return nil
}
