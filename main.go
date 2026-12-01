package main

import (
	"archive/tar"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"filippo.io/age"
	"github.com/klauspost/compress/zstd"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"
)

const (
	formatVersion = 1
	defaultHelper = "busybox:1.38.0"
)

// version is injected by the release build with -ldflags=-X=main.version=...
// Local development builds intentionally identify themselves as dev.
var version = "dev"
var colorEnabled bool

const (
	ansiReset  = "\033[0m"
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
	ansiRed    = "\033[31m"
	ansiCyan   = "\033[36m"
)

type Manifest struct {
	FormatVersion       int               `json:"format_version"`
	ToolVersion         string            `json:"tool_version"`
	CreatedAt           string            `json:"created_at"`
	ProjectName         string            `json:"project_name"`
	ComposeFile         string            `json:"compose_file"`
	Consistency         string            `json:"consistency"`
	IncludeSecrets      bool              `json:"include_secrets"`
	Compression         string            `json:"compression"`
	CompressionThreads  int               `json:"compression_threads"`
	Platform            string            `json:"platform,omitempty"`
	Encrypted           bool              `json:"encrypted,omitempty"`
	DockerContext       string            `json:"docker_context,omitempty"`
	DockerHost          string            `json:"docker_host,omitempty"`
	ImagesEmbedded      bool              `json:"images_embedded"`
	HelperImage         string            `json:"helper_image,omitempty"`
	HelperImageEmbedded bool              `json:"helper_image_embedded"`
	ImageRefs           []string          `json:"image_refs,omitempty"`
	ImageInventory      []ImageRecord     `json:"image_inventory,omitempty"`
	Images              []string          `json:"images,omitempty"`
	DeclaredVolumes     []string          `json:"declared_volumes,omitempty"`
	Volumes             []VolumeRecord    `json:"volumes,omitempty"`
	BindMounts          []BindMountRecord `json:"bind_mounts,omitempty"`
	Files               []FileRecord      `json:"files"`
}

type FileRecord struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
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

type exportOptions struct {
	ConfigPath         string
	ProjectDir         string
	Output             string
	ProjectName        string
	IncludeSecrets     bool
	NoStop             bool
	HelperImage        string
	Compression        string
	CompressionThreads int
	Workers            int
	Platform           string
	Encrypt            bool
	PassphraseFile     string
	IncludeImages      bool
}

type exportConfig struct {
	Version            int    `yaml:"version"`
	ProjectDir         string `yaml:"project_dir"`
	Output             string `yaml:"output"`
	IncludeSecrets     *bool  `yaml:"include_secrets"`
	IncludeImages      *bool  `yaml:"include_images"`
	NoStop             *bool  `yaml:"no_stop"`
	HelperImage        string `yaml:"helper_image"`
	Compression        string `yaml:"compression"`
	CompressionThreads int    `yaml:"compression_threads"`
	Workers            int    `yaml:"workers"`
	Platform           string `yaml:"platform"`
}

type importOptions struct {
	Target         string
	Start          bool
	NoStart        bool
	Wait           bool
	NoWait         bool
	WaitTimeout    int
	Force          bool
	HelperImage    string
	PassphraseFile string
}

var showVersion bool

var rootCmd = &cobra.Command{
	Use:          "docker-portier",
	Short:        "Portable Docker Compose deployment archives",
	Long:         "Portable Docker Compose deployment archives.\nAuthor: Roman Belshevitz",
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if showVersion {
			fmt.Printf("docker-portier %s\nAuthor: Roman Belshevitz\n", version)
			return nil
		}
		return cmd.Help()
	},
}

func init() {
	rootCmd.Flags().BoolVarP(&showVersion, "version", "V", false, "Print version and author")
	rootCmd.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		out := cmd.OutOrStdout()
		fmt.Fprintln(out, "Portable Docker Compose deployment archives.")
		fmt.Fprintln(out, "Author: Roman Belshevitz")
		fmt.Fprintln(out, "\nUsage:\n  docker-portier COMMAND [flags]")
		fmt.Fprintln(out, "\nTypical workflow:")
		fmt.Fprintln(out, "  docker-portier now")
		fmt.Fprintln(out, "  docker-portier plan PROJECT")
		fmt.Fprintln(out, "  docker-portier export PROJECT --project-dir DIR -o ARCHIVE")
		fmt.Fprintln(out, "  docker-portier verify ARCHIVE")
		fmt.Fprintln(out, "  docker-portier import ARCHIVE --target DIR")
		fmt.Fprintln(out, "\nCommands:")
		for _, child := range cmd.Commands() {
			if !child.IsAvailableCommand() || child.Name() == "completion" || child.Name() == "help" {
				continue
			}
			fmt.Fprintf(out, "  %-10s %s\n", child.Name(), child.Short)
		}
		fmt.Fprintln(out, "\nFlags:")
		fmt.Fprint(out, cmd.LocalNonPersistentFlags().FlagUsages())
		fmt.Fprintln(out, "\nUse \"docker-portier COMMAND --help\" for command details.")
	})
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
	Project         string         `json:"project"`
	ProjectDir      string         `json:"project_dir"`
	ComposeFile     string         `json:"compose_file"`
	DockerContext   string         `json:"docker_context"`
	DockerArch      string         `json:"docker_arch,omitempty"`
	StorageDriver   string         `json:"storage_driver,omitempty"`
	DockerHost      string         `json:"docker_host,omitempty"`
	DaemonLocal     bool           `json:"daemon_local"`
	FreeBytes       uint64         `json:"free_bytes,omitempty"`
	FreeInodes      uint64         `json:"free_inodes,omitempty"`
	Running         bool           `json:"running"`
	Containers      []nowContainer `json:"containers,omitempty"`
	Images          []string       `json:"images,omitempty"`
	DeclaredVolumes []string       `json:"declared_volumes,omitempty"`
	CapturedVolumes []nowMount     `json:"captured_volumes,omitempty"`
	BindMounts      []nowMount     `json:"bind_mounts,omitempty"`
	Networks        []string       `json:"networks,omitempty"`
	ExternalNetwork []string       `json:"external_networks,omitempty"`
	ExternalVolumes []string       `json:"external_volumes,omitempty"`
	ArchiveTree     []string       `json:"archive_tree,omitempty"`
	Warnings        []string       `json:"warnings,omitempty"`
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
		Image string          `json:"image"`
		Build json.RawMessage `json:"build"`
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

func main() {
	colorEnabled = term.IsTerminal(int(os.Stdout.Fd())) && os.Getenv("NO_COLOR") == "" && os.Getenv("CI") == ""
	rootCmd.AddCommand(nowCommand(), planCommand(), exportCommand(), inspectCommand(), verifyCommand(), importCommand())
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func planCommand() *cobra.Command {
	var opts planOptions
	cmd := &cobra.Command{
		Use:   "plan PROJECT",
		Short: "Review a Compose deployment before export",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			plan, err := buildDeploymentPlan(cmd.Context(), args[0], opts)
			if err != nil {
				return err
			}
			if opts.JSON {
				data, err := json.MarshalIndent(plan, "", "  ")
				if err != nil {
					return err
				}
				fmt.Println(string(data))
				return nil
			}
			printDeploymentPlan(plan)
			return nil
		},
	}
	cmd.Flags().StringVarP(&opts.ProjectDir, "project-dir", "p", ".", "Compose project directory")
	cmd.Flags().BoolVar(&opts.JSON, "json", false, "Print machine-readable JSON")
	return cmd
}

