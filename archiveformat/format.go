// Package archiveformat contains the Docker-independent v1 archive model.
package archiveformat

const FormatVersion = 1

type Manifest struct {
	FormatVersion            int                `json:"format_version"`
	ToolVersion              string             `json:"tool_version"`
	CreatedAt                string             `json:"created_at"`
	ProjectName              string             `json:"project_name"`
	SourceProjectDir         string             `json:"source_project_dir,omitempty"`
	ComposeFile              string             `json:"compose_file"`
	SourceFiles              []SourceFileRecord `json:"source_files,omitempty"`
	Consistency              string             `json:"consistency"`
	CaptureMode              string             `json:"capture_mode"`
	StopTimeout              int                `json:"stop_timeout,omitempty"`
	StopObservedWithoutForce bool               `json:"stop_observed_without_force"`
	ApplicationConsistency   string             `json:"application_consistency"`
	IncludeSecrets           bool               `json:"include_secrets"`
	Compression              string             `json:"compression"`
	CompressionThreads       int                `json:"compression_threads"`
	Platform                 string             `json:"platform,omitempty"`
	Encrypted                bool               `json:"encrypted,omitempty"`
	DockerContext            string             `json:"docker_context,omitempty"`
	DockerHost               string             `json:"docker_host,omitempty"`
	ImagesEmbedded           bool               `json:"images_embedded"`
	HelperImage              string             `json:"helper_image,omitempty"`
	HelperImageEmbedded      bool               `json:"helper_image_embedded"`
	ImageRefs                []string           `json:"image_refs,omitempty"`
	ImageInventory           []ImageRecord      `json:"image_inventory,omitempty"`
	Images                   []string           `json:"images,omitempty"`
	DeclaredVolumes          []string           `json:"declared_volumes,omitempty"`
	Volumes                  []VolumeRecord     `json:"volumes,omitempty"`
	BindMounts               []BindMountRecord  `json:"bind_mounts,omitempty"`
	Findings                 []Finding          `json:"findings,omitempty"`
	Files                    []FileRecord       `json:"files"`
}

type FileRecord struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type SourceFileRecord struct {
	Kind        string `json:"kind"`
	SourcePath  string `json:"source_path"`
	ArchivePath string `json:"archive_path"`
}

type ImageRecord struct {
	Reference        string   `json:"reference"`
	Source           string   `json:"source"`
	Embedded         bool     `json:"embedded"`
	AvailableLocally bool     `json:"available_locally"`
	ID               string   `json:"id,omitempty"`
	RepoDigests      []string `json:"repo_digests,omitempty"`
	Platform         string   `json:"platform,omitempty"`
	Size             int64    `json:"size,omitempty"`
}

type VolumeRecord struct {
	Name        string `json:"name"`
	ComposeName string `json:"compose_name,omitempty"`
	ArchivePath string `json:"archive_path"`
	HelperImage string `json:"helper_image"`
	External    bool   `json:"external,omitempty"`
}

type BindMountRecord struct {
	Source      string `json:"source"`
	ArchivePath string `json:"archive_path"`
	External    bool   `json:"external,omitempty"`
}

type FindingSeverity string

type Finding struct {
	Code       string          `json:"code"`
	Severity   FindingSeverity `json:"severity"`
	Confidence string          `json:"confidence"`
	Service    string          `json:"service,omitempty"`
	Evidence   []string        `json:"evidence,omitempty"`
	Message    string          `json:"message"`
	Action     string          `json:"action"`
}
