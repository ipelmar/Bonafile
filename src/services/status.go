package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/ipelmar/bonafile/src/chain"
	"github.com/ipelmar/bonafile/src/project"
)

const (
	serviceStatusProbeTimeout = 1500 * time.Millisecond
	projectPinListTimeout     = 3 * time.Second
	chainProjectCacheTTL      = 30 * time.Second
	chainProjectLookupTimeout = 2 * time.Second
)

func (c *Controller) Status(ctx context.Context) []Status {
	clientPID, managed, processErr := c.process.Status(Service)
	endpoint := c.probeClient(ctx)
	status := Status{Name: Service, Label: "Bonafile", Running: endpoint.bonafile || managed}
	switch {
	case endpoint.bonafile && managed && (endpoint.pid == 0 || endpoint.pid == clientPID):
		status.Details = fmt.Sprintf("local app http://%s · PID %d", c.options.ListenAddress, clientPID)
	case endpoint.bonafile:
		status.Details = fmt.Sprintf("local app http://%s · already listening outside this menu", c.options.ListenAddress)
	case managed:
		status.Details = fmt.Sprintf("PID %d · API not responding at %s", clientPID, c.options.ListenAddress)
	case endpoint.occupied:
		status.Details = fmt.Sprintf("address %s occupied · API not verified", c.options.ListenAddress)
	case processErr != nil:
		status.Details = "could not read local API process state"
	default:
		status.Details = "local API stopped"
	}
	statuses := []Status{status}
	selection, selectionErr := loadSelections(c.selections)
	if selectionErr != nil {
		statuses = append(statuses, Status{Name: WebApp, Label: "Web app", Details: "could not read seeding settings"})
		return statuses
	}
	readyContext, readyCancel := context.WithTimeout(ctx, serviceStatusProbeTimeout)
	ipfsReady := c.storage.Ready(readyContext) == nil
	readyCancel()
	webContext, webCancel := context.WithTimeout(ctx, serviceStatusProbeTimeout)
	cid, pinned, pinErr := c.site.Status(webContext)
	webCancel()
	webStatus := Status{Name: WebApp, Label: "Web app", Running: pinned && ipfsReady}
	switch {
	case pinErr != nil:
		webStatus.Details = "could not check IPFS pin"
	case cid == "":
		webStatus.Details = "not published · select to build and seed"
	case pinned:
		webStatus.Details = fmt.Sprintf("seeded · https://%s.ipfs.dweb.link", cid)
	default:
		webStatus.Details = "not pinned here · cached or remote copies may still load"
	}
	statuses = append(statuses, webStatus)
	if c.projects == nil {
		return statuses
	}
	names, err := c.projects.Projects()
	if err != nil {
		return statuses
	}
	chainNames, chainKnown := c.chainProjectNames(ctx)
	pinContext, pinCancel := context.WithTimeout(ctx, projectPinListTimeout)
	defer pinCancel()
	var pinSet map[string]struct{}
	var pinListErr error
	if lister, ok := c.storage.(interface {
		PinnedCIDs(context.Context) (map[string]struct{}, error)
	}); ok && ipfsReady {
		pinSet, pinListErr = lister.PinnedCIDs(pinContext)
	}
	available := make(map[string]struct{}, len(names))
	projectCIDs := make(map[string][]string, len(names))
	var unavailableCIDs []string
	for _, name := range names {
		cids, err := c.projects.SeedCIDs(name)
		if errors.Is(err, project.ErrMissingCheckout) {
			continue
		}
		if err != nil {
			// Keep corrupt or temporarily unreadable entries visible for diagnosis.
			available[name] = struct{}{}
			continue
		}
		if chainKnown {
			if _, exists := chainNames[name]; !exists {
				// Keep selected or already-pinned local projects visible if this
				// service is connected to a different deployment than the wallet.
				selected := len(selection.Projects[name]) > 0
				pinned, pinKnown := false, ipfsReady && pinListErr == nil
				if pinKnown {
					for _, cid := range cids {
						if pinSet != nil {
							_, pinned = pinSet[cid]
						} else {
							pinned, pinListErr = c.storage.IsPinned(pinContext, cid)
							if pinListErr != nil {
								pinKnown = false
								break
							}
						}
						if pinned {
							break
						}
					}
				}
				if !selected && pinKnown && !pinned {
					unavailableCIDs = append(unavailableCIDs, cids...)
					continue
				}
			}
		}
		available[name] = struct{}{}
		projectCIDs[name] = cids
	}
	selection = c.reconcileSelections(ctx, selection, available, unavailableCIDs)
	for _, name := range names {
		if _, ok := available[name]; !ok {
			continue
		}
		cids, err := c.projects.SeedCIDs(name)
		if err == nil {
			cids = projectCIDs[name]
		}
		projectStatus := Status{Name: projectPrefix + name, Label: name}
		selected := len(selection.Projects[name]) > 0
		projectStatus.Running = selected && ipfsReady
		switch {
		case err != nil:
			projectStatus.Details = "could not read local history"
		case selected && !ipfsReady:
			projectStatus.Details = "selected · IPFS stopped; Enter to resume seeding"
		default:
			pinnedCount := 0
			pinErr := pinListErr
			if pinErr == nil {
				for _, cid := range cids {
					pinned := false
					if pinSet != nil {
						_, pinned = pinSet[cid]
					} else {
						pinned, pinErr = c.storage.IsPinned(pinContext, cid)
						if pinErr != nil {
							break
						}
					}
					if pinned {
						pinnedCount++
					}
				}
			}
			projectStatus.Running = ipfsReady && (selected || pinnedCount > 0)
			switch {
			case pinErr != nil:
				projectStatus.Running = selected
				projectStatus.Details = "could not verify IPFS pins"
			case len(cids) == 0:
				projectStatus.Details = "no published history to seed"
			case selected:
				projectStatus.Details = fmt.Sprintf("selected · %d/%d commit objects pinned", pinnedCount, len(cids))
			case pinnedCount > 0:
				projectStatus.Details = fmt.Sprintf("currently pinned · %d/%d commit objects", pinnedCount, len(cids))
			default:
				projectStatus.Details = fmt.Sprintf("not selected · %d commit objects", len(cids))
			}
		}
		statuses = append(statuses, projectStatus)
	}
	return statuses
}