func buildDeploymentPlan(ctx context.Context, project string, opts planOptions) (deploymentPlan, error) {
	plan := deploymentPlan{Project: project}
	projectDir, err := filepath.Abs(opts.ProjectDir)
	if err != nil {
		return plan, err
	}
	plan.ProjectDir = projectDir
	plan.FreeBytes, plan.FreeInodes = filesystemFree(projectDir)
	composeFile, err := findComposeFile(projectDir)
	if err != nil {
		return plan, err
	}
	plan.ComposeFile = composeFile
	if err := run(ctx, projectDir, "docker", "compose", "-p", project, "config", "-q"); err != nil {
		return plan, fmt.Errorf("invalid Compose configuration: %w", err)
	}
	config, err := composeConfig(ctx, projectDir, project)
	if err != nil {
		return plan, err
	}
	var model composeConfigModel
	if err := json.Unmarshal(config, &model); err != nil {
		return plan, fmt.Errorf("parse Compose model: %w", err)
	}
	for name, network := range model.Networks {
		if network.External {
			if network.Name != "" {
				plan.ExternalNetwork = append(plan.ExternalNetwork, network.Name)
			} else {
				plan.ExternalNetwork = append(plan.ExternalNetwork, name)
			}
		}
	}
	sort.Strings(plan.ExternalNetwork)
	for name, volume := range model.Volumes {
		if volume.External {
			if volume.Name != "" {
				plan.ExternalVolumes = append(plan.ExternalVolumes, volume.Name)
			} else {
				plan.ExternalVolumes = append(plan.ExternalVolumes, name)
			}
		}
	}
	sort.Strings(plan.ExternalVolumes)

	plan.DockerContext, plan.DockerHost, plan.DaemonLocal = dockerContextInfo(ctx)
	var info struct {
		Architecture string `json:"Architecture"`
		Driver       string `json:"Driver"`
	}
	if infoJSON, infoErr := commandOutput(ctx, "", "docker", "info", "--format", "{{json .}}"); infoErr == nil {
		_ = json.Unmarshal([]byte(infoJSON), &info)
		plan.DockerArch = info.Architecture
		plan.StorageDriver = info.Driver
	}

	plan.Containers, err = discoverProjectContainers(ctx, project)
	if err != nil {
		return plan, err
	}
	plan.Running = false
	for _, container := range plan.Containers {
		if strings.EqualFold(container.State, "running") {
			plan.Running = true
		}
		if container.Health == "none" || container.Health == "" {
			plan.Warnings = append(plan.Warnings, "service "+container.Service+" has no healthcheck")
		}
	}
	plan.Images, err = composeImages(ctx, projectDir, project)
	if err != nil {
		return plan, err
	}
	plan.DeclaredVolumes, err = composeDeclaredVolumes(ctx, projectDir, project)
	if err != nil {
		return plan, err
	}
	plan.CapturedVolumes, plan.BindMounts, err = inspectProjectMountsAsNow(ctx, projectDir, project)
	if err != nil {
		return plan, err
	}
	for _, mount := range plan.BindMounts {
		if !pathWithin(projectDir, mount.Source) {
			plan.Warnings = append(plan.Warnings, "bind mount is outside project directory: "+mount.Source)
		}
	}
	if len(plan.CapturedVolumes) < len(plan.DeclaredVolumes) {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("only %d of %d declared volumes are attached to containers", len(plan.CapturedVolumes), len(plan.DeclaredVolumes)))
	}
	if len(plan.ExternalNetwork) > 0 {
		plan.Warnings = append(plan.Warnings, "external networks are not bundled: "+strings.Join(plan.ExternalNetwork, ", "))
	}
	if len(plan.ExternalVolumes) > 0 {
		plan.Warnings = append(plan.Warnings, "external volumes require manual preparation: "+strings.Join(plan.ExternalVolumes, ", "))
	}
	if !plan.DaemonLocal {
		plan.Warnings = append(plan.Warnings, "Docker daemon is remote; export must run on the daemon host")
	}
	if fileExists(filepath.Join(projectDir, ".env")) {
		plan.Warnings = append(plan.Warnings, ".env exists and is excluded unless --include-secrets is used")
	}
	plan.ArchiveTree = plannedArchiveTree(plan)
	return plan, nil
}

func plannedArchiveTree(plan deploymentPlan) []string {
	tree := []string{
		"manifest.json",
		"checksums.sha256",
		"project/",
		"images/",
		"volumes/",
		"bind-mounts/",
		"metadata/",
	}
	tree[3] = "images/images.tar (helper; app images optional)"
	for _, volume := range plan.CapturedVolumes {
		tree = append(tree, "volumes/"+volume.Name+".tar")
	}
	for i := range plan.BindMounts {
		tree = append(tree, fmt.Sprintf("bind-mounts/%03d/", i))
	}
	return tree
}

func inspectProjectMountsAsNow(ctx context.Context, dir, project string) ([]nowMount, []nowMount, error) {
	containers, err := discoverProjectContainers(ctx, project)
	if err != nil {
		return nil, nil, err
	}
	volumes, binds := map[string]nowMount{}, map[string]nowMount{}
	for _, container := range containers {
		mounts, _, err := inspectContainerRuntime(ctx, container.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, mount := range mounts {
			if mount.Name != "" {
				volumes[mount.Name] = mount
			} else {
				binds[mount.Source+"\x00"+mount.Destination] = mount
			}
		}
	}
	var volumeList, bindList []nowMount
	for _, mount := range volumes {
		volumeList = append(volumeList, mount)
	}
	for _, mount := range binds {
		bindList = append(bindList, mount)
	}
	sort.Slice(volumeList, func(a, b int) bool { return volumeList[a].Name < volumeList[b].Name })
	sort.Slice(bindList, func(a, b int) bool { return bindList[a].Source < bindList[b].Source })
	return volumeList, bindList, nil
}

func pathWithin(root, path string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	pathAbs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, pathAbs)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func dockerContextInfo(ctx context.Context) (name, host string, local bool) {
	name, _ = commandOutput(ctx, "", "docker", "context", "show")
	name = strings.TrimSpace(name)
	if name == "" {
		name = "default"
	}
	data, err := commandOutput(ctx, "", "docker", "context", "inspect", name)
	if err != nil {
		return name, "", true
	}
	var rows []struct {
		Endpoints map[string]struct {
			Host string `json:"Host"`
		} `json:"Endpoints"`
	}
	if json.Unmarshal([]byte(data), &rows) == nil && len(rows) > 0 {
		host = rows[0].Endpoints["docker"].Host
	}
	local = host == "" || strings.HasPrefix(host, "unix://")
	return name, host, local
}

func printDeploymentPlan(plan deploymentPlan) {
	fmt.Printf("Deployment: %s\n", plan.Project)
	fmt.Printf("Compose: %s\n", plan.ComposeFile)
	dockerHost := "local"
	if !plan.DaemonLocal {
		dockerHost = "another host"
	}
	fmt.Printf("Docker host: %s\n", dockerHost)
	fmt.Printf("Filesystem free: %s, %d inodes\n", humanBytes(plan.FreeBytes), plan.FreeInodes)
	fmt.Printf("State: %s\n", map[bool]string{true: "running", false: "stopped"}[plan.Running])
	fmt.Printf("Containers: %d\nImages: %d\nDeclared volumes: %d\nCaptured volumes: %d\nBind mounts: %d\nExternal networks: %d\nExternal volumes: %d\n", len(plan.Containers), len(plan.Images), len(plan.DeclaredVolumes), len(plan.CapturedVolumes), len(plan.BindMounts), len(plan.ExternalNetwork), len(plan.ExternalVolumes))
	fmt.Println("Archive tree:")
	for _, path := range plan.ArchiveTree {
		fmt.Println("  ", path)
	}
	if len(plan.CapturedVolumes) > 0 {
		fmt.Println("Volumes:")
		for _, volume := range plan.CapturedVolumes {
			fmt.Printf("  - %s -> %s%s\n", volume.Name, volume.Destination, mountMode(volume))
		}
	}
	for _, warning := range plan.Warnings {
		fmt.Println(colorize(ansiYellow, "Warning: "+warning))
	}
	if len(plan.Warnings) == 0 {
		fmt.Println(colorize(ansiGreen, "Plan looks safe to review."))
	}
}

func filesystemFree(path string) (bytes, inodes uint64) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0
	}
	return stat.Bavail * uint64(stat.Bsize), stat.Ffree
}

