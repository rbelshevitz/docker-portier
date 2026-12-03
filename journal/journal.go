// Package journal stores durable export and import transaction state.
package journal

import (
	"encoding/json"
	"errors"
	"os"
	"time"
)

type Operation struct {
	Version               int               `json:"version"`
	Operation             string            `json:"operation"`
	State                 string            `json:"state"`
	ArchivePath           string            `json:"archive_path"`
	ProjectDir            string            `json:"project_dir"`
	ProjectName           string            `json:"project_name"`
	StartedAt             string            `json:"started_at"`
	UpdatedAt             string            `json:"updated_at"`
	StoppedByPortier      bool              `json:"stopped_by_portier"`
	StopObservedNoForce   bool              `json:"stop_observed_without_force"`
	PreExportHook         string            `json:"pre_export_hook,omitempty"`
	PostExportHook        string            `json:"post_export_hook,omitempty"`
	RestartAttempted      bool              `json:"restart_attempted"`
	RestartCompleted      bool              `json:"restart_completed"`
	TargetBackup          string            `json:"target_backup,omitempty"`
	CreatedVolumes        []string          `json:"created_volumes,omitempty"`
	ComposeMayHaveStarted bool              `json:"compose_may_have_started,omitempty"`
	ExistingVolumeBackups map[string]string `json:"existing_volume_backups,omitempty"`
	ImagesLoaded          bool              `json:"images_loaded"`
	Error                 string            `json:"error,omitempty"`
}

func Write(path string, operation Operation) error {
	operation.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	data, err := json.MarshalIndent(operation, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".partial"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	file, err := os.OpenFile(tmp, os.O_WRONLY, 0)
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	syncErr := file.Sync()
	closeErr := file.Close()
	if syncErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		if syncErr != nil {
			return syncErr
		}
		return closeErr
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func Update(path string, operation *Operation, state string, operationErr error) error {
	operation.State = state
	operation.Error = ""
	if operationErr != nil {
		operation.Error = operationErr.Error()
	}
	return Write(path, *operation)
}

func Read(path string) (Operation, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Operation{}, err
	}
	var operation Operation
	if err := json.Unmarshal(data, &operation); err != nil {
		return Operation{}, err
	}
	if operation.Version != 1 || (operation.Operation != "export" && operation.Operation != "import") {
		return Operation{}, errors.New("unsupported journal")
	}
	return operation, nil
}
