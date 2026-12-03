package main

import (
	"fmt"
	"strings"
)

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
