package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ipelmar/bonafile/src/config"
)

func defaultProjectsDirectory() string {
	configured := os.Getenv("BONAFILE_PROJECTS")
	if configured != "" {
		return configured
	}
	if manifest := findLocalDeploymentManifest(); manifest != "" {
		var deployment struct {
			Address string `json:"address"`
			ChainID int    `json:"chainId"`
		}
		if data, err := os.ReadFile(manifest); err == nil && json.Unmarshal(data, &deployment) == nil && deployment.ChainID == config.LocalChainID && len(deployment.Address) == 42 {
			stateName := fmt.Sprintf("%d-%s", deployment.ChainID, strings.ToLower(deployment.Address))
			if root := deploymentRepositoryRoot(manifest); root != "" {
				return filepath.Join(root, "src", "deployment-state", stateName)
			}
			base, err := os.UserConfigDir()
			if err == nil {
				return filepath.Join(base, "bonafile", "deployment-state", stateName)
			}
		}
	}
	if _, err := os.Stat(filepath.Join("src", "state")); err == nil {
		return filepath.Join("src", "state")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(".bonafile", "projects")
	}
	return filepath.Join(base, "bonafile", "projects")
}

func findLocalDeploymentManifest() string {
	if configured := os.Getenv("BONAFILE_CONTRACT_DEPLOYMENT"); configured != "" {
		if info, err := os.Stat(configured); err == nil && info.Mode().IsRegular() {
			return configured
		}
	}
	if workingDirectory, err := os.Getwd(); err == nil {
		for directory := workingDirectory; ; directory = filepath.Dir(directory) {
			if manifest := newestLocalManifest(filepath.Join(directory, "src", "contracts", "deployments")); manifest != "" {
				return manifest
			}
			parent := filepath.Dir(directory)
			if parent == directory {
				break
			}
		}
	}
	if executable, err := os.Executable(); err == nil {
		installed := filepath.Join(filepath.Dir(executable), "..", "share", "bonafile", "local-deployment.json")
		if info, err := os.Stat(installed); err == nil && info.Mode().IsRegular() {
			return filepath.Clean(installed)
		}
	}
	return ""
}

func newestLocalManifest(directory string) string {
	matches, _ := filepath.Glob(filepath.Join(directory, "localhost-local-*.json"))
	if len(matches) == 0 {
		return ""
	}
	latest := matches[0]
	for _, candidate := range matches[1:] {
		latestInfo, latestErr := os.Stat(latest)
		candidateInfo, candidateErr := os.Stat(candidate)
		if candidateErr == nil && (latestErr != nil || candidateInfo.ModTime().After(latestInfo.ModTime())) {
			latest = candidate
		}
	}
	return latest
}

func deploymentRepositoryRoot(manifest string) string {
	root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(manifest))))
	if info, err := os.Stat(filepath.Join(root, "src", "contracts", "hardhat.config.js")); err == nil && info.Mode().IsRegular() {
		return root
	}
	return ""
}

func defaultWebDirectory() (string, error) {
	if configured := os.Getenv("BONAFILE_WEB_DIR"); configured != "" {
		return configured, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	installed := filepath.Join(filepath.Dir(executable), "..", "share", "bonafile", "webapp")
	if info, err := os.Stat(filepath.Join(installed, "index.html")); err == nil && info.Mode().IsRegular() {
		return filepath.Clean(installed), nil
	}
	return "src/webapp/build", nil
}
