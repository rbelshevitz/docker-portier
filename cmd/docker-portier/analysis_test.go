package main

import (
	"encoding/json"
	"testing"
)

func TestAnalyzeComposeModelFindsStatefulServices(t *testing.T) {
	model := composeConfigModel{}
	if err := json.Unmarshal([]byte(`{"services":{"web":{"image":"nginx:latest"},"db":{"image":"postgres:16"}}}`), &model); err != nil {
		t.Fatal(err)
	}
	findings := analyzeComposeModel(model)
	if len(findings) != 1 {
		t.Fatalf("unexpected findings: %#v", findings)
	}
	if findings[0].Code != "stateful-service" || findings[0].Service != "db" || findings[0].Confidence != "medium" {
		t.Fatalf("unexpected stateful finding: %#v", findings[0])
	}
}

func TestAnalyzeComposeModelFindsUnresolvedService(t *testing.T) {
	model := composeConfigModel{}
	if err := json.Unmarshal([]byte(`{"services":{"worker":{}}}`), &model); err != nil {
		t.Fatal(err)
	}
	findings := analyzeComposeModel(model)
	if len(findings) != 1 || findings[0].Code != "unresolved-service-image" {
		t.Fatalf("unexpected findings: %#v", findings)
	}
}

func TestNormalizePlatform(t *testing.T) {
	tests := []struct {
		os, arch, want string
	}{
		{"linux", "amd64", "linux/amd64"},
		{"linux", "x86_64", "linux/amd64"},
		{"linux", "aarch64", "linux/arm64"},
	}
	for _, test := range tests {
		if got := normalizePlatform(test.os, test.arch); got != test.want {
			t.Errorf("normalizePlatform(%q, %q) = %q, want %q", test.os, test.arch, got, test.want)
		}
	}
}

func TestEffectiveStopTimeoutHonorsComposeGracePeriod(t *testing.T) {
	model := composeConfigModel{}
	if err := json.Unmarshal([]byte(`{"services":{"db":{"stop_grace_period":"2m500ms"},"web":{"stop_grace_period":"5s"}}}`), &model); err != nil {
		t.Fatal(err)
	}
	got, err := effectiveStopTimeout(120, model)
	if err != nil {
		t.Fatal(err)
	}
	if got != 121 {
		t.Fatalf("effective timeout = %d, want 121", got)
	}
	if _, err := effectiveStopTimeout(0, model); err == nil {
		t.Fatal("zero stop timeout was accepted")
	}
}
