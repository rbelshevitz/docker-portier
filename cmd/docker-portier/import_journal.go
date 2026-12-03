package main

import (
	"fmt"
	"time"
)

func prepareImportJournal(target, archivePath, projectName string) (string, *operationJournal, error) {
	journalPath := target + ".portier-import.journal.json"
	if fileExists(journalPath) {
		return "", nil, fmt.Errorf("unfinished import journal exists: %s; inspect it before starting another import", journalPath)
	}
	journal := &operationJournal{Version: 1, Operation: "import", State: "preflight", ArchivePath: archivePath, ProjectDir: target, ProjectName: projectName, StartedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	if err := writeOperationJournal(journalPath, *journal); err != nil {
		return "", nil, fmt.Errorf("write import journal: %w", err)
	}
	return journalPath, journal, nil
}
