package main

import "fmt"

func plannedArchiveTree(plan deploymentPlan) []string {
	tree := []string{"manifest.json", "checksums.sha256", "project/", "images/", "volumes/", "bind-mounts/", "metadata/"}
	tree[3] = "images/images.tar (helper; app images optional)"
	for _, volume := range plan.CapturedVolumes {
		tree = append(tree, "volumes/"+volume.Name+".tar")
	}
	for i := range plan.BindMounts {
		tree = append(tree, fmt.Sprintf("bind-mounts/%03d/", i))
	}
	return tree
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
