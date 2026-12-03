package main

import (
	"fmt"
	"sort"
	"strings"
)

const (
	severityInfo    findingSeverity = "info"
	severityWarning findingSeverity = "warning"
	severityRisk    findingSeverity = "risk"
)

func looksStatefulService(name, image string) bool {
	value := strings.ToLower(name + " " + image)
	serviceName := strings.NewReplacer("-", " ", "_", " ", ".", " ").Replace(strings.ToLower(name))
	for _, token := range strings.Fields(serviceName) {
		if token == "db" || token == "database" || token == "datastore" {
			return true
		}
	}
	for _, marker := range []string{"postgres", "postgis", "mysql", "mariadb", "percona", "mongo", "mongodb", "redis", "valkey", "cassandra", "couchdb", "elasticsearch", "opensearch", "clickhouse", "influxdb", "rabbitmq", "kafka", "nats", "etcd"} {
		if strings.Contains(value, marker) {
			return true
		}
	}
	return false
}

func analyzeComposeModel(model composeConfigModel) []deploymentFinding {
	var findings []deploymentFinding
	services := make([]string, 0, len(model.Services))
	for name := range model.Services {
		services = append(services, name)
	}
	sort.Strings(services)
	for _, name := range services {
		service := model.Services[name]
		if looksStatefulService(name, service.Image) {
			findings = append(findings, deploymentFinding{
				Code:       "stateful-service",
				Severity:   severityWarning,
				Confidence: "medium",
				Service:    name,
				Evidence:   []string{nonEmptyEvidence("service", name), nonEmptyEvidence("image", service.Image)},
				Message:    fmt.Sprintf("⚡ stateful service %q detected; volume files are not an application-consistent database backup", name),
				Action:     "use a native database dump, an export hook, or a tested storage snapshot",
			})
			continue
		}
		if service.Image == "" && len(service.Build) == 0 {
			findings = append(findings, deploymentFinding{
				Code:       "unresolved-service-image",
				Severity:   severityWarning,
				Confidence: "medium",
				Service:    name,
				Message:    fmt.Sprintf("service %q has no resolved image or build metadata", name),
				Action:     "run Compose config successfully and verify the service image before export",
			})
		}
	}
	return findings
}

func nonEmptyEvidence(kind, value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return kind + "=" + value
}

func findingWarnings(findings []deploymentFinding) []string {
	warnings := make([]string, 0, len(findings))
	for _, finding := range findings {
		warnings = append(warnings, finding.Message+"; action: "+finding.Action)
	}
	return warnings
}

func findingSeverityIcon(severity findingSeverity) string {
	switch severity {
	case severityRisk:
		return "⚡"
	case severityWarning:
		return "⚠"
	default:
		return "ℹ"
	}
}