func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	for _, suffix := range []string{"KiB", "MiB", "GiB", "TiB"} {
		value /= unit
		if value < unit || suffix == "TiB" {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%d B", n)
}

func nowCommand() *cobra.Command {
	var opts nowOptions
	cmd := &cobra.Command{
		Use:   "now",
		Short: "Show Docker Compose deployments currently known to the host",
		RunE: func(cmd *cobra.Command, args []string) error {
			projects, err := discoverProjects(cmd.Context(), opts.All)
			if err != nil {
				return err
			}
			if opts.JSON {
				data, err := json.MarshalIndent(projects, "", "  ")
				if err != nil {
					return err
				}
				fmt.Println(string(data))
				return nil
			}
			printProjects(projects)
			return nil
		},
	}
	cmd.Flags().BoolVar(&opts.All, "all", false, "Include stopped Compose deployments")
	cmd.Flags().BoolVar(&opts.JSON, "json", false, "Print machine-readable JSON")
	return cmd
}

func discoverProjects(ctx context.Context, all bool) ([]composeProject, error) {
	args := []string{"compose", "ls"}
	if all {
		args = append(args, "--all")
	}
	args = append(args, "--format", "json")
	out, err := commandOutput(ctx, "", "docker", args...)
	if err != nil {
		return nil, err
	}
	var rawProjects []struct {
		Name        string `json:"Name"`
		Status      string `json:"Status"`
		ConfigFiles string `json:"ConfigFiles"`
	}
	if err := json.Unmarshal([]byte(out), &rawProjects); err != nil {
		return nil, fmt.Errorf("parse docker compose ls: %w", err)
	}
	projects := make([]composeProject, 0, len(rawProjects))
	for _, raw := range rawProjects {
		projects = append(projects, composeProject{Name: raw.Name, Status: raw.Status, ConfigFiles: raw.ConfigFiles})
	}
	for index := range projects {
		containers, err := discoverProjectContainers(ctx, projects[index].Name)
		if err != nil {
			return nil, err
		}
		projects[index].Containers = containers
		seenVolumes, seenBinds, seenNetworks := map[string]bool{}, map[string]bool{}, map[string]bool{}
		for _, container := range containers {
			mounts, networks, err := inspectContainerRuntime(ctx, container.ID)
			if err != nil {
				return nil, err
			}
			for _, mount := range mounts {
				if mount.Name != "" && !seenVolumes[mount.Name] {
					seenVolumes[mount.Name] = true
					projects[index].Volumes = append(projects[index].Volumes, mount)
				}
				if mount.Name == "" && !seenBinds[mount.Source+"\x00"+mount.Destination] {
					seenBinds[mount.Source+"\x00"+mount.Destination] = true
					projects[index].BindMounts = append(projects[index].BindMounts, mount)
				}
			}
			for _, network := range networks {
				if !seenNetworks[network] {
					seenNetworks[network] = true
					projects[index].Networks = append(projects[index].Networks, network)
				}
			}
		}
		sort.Slice(projects[index].Volumes, func(a, b int) bool { return projects[index].Volumes[a].Name < projects[index].Volumes[b].Name })
		sort.Slice(projects[index].BindMounts, func(a, b int) bool {
			return projects[index].BindMounts[a].Source < projects[index].BindMounts[b].Source
		})
		sort.Strings(projects[index].Networks)
	}
	return projects, nil
}

func discoverProjectContainers(ctx context.Context, project string) ([]nowContainer, error) {
	format := `{{json .}}`
	out, err := commandOutput(ctx, "", "docker", "ps", "-a", "--filter", "label=com.docker.compose.project="+project, "--format", format)
	if err != nil {
		return nil, err
	}
	var containers []nowContainer
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		var row struct {
			ID     string `json:"ID"`
			Names  string `json:"Names"`
			Image  string `json:"Image"`
			State  string `json:"State"`
			Status string `json:"Status"`
			Health string `json:"HealthStatus"`
			Labels string `json:"Labels"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, fmt.Errorf("parse docker container: %w", err)
		}
		labels := parseDockerLabels(row.Labels)
		containers = append(containers, nowContainer{ID: row.ID, Name: row.Names, Service: labels["com.docker.compose.service"], Image: row.Image, State: row.State, Status: row.Status, Health: row.Health})
	}
	return containers, nil
}

func inspectContainerRuntime(ctx context.Context, id string) ([]nowMount, []string, error) {
	out, err := commandOutput(ctx, "", "docker", "inspect", id)
	if err != nil {
		return nil, nil, err
	}
	var rows []struct {
		Mounts []struct {
			Type        string `json:"Type"`
			Name        string `json:"Name"`
			Source      string `json:"Source"`
			Destination string `json:"Destination"`
			RW          bool   `json:"RW"`
		} `json:"Mounts"`
		NetworkSettings struct {
			Networks map[string]struct{} `json:"Networks"`
		} `json:"NetworkSettings"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("container disappeared during inspect: %s", id)
	}
	var mounts []nowMount
	for _, mount := range rows[0].Mounts {
		if mount.Type != "volume" && mount.Type != "bind" {
			continue
		}
		mounts = append(mounts, nowMount{Name: mount.Name, Source: mount.Source, Destination: mount.Destination, ReadOnly: !mount.RW})
	}
	var networks []string
	for network := range rows[0].NetworkSettings.Networks {
		networks = append(networks, network)
	}
	return mounts, networks, nil
}

func printProjects(projects []composeProject) {
	if len(projects) == 0 {
		fmt.Println("No Docker Compose deployments found.")
		return
	}
	fmt.Printf("Docker Compose deployments: %d\n\n", len(projects))
	for _, project := range projects {
		state := projectState(project.Status)
		stateColor := ansiYellow
		if state == "Running" {
			stateColor = ansiGreen
		}
		fmt.Printf("%s  %s [%s]\n", colorize(stateColor, projectStatusIcon(project.Status)), project.Name, colorize(stateColor, state))
		fmt.Printf("   status: %s\n", project.Status)
		if project.ConfigFiles != "" {
			fmt.Printf("   compose: %s\n", project.ConfigFiles)
		}
		fmt.Printf("   containers: %d\n", len(project.Containers))
		for _, container := range project.Containers {
			health := ""
			if container.Health != "" && container.Health != "none" {
				health = ", health=" + container.Health
			}
			containerState := stateLabel(container.State)
			containerColor := ansiYellow
			if containerState == "Running" {
				containerColor = ansiGreen
			}
			fmt.Printf("     %s %s (%s) [%s]: %s%s\n", colorize(containerColor, containerStatusIcon(container.State)), container.Name, container.Service, colorize(containerColor, containerState), container.Status, health)
		}
		if len(project.Volumes) > 0 {
			fmt.Println("   volumes:")
			for _, volume := range project.Volumes {
				fmt.Printf("     - %s -> %s%s\n", volume.Name, volume.Destination, mountMode(volume))
			}
		}
		if len(project.BindMounts) > 0 {
			fmt.Println("   bind mounts:")
			for _, mount := range project.BindMounts {
				fmt.Printf("     - %s -> %s%s\n", mount.Source, mount.Destination, mountMode(mount))
			}
		}
		if len(project.Networks) > 0 {
			fmt.Printf("   networks: %s\n", strings.Join(project.Networks, ", "))
		}
		fmt.Println()
	}
}

func parseDockerLabels(value string) map[string]string {
	labels := make(map[string]string)
	for _, item := range strings.Split(value, ",") {
		key, val, ok := strings.Cut(item, "=")
		if ok {
			labels[key] = val
		}
	}
	return labels
}

func projectStatusIcon(status string) string {
	if strings.HasPrefix(strings.ToLower(status), "running") {
		return "✓"
	}
	return "!"
}

func projectState(status string) string {
	if strings.HasPrefix(strings.ToLower(status), "running") {
		return "Running"
	}
	return "Stopped"
}

func containerStatusIcon(state string) string {
	if strings.EqualFold(state, "running") {
		return "✓"
	}
	return "!"
}

func stateLabel(state string) string {
	state = strings.ToLower(state)
	if state == "" {
		return "Unknown"
	}
	return strings.ToUpper(state[:1]) + state[1:]
}

func mountMode(mount nowMount) string {
	if mount.ReadOnly {
		return " (ro)"
	}
	return ""
}

func exportCommand() *cobra.Command {
	var opts exportOptions
	cmd := &cobra.Command{
		Use:   "export PROJECT",
		Short: "Export a Compose deployment to a portable archive",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.ProjectName = args[0]
			if opts.ConfigPath != "" {
				if err := applyExportConfig(&opts, cmd, opts.ConfigPath); err != nil {
					return err
				}
			}
			if opts.Output == "" {
				opts.Output = opts.ProjectName + "-" + time.Now().Format("2006-01-02") + ".portier.tar.zst"
			}
			if opts.Encrypt && !strings.HasSuffix(opts.Output, ".age") {
				opts.Output += ".age"
			}
			return exportProject(cmd.Context(), opts)
		},
	}
	cmd.Flags().StringVar(&opts.ConfigPath, "config", "", "Optional YAML export description")
	cmd.Flags().StringVarP(&opts.ProjectDir, "project-dir", "p", ".", "Compose project directory")
	cmd.Flags().StringVarP(&opts.Output, "output", "o", "", "Output archive path")
	cmd.Flags().BoolVar(&opts.IncludeSecrets, "include-secrets", false, "Include project .env files")
	cmd.Flags().BoolVar(&opts.IncludeImages, "include-images", false, "Include Docker images and all required layers")
	cmd.Flags().BoolVar(&opts.NoStop, "no-stop", false, "Do not stop the project during export")
	cmd.Flags().StringVar(&opts.HelperImage, "helper-image", defaultHelper, "Image used to archive volumes")
	cmd.Flags().StringVar(&opts.Compression, "compression", "default", "Zstandard profile: fastest, default, better, best")
	cmd.Flags().IntVar(&opts.CompressionThreads, "compression-threads", 1, "Maximum compression workers")
	cmd.Flags().IntVar(&opts.Workers, "workers", 1, "Maximum concurrent volume archivers")
	cmd.Flags().StringVar(&opts.Platform, "platform", "", "Image platform to export, for example linux/arm64")
	cmd.Flags().BoolVar(&opts.Encrypt, "encrypt", false, "Encrypt the archive with an interactive passphrase")
	cmd.Flags().StringVar(&opts.PassphraseFile, "passphrase-file", "", "Read the archive passphrase from a protected file")
	return cmd
}

