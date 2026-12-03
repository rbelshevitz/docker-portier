package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFaultAfterVolumeRestoreSelector(t *testing.T) {
	t.Setenv("PORTIER_TEST_FAULT_AFTER_VOLUME_RESTORE", "appdata,cachedata")
	if err := testFaultAfterVolumeRestore("other"); err != nil {
		t.Fatalf("unexpected fault for unrelated volume: %v", err)
	}
	if err := testFaultAfterVolumeRestore("cachedata"); err == nil {
		t.Fatal("expected selected volume fault")
	}
	t.Setenv("PORTIER_TEST_FAULT_AFTER_VOLUME_RESTORE", "*")
	if err := testFaultAfterVolumeRestore("any"); err == nil {
		t.Fatal("expected wildcard volume fault")
	}
}

func validTestManifest() Manifest {
	return Manifest{
		FormatVersion: formatVersion,
		ProjectName:   "myapp",
		ComposeFile:   "project/compose.yaml",
		Volumes: []VolumeRecord{{
			Name:        "myapp_data",
			ArchivePath: "volumes/myapp_data.tar",
		}},
		BindMounts: []BindMountRecord{{
			Source:      "/srv/myapp/data",
			ArchivePath: "bind-mounts/000",
			External:    true,
		}},
		Files: []FileRecord{{Path: "project/compose.yaml"}},
	}
}

func TestValidateManifestRejectsUnsafePaths(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Manifest)
	}{
		{"project traversal", func(m *Manifest) { m.ProjectName = "../escape" }},
		{"compose traversal", func(m *Manifest) { m.ComposeFile = "project/../secret" }},
		{"volume traversal", func(m *Manifest) { m.Volumes[0].ArchivePath = "volumes/../../secret" }},
		{"bind traversal", func(m *Manifest) { m.BindMounts[0].ArchivePath = "bind-mounts/../../secret" }},
		{"external relative source", func(m *Manifest) { m.BindMounts[0].Source = "relative/path" }},
		{"file traversal", func(m *Manifest) { m.Files[0].Path = "../secret" }},
		{"duplicate volume path", func(m *Manifest) { m.Volumes = append(m.Volumes, m.Volumes[0]) }},
		{"duplicate bind path", func(m *Manifest) { m.BindMounts = append(m.BindMounts, m.BindMounts[0]) }},
		{"control file record", func(m *Manifest) { m.Files[0].Path = "manifest.json" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manifest := validTestManifest()
			test.edit(&manifest)
			if err := validateManifest(manifest); err == nil {
				t.Fatal("unsafe manifest was accepted")
			}
		})
	}
}

