// Package services coordinates the Bonafile background service stack.
package services

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/ipelmar/bonafile/src/config"
	"github.com/ipelmar/bonafile/src/daemon"
	"github.com/ipelmar/bonafile/src/site"
)

const (
	Service = "bonafile"
)

type Storage interface {
	site.Storage
	Ready(context.Context) error
}

type Options struct {
	Endpoint      string
	ListenAddress string
	Projects      string
	WebDirectory  string
	WebOrigins    []string
	ChainManifest string
	ChainEndpoint string
	Timeout       time.Duration
}

type Status struct {
	Name    string
	Label   string
	Running bool
	Details string
}

type Controller struct {
	options    Options
	storage    Storage
	process    *daemon.Manager
	site       *site.Service
	projects   LocalProjects
	selections string
	root       string
	chainMu    sync.Mutex
	chainNames map[string]struct{}
	chainAt    time.Time
	chainKnown bool
}

func New(options Options, storage Storage, projectSources ...LocalProjects) (*Controller, error) {
	if storage == nil {
		return nil, errors.New("IPFS storage is required")
	}
	if options.Timeout <= 0 {
		options.Timeout = config.DefaultOperationTimeout
	}
	process, err := daemon.New()
	if err != nil {
		return nil, err
	}
	siteService, err := site.New(storage)
	if err != nil {
		return nil, err
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	selectionFile, err := selectionsPath()
	if err != nil {
		return nil, err
	}
	var projects LocalProjects
	if len(projectSources) > 0 {
		projects = projectSources[0]
	}
	return &Controller{
		options:    options,
		storage:    storage,
		process:    process,
		site:       siteService,
		projects:   projects,
		selections: selectionFile,
		root:       findRepositoryRoot(workingDirectory, options.WebDirectory),
	}, nil
}