func applyExportConfig(opts *exportOptions, cmd *cobra.Command, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config %s: %w", path, err)
	}
	var cfg exportConfig
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Version != 0 && cfg.Version != 1 {
		return fmt.Errorf("unsupported config version: %d", cfg.Version)
	}
	if !cmd.Flags().Changed("project-dir") && cfg.ProjectDir != "" {
		opts.ProjectDir = cfg.ProjectDir
	}
	if !cmd.Flags().Changed("output") && cfg.Output != "" {
		opts.Output = cfg.Output
	}
	if !cmd.Flags().Changed("include-secrets") && cfg.IncludeSecrets != nil {
		opts.IncludeSecrets = *cfg.IncludeSecrets
	}
	if !cmd.Flags().Changed("include-images") && cfg.IncludeImages != nil {
		opts.IncludeImages = *cfg.IncludeImages
	}
	if !cmd.Flags().Changed("no-stop") && cfg.NoStop != nil {
		opts.NoStop = *cfg.NoStop
	}
	if !cmd.Flags().Changed("helper-image") && cfg.HelperImage != "" {
		opts.HelperImage = cfg.HelperImage
	}
	if !cmd.Flags().Changed("compression") && cfg.Compression != "" {
		opts.Compression = cfg.Compression
	}
	if !cmd.Flags().Changed("compression-threads") && cfg.CompressionThreads != 0 {
		opts.CompressionThreads = cfg.CompressionThreads
	}
	if !cmd.Flags().Changed("workers") && cfg.Workers != 0 {
		opts.Workers = cfg.Workers
	}
	if !cmd.Flags().Changed("platform") && cfg.Platform != "" {
		opts.Platform = cfg.Platform
	}
	return nil
}

func progress(step, total int, message string) {
	fmt.Println(colorize(ansiCyan, fmt.Sprintf("[%d/%d] %s...", step, total, message)))
}

func colorize(code, value string) string {
	if !colorEnabled {
		return value
	}
	return code + value + ansiReset
}

func countLabel(count int, singular, plural string) string {
	if count == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %s", count, plural)
}

func treeSize(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	return total, err
}

func inspectCommand() *cobra.Command {
	var passphraseFile string
	cmd := &cobra.Command{
		Use:   "inspect ARCHIVE",
		Short: "Show archive manifest",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			passphrase, err := archivePassphrase(args[0], passphraseFile)
			if err != nil {
				return err
			}
			stage, cleanup, err := unpackToTemp(args[0], passphrase)
			if err != nil {
				return err
			}
			defer cleanup()
			manifest, err := readManifest(stage)
			if err != nil {
				return err
			}
			if err := validateManifest(manifest); err != nil {
				return err
			}
			pretty, _ := json.MarshalIndent(manifest, "", "  ")
			fmt.Println(string(pretty))
			return nil
		},
	}
	cmd.Flags().StringVar(&passphraseFile, "passphrase-file", "", "Read the archive passphrase from a protected file")
	return cmd
}

func verifyCommand() *cobra.Command {
	var passphraseFile string
	cmd := &cobra.Command{
		Use:   "verify ARCHIVE",
		Short: "Verify archive structure and SHA-256 checksums",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			passphrase, err := archivePassphrase(args[0], passphraseFile)
			if err != nil {
				return err
			}
			stage, cleanup, err := unpackToTemp(args[0], passphrase)
			if err != nil {
				return err
			}
			defer cleanup()
			if err := verifyStage(stage); err != nil {
				return err
			}
			fmt.Println(colorize(ansiGreen, "OK: "+args[0]))
			return nil
		},
	}
	cmd.Flags().StringVar(&passphraseFile, "passphrase-file", "", "Read the archive passphrase from a protected file")
	return cmd
}

func importCommand() *cobra.Command {
	var opts importOptions
	cmd := &cobra.Command{
		Use:   "import ARCHIVE",
		Short: "Restore a deployment archive",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return importArchive(cmd.Context(), args[0], opts)
		},
	}
	cmd.Flags().StringVarP(&opts.Target, "target", "t", "", "Target project directory")
	cmd.Flags().BoolVar(&opts.Start, "start", true, "Start the Compose project after restore (default)")
	cmd.Flags().BoolVar(&opts.NoStart, "no-start", false, "Restore without starting the Compose project")
	cmd.Flags().BoolVar(&opts.Wait, "wait", true, "Wait for services to be running or healthy after start (default)")
	cmd.Flags().BoolVar(&opts.NoWait, "no-wait", false, "Do not wait for service health after start")
	cmd.Flags().IntVar(&opts.WaitTimeout, "wait-timeout", 120, "Maximum seconds to wait for services")
	cmd.Flags().BoolVar(&opts.Force, "force", false, "Allow restoring into a non-empty target")
	cmd.Flags().StringVar(&opts.HelperImage, "helper-image", defaultHelper, "Image used to restore volumes")
	cmd.Flags().StringVar(&opts.PassphraseFile, "passphrase-file", "", "Read the archive passphrase from a protected file")
	_ = cmd.Flags().MarkHidden("start")
	_ = cmd.Flags().MarkHidden("wait")
	return cmd
}

