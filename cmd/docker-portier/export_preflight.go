package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/rbelshevitz/docker-portier/dockerops"
)

func prepareExportCompose(ctx context.Context, projectDir, project string, requestedTimeout int) (composeConfigModel, int, []byte, error) {
	config, err := dockerops.ComposeConfig(ctx, projectDir, project)
	if err != nil {
		return composeConfigModel{}, 0, nil, err
	}
	var model composeConfigModel
	if err := json.Unmarshal(config, &model); err != nil {
		return composeConfigModel{}, 0, nil, fmt.Errorf("parse Compose model: %w", err)
	}
	for _, finding := range analyzeComposeModel(model) {
		fmt.Printf("%s [%s/%s] %s Action: %s.\n", findingSeverityIcon(finding.Severity), finding.Severity, finding.Confidence, finding.Message, finding.Action)
	}
	effectiveTimeout, err := effectiveStopTimeout(requestedTimeout, model)
	if err != nil {
		return composeConfigModel{}, 0, nil, err
	}
	return model, effectiveTimeout, config, nil
}