func TestVerifyStageRejectsUnlistedFiles(t *testing.T) {
	stage := t.TempDir()
	if err := os.MkdirAll(filepath.Join(stage, "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "project", "compose.yaml"), []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		FormatVersion: formatVersion,
		ProjectName:   "myapp",
		ComposeFile:   "project/compose.yaml",
	}
	if err := writeChecksumsAndManifest(stage, &manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "unexpected.txt"), []byte("not declared"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyStage(stage); err == nil || !strings.Contains(err.Error(), "unlisted file") {
		t.Fatalf("verify accepted an unlisted file: %v", err)
	}
}

func TestVerifyStageRejectsChecksumDisagreement(t *testing.T) {
	stage := t.TempDir()
	if err := os.MkdirAll(filepath.Join(stage, "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "project", "compose.yaml"), []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{FormatVersion: formatVersion, ProjectName: "myapp", ComposeFile: "project/compose.yaml"}
	if err := writeChecksumsAndManifest(stage, &manifest); err != nil {
		t.Fatal(err)
	}
	checksumPath := filepath.Join(stage, "checksums.sha256")
	data, err := os.ReadFile(checksumPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) < 2 {
		t.Fatal("checksum fixture is unexpectedly small")
	}
	lines[0] = strings.Repeat("a", 64) + "  project/compose.yaml"
	if err := os.WriteFile(checksumPath, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyStage(stage); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("verify accepted checksum disagreement: %v", err)
	}
}

func TestVerifyStageRequiresManifestChecksum(t *testing.T) {
	stage := t.TempDir()
	if err := os.MkdirAll(filepath.Join(stage, "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "project", "compose.yaml"), []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{FormatVersion: formatVersion, ProjectName: "myapp", ComposeFile: "project/compose.yaml"}
	if err := writeChecksumsAndManifest(stage, &manifest); err != nil {
		t.Fatal(err)
	}
	checksumPath := filepath.Join(stage, "checksums.sha256")
	data, err := os.ReadFile(checksumPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) < 2 {
		t.Fatal("checksum fixture is unexpectedly small")
	}
	if err := os.WriteFile(checksumPath, []byte(strings.Join(lines[:1], "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyStage(stage); err == nil || !strings.Contains(err.Error(), "missing manifest.json") {
		t.Fatalf("verify accepted a manifest without checksum: %v", err)
	}
}

func TestVerifyStageRejectsInvalidManifestRecord(t *testing.T) {
	stage := t.TempDir()
	if err := os.MkdirAll(filepath.Join(stage, "project"), 0o755); err != nil {
		t.Fatal(err)
	}
	composePath := filepath.Join(stage, "project", "compose.yaml")
	if err := os.WriteFile(composePath, []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{
		FormatVersion: formatVersion,
		ProjectName:   "myapp",
		ComposeFile:   "project/compose.yaml",
		Files:         []FileRecord{{Path: "project/compose.yaml", Size: -1, SHA256: "not-a-hash"}},
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "manifest.json"), append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	manifestHash, err := hashFile(filepath.Join(stage, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	composeHash, err := hashFile(composePath)
	if err != nil {
		t.Fatal(err)
	}
	checksums := composeHash + "  project/compose.yaml\n" + manifestHash + "  manifest.json\n"
	if err := os.WriteFile(filepath.Join(stage, "checksums.sha256"), []byte(checksums), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyStage(stage); err == nil || !strings.Contains(err.Error(), "invalid manifest record") {
		t.Fatalf("verify accepted invalid manifest record: %v", err)
	}
}

func TestVerifyStageRequiresComposePayload(t *testing.T) {
	stage := t.TempDir()
	manifest := Manifest{
		FormatVersion: formatVersion,
		ProjectName:   "myapp",
		ComposeFile:   "project/compose.yaml",
	}
	if err := writeChecksumsAndManifest(stage, &manifest); err != nil {
		t.Fatal(err)
	}
	if err := verifyStage(stage); err == nil || !strings.Contains(err.Error(), "required file") {
		t.Fatalf("verify accepted a manifest without Compose payload: %v", err)
	}
}

func TestVerifyStageRejectsUnsupportedFormat(t *testing.T) {
	stage := t.TempDir()
	manifest := Manifest{FormatVersion: formatVersion + 1, ProjectName: "myapp", ComposeFile: "project/compose.yaml"}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "manifest.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "checksums.sha256"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyStage(stage); err == nil || !strings.Contains(err.Error(), "unsupported archive format") {
		t.Fatalf("verify accepted unsupported format: %v", err)
	}
}

func TestValidV1Fixture(t *testing.T) {
	if err := verifyStage(filepath.Join("..", "..", "testdata", "archive-fixtures", "valid-v1")); err != nil {
		t.Fatalf("valid v1 fixture was rejected: %v", err)
	}
}

func TestCommittedArchiveFixtures(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"truncated-tar", "unexpected EOF"},
		{"checksum-disagreement", "checksum mismatch"},
		{"duplicate-path", "duplicate archive path"},
		{"extra-file", "unlisted file"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			archive := filepath.Join("..", "..", "testdata", "archive-fixtures", "cases", test.name+".tar.zst")
			stage, cleanup, unpackErr := unpackToTemp(archive, "")
			if unpackErr != nil {
				if !strings.Contains(strings.ToLower(unpackErr.Error()), strings.ToLower(test.want)) {
					t.Fatalf("unexpected unpack error: %v", unpackErr)
				}
				return
			}
			defer cleanup()
			if err := verifyStage(stage); err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(test.want)) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}

func TestSensitiveEnvironmentDetection(t *testing.T) {
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".env"), []byte("PORT=8080\nLOG_LEVEL=info\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if files, err := findSensitiveEnvFiles(project); err != nil || len(files) != 0 {
		t.Fatalf("safe environment file was classified as sensitive: files=%v err=%v", files, err)
	}
	if err := os.WriteFile(filepath.Join(project, ".env.production"), []byte("DATABASE_PASSWORD=not-printed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := findSensitiveEnvFiles(project)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != ".env.production" {
		t.Fatalf("sensitive environment file was not detected: %v", files)
	}
}

func TestEnvSafeAllowlist(t *testing.T) {
	policy := envPolicy{Public: map[string]bool{}, Sensitive: map[string]bool{}}
	for _, key := range []string{"PORT", "HOST", "LOG_LEVEL", "TZ", "NODE_ENV", "PUBLIC_URL"} {
		if envValueIsSensitive(key, "ordinary-value", policy) {
			t.Fatalf("safe environment key %s was classified as sensitive", key)
		}
	}
	if !envValueIsSensitive("PUBLIC_URL", "https://user:password@example.test", policy) {
		t.Fatal("credential-bearing URL must remain sensitive even for a safe key")
	}
	if !envValueIsSensitive("PORT", "ordinary-value", envPolicy{Strict: true, Public: map[string]bool{}, Sensitive: map[string]bool{}}) {
		t.Fatal("strict mode must classify safe keys as sensitive")
	}
}

func TestRedactSensitiveEnvironmentValues(t *testing.T) {
	project := t.TempDir()
	envPath := filepath.Join(project, ".env")
	original := "PORT=8080\nDATABASE_PASSWORD=do-not-copy\nPUBLIC_URL=https://example.test\n"
	if err := os.WriteFile(envPath, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := redactSensitiveEnvFiles(project); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Contains(got, "do-not-copy") || !strings.Contains(got, "DATABASE_PASSWORD=__PORTIER_SECRET_REQUIRED__") {
		t.Fatalf("sensitive value was not redacted: %q", got)
	}
	if !strings.Contains(got, "PORT=8080") || !strings.Contains(got, "PUBLIC_URL=https://example.test") {
		t.Fatalf("safe environment values were not preserved: %q", got)
	}
	found, err := containsRedactedSecrets(project)
	if err != nil || !found {
		t.Fatalf("redacted secret marker was not detected: found=%v err=%v", found, err)
	}
	if err := os.WriteFile(envPath, []byte("CUSTOM_VALUE=keep-me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	policy := envPolicy{Public: map[string]bool{"CUSTOM_VALUE": true}, Sensitive: map[string]bool{}}
	if err := redactSensitiveEnvFilesWithPolicy(project, policy); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "CUSTOM_VALUE=keep-me\n" {
		t.Fatalf("public env override was ignored: %q", data)
	}
}

func TestProjectEnvFilesReturnsAbsolutePaths(t *testing.T) {
	project := t.TempDir()
	nested := filepath.Join(project, "config")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, ".env"), []byte("PORT=8080\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, ".env.production"), []byte("MODE=prod\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := projectEnvFiles(project)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || !filepath.IsAbs(files[0]) || !filepath.IsAbs(files[1]) {
		t.Fatalf("unexpected env file paths: %v", files)
	}
}

func TestExportJournalIsAtomicAndReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.journal.json")
	want := operationJournal{Version: 1, Operation: "export", State: "capturing", ArchivePath: "/tmp/archive"}
	if err := writeOperationJournal(path, want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got operationJournal
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.State != want.State || got.ArchivePath != want.ArchivePath || got.UpdatedAt == "" {
		t.Fatalf("unexpected journal: %#v", got)
	}
	if _, err := os.Stat(path + ".partial"); !os.IsNotExist(err) {
		t.Fatalf("journal partial file remains: %v", err)
	}
}

func TestExternalResourcesAreNotRestoredAutomatically(t *testing.T) {
	manifest := validTestManifest()
	if err := rejectExternalBindMounts(manifest); err == nil {
		t.Fatal("external bind mount was not rejected")
	}
	manifest.BindMounts = nil
	manifest.Volumes[0].External = true
	if err := rejectExternalVolumes(manifest); err == nil {
		t.Fatal("external volume was not rejected")
	}
}

func TestSafeRelativePaths(t *testing.T) {
	tests := map[string]bool{
		"project/compose.yaml": true,
		"volumes/data.tar":     true,
		"bind-mounts/000/file": true,
		"":                     false,
		".":                    false,
		"..":                   false,
		"../escape":            false,
		"a/../../escape":       false,
		"/absolute":            false,
	}
	for path, want := range tests {
		if got := safeRelative(filepath.FromSlash(path)); got != want {
			t.Errorf("safeRelative(%q) = %v, want %v", path, got, want)
		}
	}
}

func FuzzSafeRelativeNeverAcceptsTraversal(f *testing.F) {
	for _, seed := range []string{"../escape", "a/../../b", "/tmp/file", "project/file"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, path string) {
		if safeRelative(filepath.FromSlash(path)) && (path == ".." || strings.HasPrefix(path, "../") || strings.HasPrefix(path, "/")) {
			t.Fatalf("accepted traversal or absolute path: %q", path)
		}
	})
}

func TestValidSHA256(t *testing.T) {
	if !validSHA256(strings.Repeat("a", 64)) {
		t.Fatal("valid SHA-256 was rejected")
	}
	for _, value := range []string{"", "abc", strings.Repeat("g", 64), strings.Repeat("a", 63)} {
		if validSHA256(value) {
			t.Fatalf("invalid SHA-256 was accepted: %q", value)
		}
	}
	if !equalSHA256Hex(strings.Repeat("a", 64), strings.Repeat("a", 64)) {
		t.Fatal("equal SHA-256 values were rejected")
	}
	if equalSHA256Hex(strings.Repeat("a", 64), strings.Repeat("b", 64)) {
		t.Fatal("different SHA-256 values were accepted")
	}
}