func exportProject(ctx context.Context, opts exportOptions) (retErr error) {
	progress(1, 5, "Check project")
	projectDir, err := filepath.Abs(opts.ProjectDir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(projectDir); err != nil {
		return fmt.Errorf("project directory: %w", err)
	}
	_, _, daemonLocal := dockerContextInfo(ctx)
	if !daemonLocal {
		return errors.New("Docker is running on another host; run docker-portier on that host")
	}
	composeFile, err := findComposeFile(projectDir)
	if err != nil {
		return err
	}
	output, err := filepath.Abs(opts.Output)
	if err != nil {
		return err
	}
	if output == filepath.Join(projectDir, filepath.Base(output)) {
		return errors.New("output archive must not be inside the project directory")
	}
	passphrase, err := exportPassphrase(opts)
	if err != nil {
		return err
	}

	running, err := composePS(ctx, projectDir, opts.ProjectName, false)
	if err != nil {
		return err
	}
	if !opts.NoStop && running {
		fmt.Println("Stopping project for a consistent snapshot...")
		if err := compose(ctx, projectDir, opts.ProjectName, "stop"); err != nil {
			return err
		}
		defer func() {
			restartCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if err := compose(restartCtx, projectDir, opts.ProjectName, "start"); err != nil {
				retErr = errors.Join(retErr, fmt.Errorf("restart project after export: %w", err))
			}
		}()
	}

	stage, err := os.MkdirTemp("", "docker-portier-export-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	progress(2, 5, "Copy project; write metadata")
	if err := os.MkdirAll(filepath.Join(stage, "project"), 0o755); err != nil {
		return err
	}
	if err := copyProject(projectDir, filepath.Join(stage, "project"), opts.IncludeSecrets); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(stage, "images"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(stage, "volumes"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(stage, "bind-mounts"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(stage, "metadata"), 0o755); err != nil {
		return err
	}

	config, err := composeConfig(ctx, projectDir, opts.ProjectName)
	if err != nil {
		return err
	}
	var composeModel composeConfigModel
	if err := json.Unmarshal(config, &composeModel); err != nil {
		return fmt.Errorf("parse Compose model: %w", err)
	}
	if err := os.WriteFile(filepath.Join(stage, "metadata", "compose-config.json"), config, 0o600); err != nil {
		return err
	}
	if err := writeCommandOutput(ctx, filepath.Join(stage, "metadata", "docker-info.json"), "docker", "info", "--format", "{{json .}}"); err != nil {
		return err
	}

	imageRefs, err := composeImageRefs(ctx, projectDir, opts.ProjectName)
	if err != nil {
		return err
	}
	imageInventory := inspectImageInventory(ctx, imageRefs, composeModel, opts.IncludeImages)
	imageProgress := "Save helper image"
	if opts.IncludeImages {
		imageProgress = "Save images"
	}
	progress(3, 5, imageProgress)
	images := []string{opts.HelperImage}
	if opts.IncludeImages {
		images, err = composeImages(ctx, projectDir, opts.ProjectName)
		if err != nil {
			return err
		}
		if !contains(images, opts.HelperImage) {
			images = append(images, opts.HelperImage)
		}
	}
	if len(images) > 0 {
		args := []string{"image", "save"}
		if opts.Platform != "" {
			args = append(args, "--platform", opts.Platform)
		}
		args = append(args, "-o", filepath.Join(stage, "images", "images.tar"))
		args = append(args, images...)
		if err := run(ctx, projectDir, "docker", args...); err != nil {
			return err
		}
	}

	volumes, binds, err := inspectProjectMounts(ctx, projectDir, opts.ProjectName)
	if err != nil {
		return err
	}
	declaredVolumes, err := composeDeclaredVolumes(ctx, projectDir, opts.ProjectName)
	if err != nil {
		return err
	}
	if opts.Workers < 1 {
		return errors.New("workers must be at least 1")
	}
	progress(4, 5, fmt.Sprintf("Save %s, %s", countLabel(len(volumes), "volume", "volumes"), countLabel(len(binds), "bind mount", "bind mounts")))
	if err := archiveVolumes(ctx, stage, volumes, opts.HelperImage, opts.Workers); err != nil {
		return err
	}
	var archivedBinds []BindMountRecord
	for index, source := range binds {
		info, statErr := os.Stat(source)
		if statErr != nil {
			return fmt.Errorf("bind mount %s: %w", source, statErr)
		}
		if !info.IsDir() {
			if pathWithin(projectDir, source) {
				continue
			}
			return fmt.Errorf("external file bind mount is not supported: %s", source)
		}
		archivePath := filepath.Join("bind-mounts", fmt.Sprintf("%03d", index))
		if err := copyTree(source, filepath.Join(stage, archivePath), true); err != nil {
			return fmt.Errorf("bind mount %s: %w", source, err)
		}
		archivedBinds = append(archivedBinds, BindMountRecord{Source: source, External: !pathWithin(projectDir, source), ArchivePath: filepath.ToSlash(archivePath)})
	}

	manifest := Manifest{
		FormatVersion: formatVersion, ToolVersion: version, CreatedAt: time.Now().UTC().Format(time.RFC3339),
		ProjectName: opts.ProjectName, ComposeFile: filepath.ToSlash(filepath.Join("project", filepath.Base(composeFile))),
		Consistency: map[bool]string{true: "running", false: "stopped"}[opts.NoStop], IncludeSecrets: opts.IncludeSecrets,
		Compression: opts.Compression, CompressionThreads: opts.CompressionThreads, Platform: opts.Platform, Encrypted: opts.Encrypt,
		ImagesEmbedded: opts.IncludeImages, HelperImage: opts.HelperImage, HelperImageEmbedded: true, ImageRefs: imageRefs, ImageInventory: imageInventory, Images: images, DeclaredVolumes: declaredVolumes,
	}
	for _, volume := range volumes {
		composeName, _ := inspectVolumeComposeName(ctx, volume)
		external := composeModel.Volumes[composeName].External || composeModel.Volumes[volume].External
		manifest.Volumes = append(manifest.Volumes, VolumeRecord{Name: volume, ComposeName: composeName, External: external, ArchivePath: filepath.ToSlash(filepath.Join("volumes", volume+".tar")), HelperImage: opts.HelperImage})
	}
	manifest.BindMounts = archivedBinds
	if err := writeChecksumsAndManifest(stage, &manifest); err != nil {
		return err
	}
	progress(5, 5, "Write manifest; pack archive")
	ok, compression := zstd.EncoderLevelFromString(opts.Compression)
	if !ok {
		return fmt.Errorf("unsupported compression profile: %s", opts.Compression)
	}
	if opts.CompressionThreads < 1 {
		return errors.New("compression threads must be at least 1")
	}
	if err := packStage(stage, output, compression, opts.CompressionThreads, passphrase); err != nil {
		return err
	}
	if payloadBytes, sizeErr := treeSize(stage); sizeErr == nil {
		fmt.Println("Payload (before compression):", humanBytes(uint64(payloadBytes)))
	}
	if archiveInfo, statErr := os.Stat(output); statErr == nil {
		archiveLabel := "Archive (compressed)"
		if passphrase != "" {
			archiveLabel = "Archive (compressed + encrypted)"
		}
		fmt.Println(archiveLabel+":", humanBytes(uint64(archiveInfo.Size())))
	}
	fmt.Println(colorize(ansiGreen, "Created: "+output))
	return nil
}

func importArchive(ctx context.Context, archivePath string, opts importOptions) error {
	progress(1, 4, "Unpack; verify archive")
	passphrase, err := archivePassphrase(archivePath, opts.PassphraseFile)
	if err != nil {
		return err
	}
	stage, cleanup, err := unpackToTemp(archivePath, passphrase)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := verifyStage(stage); err != nil {
		return err
	}
	manifest, err := readManifest(stage)
	if err != nil {
		return err
	}
	if err := validateManifest(manifest); err != nil {
		return err
	}
	if err := rejectExternalBindMounts(manifest); err != nil {
		return err
	}
	if err := rejectExternalVolumes(manifest); err != nil {
		return err
	}
	progress(2, 4, "Restore project")
	if opts.NoStart {
		opts.Start = false
	}
	if opts.NoWait {
		opts.Wait = false
	}
	if opts.Target == "" {
		opts.Target = filepath.Join(".", manifest.ProjectName)
	}
	target, err := filepath.Abs(opts.Target)
	if err != nil {
		return err
	}
	if entries, _ := os.ReadDir(target); len(entries) > 0 && !opts.Force {
		return fmt.Errorf("target is not empty: %s (use --force to allow)", target)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	if err := copyTree(filepath.Join(stage, "project"), target, true); err != nil {
		return err
	}
	if imageTar := filepath.Join(stage, "images", "images.tar"); fileExists(imageTar) {
		fmt.Println("Loading images...")
		if err := run(ctx, "", "docker", "image", "load", "-i", imageTar); err != nil {
			return err
		}
	}
	progress(3, 4, fmt.Sprintf("Restore %s", countLabel(len(manifest.Volumes), "volume", "volumes")))
	for _, volume := range manifest.Volumes {
		composeName := volume.ComposeName
		if composeName == "" {
			composeName = volume.Name
		}
		exists, err := dockerVolumeExists(ctx, volume.Name)
		if err != nil {
			return err
		}
		if exists && !opts.Force {
			return fmt.Errorf("volume already exists: %s (use --force to replace its contents)", volume.Name)
		}
		if !exists {
			if err := run(ctx, "", "docker", "volume", "create",
				"--label", "com.docker.compose.project="+manifest.ProjectName,
				"--label", "com.docker.compose.volume="+composeName,
				volume.Name,
			); err != nil {
				return err
			}
		} else if err := clearVolume(ctx, volume.Name, volume.HelperImage); err != nil {
			return fmt.Errorf("clear existing volume %s: %w", volume.Name, err)
		}
		fmt.Println("Restoring volume:", volume.Name)
		helper := volume.HelperImage
		if helper == "" {
			helper = opts.HelperImage
		}
		if err := restoreVolume(ctx, volume.Name, filepath.Join(stage, filepath.FromSlash(volume.ArchivePath)), helper); err != nil {
			return err
		}
	}
	if opts.Start {
		progress(4, 4, "Start Compose")
		composeFile := filepath.Join(target, filepath.Base(filepath.FromSlash(manifest.ComposeFile)))
		args := []string{"compose", "-p", manifest.ProjectName, "-f", composeFile, "up", "-d"}
		if opts.Wait {
			if opts.WaitTimeout < 1 {
				return errors.New("wait-timeout must be at least 1 second")
			}
			args = append(args, "--wait", "--wait-timeout", strconv.Itoa(opts.WaitTimeout))
		}
		if err := run(ctx, target, "docker", args...); err != nil {
			return err
		}
	} else {
		progress(4, 4, "Restore staged; not started")
	}
	fmt.Println(colorize(ansiGreen, "Restored to: "+target))
	return nil
}

func verifyStage(stage string) error {
	manifest, err := readManifest(stage)
	if err != nil {
		return err
	}
	if manifest.FormatVersion != formatVersion {
		return fmt.Errorf("unsupported archive format: %d", manifest.FormatVersion)
	}
	if err := validateManifest(manifest); err != nil {
		return err
	}
	checksumFile, err := os.Open(filepath.Join(stage, "checksums.sha256"))
	if err != nil {
		return fmt.Errorf("checksums.sha256: %w", err)
	}
	defer checksumFile.Close()
	scanner := bufio.NewScanner(checksumFile)
	checked := 0
	checksumByPath := make(map[string]string)
	for scanner.Scan() {
		parts := strings.Fields(scanner.Text())
		if len(parts) != 2 {
			return fmt.Errorf("invalid checksum line: %q", scanner.Text())
		}
		path := filepath.FromSlash(parts[1])
		if !safeRelative(path) {
			return fmt.Errorf("unsafe checksum path: %s", parts[1])
		}
		if _, exists := checksumByPath[parts[1]]; exists {
			return fmt.Errorf("duplicate checksum path: %s", parts[1])
		}
		actual, err := hashFile(filepath.Join(stage, path))
		if err != nil {
			return fmt.Errorf("checksum %s: %w", parts[1], err)
		}
		if actual != parts[0] {
			return fmt.Errorf("checksum mismatch for %s", parts[1])
		}
		checksumByPath[parts[1]] = parts[0]
		checked++
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	manifestPaths := make(map[string]bool, len(manifest.Files))
	for _, record := range manifest.Files {
		if manifestPaths[record.Path] {
			return fmt.Errorf("duplicate manifest path: %s", record.Path)
		}
		manifestPaths[record.Path] = true
		path := filepath.Join(stage, filepath.FromSlash(record.Path))
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("manifest file missing: %s", record.Path)
		}
		if info.Size() != record.Size {
			return fmt.Errorf("manifest size mismatch for %s: got %d, want %d", record.Path, info.Size(), record.Size)
		}
		actual, err := hashFile(path)
		if err != nil {
			return fmt.Errorf("manifest hash %s: %w", record.Path, err)
		}
		if actual != record.SHA256 {
			return fmt.Errorf("manifest hash mismatch for %s", record.Path)
		}
		if checksumByPath[record.Path] != record.SHA256 {
			return fmt.Errorf("manifest/checksum disagreement for %s", record.Path)
		}
	}
	for path := range checksumByPath {
		if path != "manifest.json" && !manifestPaths[path] {
			return fmt.Errorf("checksum has no manifest entry: %s", path)
		}
	}
	fmt.Printf("Verified %d checksums and %d manifest files\n", checked, len(manifest.Files))
	return nil
}

func writeChecksumsAndManifest(stage string, manifest *Manifest) error {
	var records []FileRecord
	err := filepath.WalkDir(stage, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Base(path) == "manifest.json" || filepath.Base(path) == "checksums.sha256" {
			return nil
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		hash, err := hashFile(path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		records = append(records, FileRecord{Path: filepath.ToSlash(rel), Size: info.Size(), SHA256: hash})
		return nil
	})
	if err != nil {
		return err
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Path < records[j].Path })
	manifest.Files = records
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(filepath.Join(stage, "manifest.json"), data, 0o600); err != nil {
		return err
	}
	manifestHash, err := hashFile(filepath.Join(stage, "manifest.json"))
	if err != nil {
		return err
	}
	checksums := make([]string, 0, len(records)+2)
	for _, record := range records {
		checksums = append(checksums, record.SHA256+"  "+record.Path)
	}
	checksums = append(checksums, manifestHash+"  manifest.json", "")
	return os.WriteFile(filepath.Join(stage, "checksums.sha256"), []byte(strings.Join(checksums, "\n")), 0o600)
}

func packStage(stage, output string, level zstd.EncoderLevel, threads int, passphrase string) error {
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return err
	}
	partial := output + ".partial"
	_ = os.Remove(partial)
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Close()
		if err != nil {
			_ = os.Remove(partial)
		}
	}()
	var encrypted io.WriteCloser
	var compressed io.Writer = f
	if passphrase != "" {
		recipient, recipientErr := age.NewScryptRecipient(passphrase)
		if recipientErr != nil {
			return recipientErr
		}
		encrypted, err = age.Encrypt(f, recipient)
		if err != nil {
			return err
		}
		compressed = encrypted
	}
	zw, err := zstd.NewWriter(compressed,
		zstd.WithEncoderLevel(level),
		zstd.WithEncoderConcurrency(threads),
		zstd.WithEncoderCRC(true),
		zstd.WithLowerEncoderMem(true),
	)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(zw)
	err = filepath.WalkDir(stage, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == stage {
			return nil
		}
		rel, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlinks in project archive are not supported: %s", name)
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = name
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if entry.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(tw, in)
		return err
	})
	if closeErr := tw.Close(); err == nil {
		err = closeErr
	}
	if closeErr := zw.Close(); err == nil {
		err = closeErr
	}
	if encrypted != nil {
		if closeErr := encrypted.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		return err
	}
	if syncErr := f.Sync(); syncErr != nil {
		_ = os.Remove(partial)
		return syncErr
	}
	if closeErr := f.Close(); closeErr != nil {
		_ = os.Remove(partial)
		return closeErr
	}
	if err := os.Rename(partial, output); err != nil {
		_ = os.Remove(partial)
		return err
	}
	return err
}

func exportPassphrase(opts exportOptions) (string, error) {
	if !opts.Encrypt {
		return "", nil
	}
	return readPassphrase(opts.PassphraseFile, true)
}

func archivePassphrase(path, passphraseFile string) (string, error) {
	if !strings.HasSuffix(strings.ToLower(path), ".age") {
		return "", nil
	}
	return readPassphrase(passphraseFile, false)
}

func readPassphrase(path string, confirm bool) (string, error) {
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read passphrase file: %w", err)
		}
		passphrase := strings.TrimSpace(string(data))
		if passphrase == "" {
			return "", errors.New("passphrase file is empty")
		}
		return passphrase, nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", errors.New("encrypted archive requires --passphrase-file when stdin is not a terminal")
	}
	fmt.Print("Passphrase: ")
	first, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return "", fmt.Errorf("read passphrase: %w", err)
	}
	if len(first) == 0 {
		return "", errors.New("passphrase must not be empty")
	}
	if confirm {
		fmt.Print("Confirm passphrase: ")
		second, secondErr := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if secondErr != nil {
			return "", fmt.Errorf("read passphrase confirmation: %w", secondErr)
		}
		if string(first) != string(second) {
			return "", errors.New("passphrases do not match")
		}
	}
	return string(first), nil
}

