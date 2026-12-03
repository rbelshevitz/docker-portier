package main

import "context"

type targetPreflightReport struct {
	Archive          string   `json:"archive"`
	Target           string   `json:"target"`
	Project          string   `json:"project"`
	DockerVersion    string   `json:"docker_version,omitempty"`
	Platform         string   `json:"platform,omitempty"`
	StorageDriver    string   `json:"storage_driver,omitempty"`
	DockerRootDir    string   `json:"docker_root_dir,omitempty"`
	HelperImage      string   `json:"helper_image,omitempty"`
	HelperAvailable  bool     `json:"helper_available"`
	HelperEmbedded   bool     `json:"helper_embedded"`
	FreeBytes        uint64   `json:"free_bytes,omitempty"`
	FreeInodes       uint64   `json:"free_inodes,omitempty"`
	DockerFreeBytes  uint64   `json:"docker_free_bytes,omitempty"`
	PayloadBytes     uint64   `json:"payload_bytes,omitempty"`
	ArchiveBytes     uint64   `json:"archive_bytes,omitempty"`
	EffectiveUID     uint32   `json:"effective_uid"`
	EffectiveGID     uint32   `json:"effective_gid"`
	DockerRootless   bool     `json:"docker_rootless"`
	UsernsRemap      bool     `json:"userns_remap"`
	SELinuxEnabled   bool     `json:"selinux_enabled"`
	UIDGIDPolicy     string   `json:"uid_gid_policy,omitempty"`
	TargetOwnerUID   uint32   `json:"target_owner_uid,omitempty"`
	TargetOwnerGID   uint32   `json:"target_owner_gid,omitempty"`
	TargetMode       uint32   `json:"target_mode,omitempty"`
	TargetWritable   bool     `json:"target_writable"`
	CheckedPath      string   `json:"checked_path,omitempty"`
	MissingImages    []string `json:"missing_images,omitempty"`
	ExistingVolumes  []string `json:"existing_volumes,omitempty"`
	ExistingNetworks []string `json:"existing_networks,omitempty"`
	Warnings         []string `json:"warnings,omitempty"`
}

func runTargetPreflight(ctx context.Context, archivePath, target, passphraseFile string, allowPull, cloneVolumes bool) (targetPreflightReport, error) {
	report := targetPreflightReport{Archive: archivePath}
	passphrase, err := archivePassphrase(archivePath, passphraseFile)
	if err != nil {
		return report, err
	}
	stage, cleanup, err := unpackToTemp(archivePath, passphrase)
	if err != nil {
		return report, err
	}
	defer cleanup()
	if err := verifyStage(stage); err != nil {
		return report, err
	}
	manifest, err := readManifest(stage)
	if err != nil {
		return report, err
	}
	if err := validateManifest(manifest); err != nil {
		return report, err
	}
	if err := rejectExternalBindMounts(manifest); err != nil {
		return report, err
	}
	if err := rejectExternalVolumes(manifest); err != nil {
		return report, err
	}
	report.Project = manifest.ProjectName
	if _, err = preparePreflightTarget(&report, target); err != nil {
		return report, err
	}
	if err := populatePreflightDocker(ctx, &report, archivePath, manifest); err != nil {
		return report, err
	}
	if err := populatePreflightResources(ctx, &report, manifest, allowPull, cloneVolumes); err != nil {
		return report, err
	}
	return report, nil
}
