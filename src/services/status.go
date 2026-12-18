package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ipelmar/bonafile/src/project"
)

const (
	serviceStatusProbeTimeout = 1500 * time.Millisecond
	projectPinListTimeout     = 3 * time.Second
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
	type checkoutHistory struct {
		name string
		cids []string
		err  error
	}
	checkouts := make([]checkoutHistory, 0, len(names))
	available := make(map[string]struct{}, len(names))
	// A registered checkout can seed its local history independently of the chain connection.
	for _, name := range names {
		cids, err := c.projects.SeedCIDs(name)
		if errors.Is(err, project.ErrMissingCheckout) {
			continue
		}
		available[name] = struct{}{}
		checkouts = append(checkouts, checkoutHistory{name: name, cids: cids, err: err})
	}
	selection = c.reconcileSelections(ctx, selection, available)

	pinContext, pinCancel := context.WithTimeout(ctx, projectPinListTimeout)
	defer pinCancel()
	var pinSet map[string]struct{}
	var pinListErr error
	if lister, ok := c.storage.(interface {
		PinnedCIDs(context.Context) (map[string]struct{}, error)
	}); ok && ipfsReady {
		pinSet, pinListErr = lister.PinnedCIDs(pinContext)
	}
	for _, checkout := range checkouts {
		name, cids := checkout.name, checkout.cids
		projectStatus := Status{Name: projectPrefix + name, Label: name}
		selected := len(selection.Projects[name]) > 0
		projectStatus.Running = selected && ipfsReady
		switch {
		case checkout.err != nil:
			projectStatus.Details = "could not read local history"
		case len(cids) == 0:
			projectStatus.Details = "no published history to seed"
		case selected && !ipfsReady:
			projectStatus.Details = "selected · IPFS stopped; Enter to resume seeding"
		case !ipfsReady:
			projectStatus.Details = "IPFS stopped · Enter to seed"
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
			projectStatus.Running = selected || pinnedCount == len(cids)
			switch {
			case pinErr != nil:
				projectStatus.Running = selected
				projectStatus.Details = "could not verify IPFS pins"
			case selected:
				projectStatus.Details = fmt.Sprintf("selected · %d/%d commit objects pinned", pinnedCount, len(cids))
			case projectStatus.Running:
				projectStatus.Details = fmt.Sprintf("currently pinned · %d/%d commit objects", pinnedCount, len(cids))
			case pinnedCount > 0:
				projectStatus.Details = fmt.Sprintf("partly pinned · %d/%d commit objects; Enter to seed", pinnedCount, len(cids))
			default:
				projectStatus.Details = fmt.Sprintf("not selected · %d commit objects", len(cids))
			}
		}
		statuses = append(statuses, projectStatus)
	}
	return statuses
}

func (c *Controller) reconcileSelections(ctx context.Context, state selections, available map[string]struct{}) selections {
	changed := false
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