func unpackToTemp(archivePath, passphrase string) (string, func(), error) {
	stage, err := os.MkdirTemp("", "docker-portier-archive-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(stage) }
	f, err := os.Open(archivePath)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	var decrypted io.Reader = f
	var identity *age.ScryptIdentity
	if passphrase != "" {
		identity, err = age.NewScryptIdentity(passphrase)
		if err != nil {
			f.Close()
			cleanup()
			return "", nil, err
		}
		decrypted, err = age.Decrypt(f, identity)
		if err != nil {
			f.Close()
			cleanup()
			return "", nil, fmt.Errorf("decrypt archive: %w", err)
		}
	}
	zr, err := zstd.NewReader(decrypted, zstd.WithDecoderConcurrency(1))
	if err != nil {
		f.Close()
		cleanup()
		return "", nil, err
	}
	completed := false
	defer func() {
		if !completed {
			zr.Close()
			_ = f.Close()
			cleanup()
		}
	}()
	tr := tar.NewReader(zr)
	entries := make(map[string]bool)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			f.Close()
			zr.Close()
			cleanup()
			return "", nil, err
		}
		if !safeRelative(filepath.FromSlash(header.Name)) {
			f.Close()
			zr.Close()
			cleanup()
			return "", nil, fmt.Errorf("unsafe archive path: %s", header.Name)
		}
		if entries[header.Name] {
			f.Close()
			zr.Close()
			cleanup()
			return "", nil, fmt.Errorf("duplicate archive path: %s", header.Name)
		}
		entries[header.Name] = true
		dest := filepath.Join(stage, filepath.FromSlash(header.Name))
		if header.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				f.Close()
				zr.Close()
				cleanup()
				return "", nil, err
			}
			continue
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			return "", nil, fmt.Errorf("unsupported archive entry type for %s", header.Name)
		}
		if header.Size < 0 {
			return "", nil, fmt.Errorf("invalid negative size for archive entry: %s", header.Name)
		}
		freeBytes, freeInodes := filesystemFree(stage)
		if freeInodes < 1 {
			return "", nil, fmt.Errorf("not enough free inodes while unpacking %s", header.Name)
		}
		if uint64(header.Size) > freeBytes {
			return "", nil, fmt.Errorf("not enough free space while unpacking %s: need %s, have %s", header.Name, humanBytes(uint64(header.Size)), humanBytes(freeBytes))
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			f.Close()
			zr.Close()
			cleanup()
			return "", nil, err
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, fs.FileMode(header.Mode)&0o777)
		if err != nil {
			f.Close()
			zr.Close()
			cleanup()
			return "", nil, err
		}
		_, copyErr := io.Copy(out, tr)
		closeErr := out.Close()
		if copyErr != nil {
			f.Close()
			zr.Close()
			cleanup()
			return "", nil, copyErr
		}
		if closeErr != nil {
			f.Close()
			zr.Close()
			cleanup()
			return "", nil, closeErr
		}
	}
	zr.Close()
	f.Close()
	completed = true
	return stage, cleanup, nil
}

