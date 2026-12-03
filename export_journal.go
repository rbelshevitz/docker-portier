package main

import (
	"fmt"
	"time"
)

func prepareExportJournal(output, projectDir, projectName, preHook, postHook string) (string, *operationJournal, error) {
	journalPath := output + ".journal.json"
	if fileExists(journalPath) {
		return "", nil, fmt.Errorf("unfinished export journal exists: %s; inspect it before starting another export", journalPath)
	}
	journal := &operationJournal{Version: 1, Operation: "export", State: "preflight", ArchivePath: output, ProjectDir: projectDir, ProjectName: projectName, StartedAt: time.Now().UTC().Format(time.RFC3339Nano), PreExportHook: preHook, PostExportHook: postHook}
	if err := writeOperationJournal(journalPath, *journal); err != nil {
		return "", nil, fmt.Errorf("write export journal: %w", err)
	}
	return journalPath, journal, nil
}
