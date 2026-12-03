package main

import journalstore "github.com/rbelshevitz/docker-portier/journal"

func writeOperationJournal(path string, journal operationJournal) error {
	return journalstore.Write(path, journal)
}

func updateOperationJournal(path string, journal *operationJournal, state string, operationErr error) error {
	return journalstore.Update(path, journal, state, operationErr)
}