func readManifest(stage string) (Manifest, error) {
	var m Manifest
	data, err := os.ReadFile(filepath.Join(stage, "manifest.json"))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, err
	}
	return m, nil
}

func validateManifest(manifest Manifest) error {
	if manifest.ProjectName == "" || manifest.ProjectName == "." || manifest.ProjectName == ".." ||
		strings.ContainsAny(manifest.ProjectName, `/\\`) {
		return fmt.Errorf("unsafe project name in manifest: %q", manifest.ProjectName)
	}
	composePath := filepath.ToSlash(filepath.Clean(filepath.FromSlash(manifest.ComposeFile)))
	if !safeRelative(filepath.FromSlash(manifest.ComposeFile)) || !strings.HasPrefix(composePath, "project/") {
		return fmt.Errorf("unsafe Compose path in manifest: %q", manifest.ComposeFile)
	}
	for _, volume := range manifest.Volumes {
		if !safeRelative(filepath.FromSlash(volume.ArchivePath)) || !strings.HasPrefix(volume.ArchivePath, "volumes/") {
			return fmt.Errorf("unsafe volume archive path: %q", volume.ArchivePath)
		}
	}
	for _, bind := range manifest.BindMounts {
		if !safeRelative(filepath.FromSlash(bind.ArchivePath)) || !strings.HasPrefix(bind.ArchivePath, "bind-mounts/") {
			return fmt.Errorf("unsafe bind mount archive path: %q", bind.ArchivePath)
		}
		if bind.External && !filepath.IsAbs(bind.Source) {
			return fmt.Errorf("external bind mount source is not absolute: %q", bind.Source)
		}
	}
	for _, record := range manifest.Files {
		if !safeRelative(filepath.FromSlash(record.Path)) {
			return fmt.Errorf("unsafe manifest file path: %q", record.Path)
		}
	}
	return nil
}

func rejectExternalBindMounts(manifest Manifest) error {
	var sources []string
	for _, bind := range manifest.BindMounts {
		if bind.External {
			sources = append(sources, bind.Source)
		}
	}
	if len(sources) == 0 {
		return nil
	}
	sort.Strings(sources)
	return fmt.Errorf("archive contains external bind mounts (%s); restore them manually before starting Compose", strings.Join(sources, ", "))
}