func (c *Controller) chainProjectNames(ctx context.Context) (map[string]struct{}, bool) {
	if c.options.ChainManifest == "" {
		return nil, false
	}
	c.chainMu.Lock()
	if time.Since(c.chainAt) < chainProjectCacheTTL {
		names, known := c.chainNames, c.chainKnown
		c.chainMu.Unlock()
		return names, known
	}
	c.chainMu.Unlock()

	lookupContext, cancel := context.WithTimeout(ctx, chainProjectLookupTimeout)
	defer cancel()
	names, err := chain.Projects(lookupContext, c.options.ChainManifest, c.options.ChainEndpoint, http.DefaultClient)
	c.chainMu.Lock()
	defer c.chainMu.Unlock()
	c.chainAt = time.Now()
	c.chainKnown = err == nil
	c.chainNames = nil
	if err == nil {
		c.chainNames = make(map[string]struct{}, len(names))
		for _, name := range names {
			c.chainNames[name] = struct{}{}
		}
	}
	return c.chainNames, c.chainKnown
}

func (c *Controller) reconcileSelections(ctx context.Context, state selections, available map[string]struct{}, unavailableCIDs []string) selections {
	changed := false
	if len(unavailableCIDs) > 0 {
		before := len(state.Orphaned)
		state.Orphaned = uniqueCIDs(state.Orphaned, unavailableCIDs)
		changed = len(state.Orphaned) != before
	}
	for name, cids := range state.Projects {
		if _, exists := available[name]; exists {
			continue
		}
		state.Orphaned = uniqueCIDs(state.Orphaned, cids)
		delete(state.Projects, name)
		changed = true
	}
	if changed {
		_ = saveSelections(c.selections, state)
	}
	if len(state.Orphaned) == 0 {
		return state
	}
	if err := c.storage.Ready(ctx); err != nil {
		return state
	}
	preserved := selectedProjectCIDs(c.projects, state, "")
	if state.WebApp {
		if cid, err := c.site.CurrentCID(); err == nil && cid != "" {
			preserved = append(preserved, cid)
		}
	}
	remaining := make([]string, 0, len(state.Orphaned))
	for _, cid := range uniqueCIDs(state.Orphaned) {
		if containsCID(preserved, cid) {
			continue
		}
		if err := c.unpinIfPinned(ctx, cid); err != nil {
			remaining = append(remaining, cid)
		}
	}
	if len(remaining) != len(state.Orphaned) {
		state.Orphaned = remaining
		_ = saveSelections(c.selections, state)
	}
	return state
}
