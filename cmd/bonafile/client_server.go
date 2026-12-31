package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ipelmar/bonafile/src/localapi"
	"github.com/ipelmar/bonafile/src/project"
	"github.com/ipelmar/bonafile/src/services"
	"github.com/ipelmar/bonafile/src/storage"
)

func splitOrigins(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	var origins []string
	for _, origin := range strings.Split(value, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}

func serve(ctx context.Context, endpoint, stortorSocket, address, dataDir, webDir string, allowedOrigins []string, timeout time.Duration, store *storage.Router, log io.Writer) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); (ip == nil || !ip.IsLoopback()) && host != "localhost" {
		return errors.New("the local client must listen on a loopback address")
	}
	service, err := project.New(dataDir, store)
	if err != nil {
		return err
	}
	seeding, err := services.New(services.Options{
		Endpoint: endpoint, StorTorSocket: stortorSocket, ListenAddress: address, Projects: dataDir, Timeout: timeout,
	}, store, service)
	if err != nil {
		return err
	}
	seedProject := func(ctx context.Context, name string, enabled bool) error {
		_, err := seeding.Toggle(ctx, "project:"+name, enabled)
		return err
	}
	localNodeInfo := func(ctx context.Context) (localapi.LocalNodeInfo, error) {
		info := localapi.LocalNodeInfo{SeededProjects: []string{}}
		identity, identityErr := store.Identity(ctx)
		if identityErr != nil {
			stortorContext, _ := storage.WithBackend(ctx, storage.StorTor)
			identity, identityErr = store.Identity(stortorContext)
		}
		if identityErr == nil {
			info.NodeID = identity.ID
			info.IPFSOnline = true
			selected, _ := seeding.SelectedProjects()
			for _, name := range selected {
				cids, err := service.SeedCIDs(name)
				if err != nil || len(cids) == 0 {
					continue
				}
				allPinned := true
				for _, cid := range cids {
					pinned, err := store.IsPinned(ctx, cid)
					if err != nil || !pinned {
						allPinned = false
						break
					}
				}
				if allPinned {
					info.SeededProjects = append(info.SeededProjects, name)
				}
			}
		}
		return info, nil
	}
	var web fs.FS
	if webDir != "" {
		web = os.DirFS(webDir)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           localapi.NewWithProjectSeeding(service, web, timeout, seedProject, localNodeInfo, seeding.Inspect, allowedOrigins...),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	result := make(chan error, 1)
	fmt.Fprintf(log, "Bonafile listening at http://%s\n", listener.Addr())
	go func() { result <- server.Serve(listener) }()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return errors.Join(err, server.Close())
		}
		return nil
	}
}