func rejectExternalVolumes(manifest Manifest) error {
	var names []string
	for _, volume := range manifest.Volumes {
		if volume.External {
			names = append(names, volume.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	return fmt.Errorf("archive contains external volumes (%s); prepare them manually before restore", strings.Join(names, ", "))
}

func copyProject(source, dest string, includeSecrets bool) error {
	return copyTreeFiltered(source, dest, func(rel string, entry fs.DirEntry) bool {
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
			return false
		}
		if !includeSecrets && (filepath.Base(rel) == ".env" || strings.HasPrefix(filepath.Base(rel), ".env.")) {
			return false
		}
		return true
	})
}

func copyTree(source, dest string, allowSecrets bool) error {
	return copyTreeFiltered(source, dest, func(rel string, entry fs.DirEntry) bool { return allowSecrets || filepath.Base(rel) != ".env" })
}

func copyTreeFiltered(source, dest string, keep func(string, fs.DirEntry) bool) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dest, 0o755)
		}
		if !keep(rel, entry) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		target := filepath.Join(dest, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode()&0o777)
		if err != nil {
			_ = in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		inputCloseErr := in.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if inputCloseErr != nil {
			return inputCloseErr
		}
		return closeErr
	})
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func findComposeFile(dir string) (string, error) {
	for _, name := range []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"} {
		path := filepath.Join(dir, name)
		if fileExists(path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("no Compose file found in %s; pass --project-dir with the Compose project path", dir)
}

func compose(ctx context.Context, dir, project string, args ...string) error {
	base := []string{"compose", "-p", project}
	base = append(base, args...)
	return run(ctx, dir, "docker", base...)
}

func composePS(ctx context.Context, dir, project string, quiet bool) (bool, error) {
	args := []string{"compose", "-p", project, "ps", "-q"}
	out, err := commandOutput(ctx, dir, "docker", args...)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

func composeConfig(ctx context.Context, dir, project string) ([]byte, error) {
	return commandOutputBytes(ctx, dir, "docker", "compose", "-p", project, "config", "--format", "json")
}

func composeImages(ctx context.Context, dir, project string) ([]string, error) {
	out, err := commandOutput(ctx, dir, "docker", "compose", "-p", project, "images", "-q")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var images []string
	for _, line := range strings.Fields(out) {
		if line != "" && !seen[line] {
			seen[line] = true
			images = append(images, line)
		}
	}
	return images, nil
}

func composeImageRefs(ctx context.Context, dir, project string) ([]string, error) {
	out, err := commandOutput(ctx, dir, "docker", "compose", "-p", project, "config", "--images")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var refs []string
	for _, line := range strings.Fields(out) {
		if line != "" && !seen[line] {
			seen[line] = true
			refs = append(refs, line)
		}
	}
	sort.Strings(refs)
	return refs, nil
}

func inspectImageInventory(ctx context.Context, refs []string, model composeConfigModel, embedded bool) []ImageRecord {
	buildRefs := make(map[string]bool)
	for _, service := range model.Services {
		if len(service.Build) > 0 && string(service.Build) != "null" && service.Image != "" {
			buildRefs[service.Image] = true
		}
	}
	var inventory []ImageRecord
	for _, ref := range refs {
		record := ImageRecord{Reference: ref, Source: "registry", Embedded: false}
		if buildRefs[ref] {
			record.Source = "build"
		}
		data, err := commandOutput(ctx, "", "docker", "image", "inspect", ref, "--format", "{{json .}}")
		if err == nil {
			var image struct {
				ID           string   `json:"Id"`
				RepoDigests  []string `json:"RepoDigests"`
				Architecture string   `json:"Architecture"`
				OS           string   `json:"Os"`
				Size         int64    `json:"Size"`
			}
			if json.Unmarshal([]byte(data), &image) == nil {
				record.AvailableLocally = true
				record.Embedded = embedded
				record.ID = image.ID
				record.RepoDigests = image.RepoDigests
				record.Size = image.Size
				if image.OS != "" || image.Architecture != "" {
					record.Platform = image.OS + "/" + image.Architecture
				}
			}
		}
		inventory = append(inventory, record)
	}
	return inventory
}

func composeDeclaredVolumes(ctx context.Context, dir, project string) ([]string, error) {
	out, err := commandOutput(ctx, dir, "docker", "compose", "-p", project, "config", "--volumes")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var volumes []string
	for _, line := range strings.Fields(out) {
		if !seen[line] {
			seen[line] = true
			volumes = append(volumes, line)
		}
	}
	sort.Strings(volumes)
	return volumes, nil
}

func inspectProjectMounts(ctx context.Context, dir, project string) ([]string, []string, error) {
	out, err := commandOutput(ctx, dir, "docker", "compose", "-p", project, "ps", "-aq")
	if err != nil {
		return nil, nil, err
	}
	volumeSet, bindSet := map[string]bool{}, map[string]bool{}
	for _, id := range strings.Fields(out) {
		data, err := commandOutput(ctx, "", "docker", "inspect", id)
		if err != nil {
			return nil, nil, err
		}
		var rows []struct {
			Mounts []struct {
				Type   string `json:"Type"`
				Name   string `json:"Name"`
				Source string `json:"Source"`
			} `json:"Mounts"`
		}
		if err := json.Unmarshal([]byte(data), &rows); err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			for _, mount := range row.Mounts {
				switch mount.Type {
				case "volume":
					if mount.Name != "" {
						volumeSet[mount.Name] = true
					}
				case "bind":
					if mount.Source != "" {
						bindSet[mount.Source] = true
					}
				}
			}
		}
	}
	var volumes, binds []string
	for name := range volumeSet {
		volumes = append(volumes, name)
	}
	for source := range bindSet {
		binds = append(binds, source)
	}
	sort.Strings(volumes)
	sort.Strings(binds)
	return volumes, binds, nil
}

func inspectVolumeComposeName(ctx context.Context, volume string) (string, error) {
	data, err := commandOutput(ctx, "", "docker", "volume", "inspect", volume)
	if err != nil {
		return "", err
	}
	var rows []struct {
		Labels map[string]string `json:"Labels"`
	}
	if err := json.Unmarshal([]byte(data), &rows); err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return "", nil
	}
	return rows[0].Labels["com.docker.compose.volume"], nil
}

func archiveVolume(ctx context.Context, volume, output, helper string) error {
	f, err := os.Create(output)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "-v", volume+":/volume:ro", helper, "tar", "-C", "/volume", "-cf", "-", ".")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		return err
	}
	_, copyErr := io.Copy(f, stdout)
	waitErr := cmd.Wait()
	if copyErr != nil {
		return copyErr
	}
	return waitErr
}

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
			if err := archiveVolume(workCtx, volume, path, helper); err != nil {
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

func restoreVolume(ctx context.Context, volume, archivePath, helper string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "-i", "-v", volume+":/volume", helper, "tar", "-C", "/volume", "-xf", "-")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return err
	}
	_, copyErr := io.Copy(stdin, f)
	closeErr := stdin.Close()
	waitErr := cmd.Wait()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	return waitErr
}

func dockerVolumeExists(ctx context.Context, volume string) (bool, error) {
	out, err := commandOutput(ctx, "", "docker", "volume", "ls", "--format", "{{.Name}}")
	if err != nil {
		return false, err
	}
	return contains(strings.Fields(out), volume), nil
}

func clearVolume(ctx context.Context, volume, helper string) error {
	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none", "-v", volume+":/volume", helper,
		"sh", "-c", "find /volume -mindepth 1 -maxdepth 1 -exec rm -rf -- {} +")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func writeCommandOutput(ctx context.Context, path string, args ...string) error {
	if len(args) == 0 {
		return errors.New("command is required")
	}
	data, err := commandOutputBytes(ctx, "", args[0], args[1:]...)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
func commandOutput(ctx context.Context, dir, name string, args ...string) (string, error) {
	data, err := commandOutputBytes(ctx, dir, name, args...)
	return string(data), err
}
func commandOutputBytes(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stderr = os.Stderr
	return cmd.Output()
}
func run(ctx context.Context, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
func fileExists(path string) bool { _, err := os.Stat(path); return err == nil }
func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
func safeRelative(path string) bool {
	if path == "." || filepath.IsAbs(path) {
		return false
	}
	clean := filepath.Clean(path)
	return clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator))
}

// Keep flag imported in generated builds where Cobra's shell completion is not used yet.
var _ = flag.ErrHelp
