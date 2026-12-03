package main

import (
	"encoding/json"

	archiveformat "github.com/rbelshevitz/docker-portier/archiveformat"
	journalstore "github.com/rbelshevitz/docker-portier/journal"
)

const (
	formatVersion = archiveformat.FormatVersion
	defaultHelper = "busybox:1.38.0"
)

var version = "0.4"

type Manifest = archiveformat.Manifest
type FileRecord = archiveformat.FileRecord
type SourceFileRecord = archiveformat.SourceFileRecord
type ImageRecord = archiveformat.ImageRecord
type VolumeRecord = archiveformat.VolumeRecord
type BindMountRecord = archiveformat.BindMountRecord
type deploymentFinding = archiveformat.Finding
type findingSeverity = archiveformat.FindingSeverity
type operationJournal = journalstore.Operation

type exportOptions struct {
	ConfigPath         string
	ProjectDir         string
	Output             string
	ProjectName        string
	IncludeSecrets     bool
	NoStop             bool
	StopTimeout        int
	HelperImage        string
	Compression        string
	CompressionThreads int
	Workers            int
	Platform           string
	Encrypt            bool
	PassphraseFile     string
	IncludeImages      bool
	PublicEnv          []string
	SensitiveEnv       []string
	StrictEnv          bool
	PreExportHook      string
	PostExportHook     string
}

type exportConfig struct {
	Version            int      `yaml:"version"`
	ProjectDir         string   `yaml:"project_dir"`
	Output             string   `yaml:"output"`
	IncludeSecrets     *bool    `yaml:"include_secrets"`
	IncludeImages      *bool    `yaml:"include_images"`
	NoStop             *bool    `yaml:"no_stop"`
	StopTimeout        int      `yaml:"stop_timeout"`
	HelperImage        string   `yaml:"helper_image"`
	Compression        string   `yaml:"compression"`
	CompressionThreads int      `yaml:"compression_threads"`
	Workers            int      `yaml:"workers"`
	Platform           string   `yaml:"platform"`
	PublicEnv          []string `yaml:"public_env"`
	SensitiveEnv       []string `yaml:"sensitive_env"`
	StrictEnv          bool     `yaml:"strict_env"`
	PreExportHook      string   `yaml:"pre_export_hook"`
	PostExportHook     string   `yaml:"post_export_hook"`
}

type envPolicy struct {
	Public    map[string]bool
	Sensitive map[string]bool
	Strict    bool
}

type importOptions struct {
	Target                  string
	Start                   bool
	NoStart                 bool
	Wait                    bool
	NoWait                  bool
	WaitTimeout             int
	Force                   bool
	HelperImage             string
	PassphraseFile          string
	AllowPull               bool
	SnapshotExistingVolumes bool
	CloneVolumes            bool
}

type volumeBackup struct {
	ArchivePath string
	HelperImage string
}

type nowOptions struct {
	All  bool
	JSON bool
}

type planOptions struct {
	ProjectDir string
	JSON       bool
}

type deploymentPlan struct {
	Project         string              `json:"project"`
	ProjectDir      string              `json:"project_dir"`
	ComposeFile     string              `json:"compose_file"`
	DockerContext   string              `json:"docker_context"`
	DockerArch      string              `json:"docker_arch,omitempty"`
	StorageDriver   string              `json:"storage_driver,omitempty"`
	DockerHost      string              `json:"docker_host,omitempty"`
	DaemonLocal     bool                `json:"daemon_local"`
	FreeBytes       uint64              `json:"free_bytes,omitempty"`
	FreeInodes      uint64              `json:"free_inodes,omitempty"`
	Running         bool                `json:"running"`
	Containers      []nowContainer      `json:"containers,omitempty"`
	Images          []string            `json:"images,omitempty"`
	DeclaredVolumes []string            `json:"declared_volumes,omitempty"`
	CapturedVolumes []nowMount          `json:"captured_volumes,omitempty"`
	BindMounts      []nowMount          `json:"bind_mounts,omitempty"`
	Networks        []string            `json:"networks,omitempty"`
	ExternalNetwork []string            `json:"external_networks,omitempty"`
	ExternalVolumes []string            `json:"external_volumes,omitempty"`
	ArchiveTree     []string            `json:"archive_tree,omitempty"`
	Warnings        []string            `json:"warnings,omitempty"`
	Findings        []deploymentFinding `json:"findings,omitempty"`
}

type composeProject struct {
	Name        string         `json:"name"`
	Status      string         `json:"status"`
	ConfigFiles string         `json:"config_files"`
	Containers  []nowContainer `json:"containers,omitempty"`
	Volumes     []nowMount     `json:"volumes,omitempty"`
	BindMounts  []nowMount     `json:"bind_mounts,omitempty"`
	Networks    []string       `json:"networks,omitempty"`
}

type composeConfigModel struct {
	Services map[string]struct {
		Image           string          `json:"image"`
		Build           json.RawMessage `json:"build"`
		StopGracePeriod string          `json:"stop_grace_period"`
	} `json:"services"`
	Volumes map[string]struct {
		External bool   `json:"external"`
		Name     string `json:"name"`
	} `json:"volumes"`
	Networks map[string]struct {
		External bool   `json:"external"`
		Name     string `json:"name"`
	} `json:"networks"`
}

type nowContainer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Service string `json:"service,omitempty"`
	Image   string `json:"image"`
	State   string `json:"state"`
	Status  string `json:"status"`
	Health  string `json:"health,omitempty"`
}

type nowMount struct {
	Name        string `json:"name,omitempty"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	ReadOnly    bool   `json:"read_only"`
}
