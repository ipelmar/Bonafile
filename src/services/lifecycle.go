package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/ipelmar/bonafile/src/project"
	"github.com/ipelmar/bonafile/src/storage"
)

func (c *Controller) Toggle(ctx context.Context, name string, enable bool) (string, error) {
	if name == Service {
		return c.setService(ctx, enable)
	}
	if name == WebApp {
		return c.setWebApp(ctx, enable)
	}
	if projectName, ok := projectSelectionName(name); ok {
		return c.setProjectSeeding(ctx, projectName, enable)
	}
	return "", fmt.Errorf("unknown service %q", name)
}

// SelectedProjects returns project checkouts explicitly selected for this
// node's IPFS seeding without reconciling or changing their pin state.
func (c *Controller) SelectedProjects() ([]string, error) {
	selection, err := loadSelections(c.selections)
	if err != nil {
		return nil, err
	}
	projects := make([]string, 0, len(selection.Projects))
	for name, cids := range selection.Projects {
		if len(cids) == 0 {
			continue
		}
		if c.projects != nil {
			if _, err := c.projects.SeedCIDs(name); err != nil {
				continue
			}
		}
		projects = append(projects, name)
	}
	slices.Sort(projects)
	return projects, nil
}

func (c *Controller) setService(ctx context.Context, enable bool) (string, error) {
	if enable {
		endpoint := c.probeClient(ctx)
		if endpoint.bonafile {
			return fmt.Sprintf("Bonafile is already serving at http://%s.", c.options.ListenAddress), nil
		}
		if endpoint.occupied {
			return "", portInUse(c.options.ListenAddress)
		}
		if _, running, err := c.process.Status(Service); err != nil {
			return "", err
		} else if running {
			return "", fmt.Errorf("Bonafile has a managed process but its API is not responding at %s", c.options.ListenAddress)
		}
		webDirectory, err := c.prepareWebDirectory(ctx)
		if err != nil {
			return "", err
		}
		selections, err := loadSelections(c.selections)
		if err != nil {
			return "", err
		}
		if err := c.ensureIPFS(ctx); err != nil {
			stortorContext, _ := storage.WithBackend(ctx, storage.StorTor)
			if selections.WebApp || c.storage.Ready(stortorContext) != nil {
				return "", err
			}
		}
		cid, err := c.site.CurrentCID()
		if err != nil {
			return "", err
		}
		if selections.WebApp && cid == "" {
			cid, err = c.site.Publish(ctx, webDirectory)
			if err != nil {
				return "", fmt.Errorf("publish web app to IPFS: %w", err)
			}
		}
		if selections.WebApp {
			if _, err := c.site.Support(ctx, true); err != nil {
				return "", fmt.Errorf("pin web app on this node: %w", err)
			}
		}
		executable, err := os.Executable()
		if err != nil {
			return "", err
		}
		pid, err := c.startClient(ctx, executable, webDirectory, cid)
		if err != nil {
			return "", err
		}
		message := fmt.Sprintf("Bonafile is running in the background (PID %d).\nLocal app: http://%s\nLog: %s", pid, c.options.ListenAddress, c.process.LogPath(Service))
		if selections.WebApp {
			message += fmt.Sprintf("\nIPFS app: https://%s.ipfs.dweb.link/", cid)
		}
		return message, nil
	}
	endpoint := c.probeClient(ctx)
	pid, managed, err := c.process.Status(Service)
	if err != nil {
		return "", err
	}
	if endpoint.bonafile && (!managed || (endpoint.pid != 0 && endpoint.pid != pid)) {
		return "", errors.New("Bonafile is already listening outside this menu. Stop it where it was started")
	}
	_, err = c.process.Stop(Service)
	if err != nil {
		return "", err
	}
	if err := c.stopIPFSIfUnused(ctx); err != nil {
		return "", err
	}
	return "Bonafile local app stopped.", nil
}

func (c *Controller) setWebApp(ctx context.Context, enable bool) (string, error) {
	selections, err := loadSelections(c.selections)
	if err != nil {
		return "", err
	}
	if enable {
		if err := c.ensureIPFS(ctx); err != nil {
			return "", err
		}
		webDirectory, err := c.prepareWebDirectory(ctx)
		if err != nil {
			return "", err
		}
		cid, err := c.site.Publish(ctx, webDirectory)
		if err != nil {
			return "", fmt.Errorf("publish web app to IPFS: %w", err)
		}
		if _, err := c.site.Support(ctx, true); err != nil {
			return "", fmt.Errorf("seed web app on this node: %w", err)
		}
		selections.WebApp = true
		if err := saveSelections(c.selections, selections); err != nil {
			return "", err
		}
		if _, running, err := c.process.Status(Service); err != nil {
			return "", err
		} else if running {
			if _, err := c.process.Stop(Service); err != nil {
				return "", err
			}
			executable, err := os.Executable()
			if err != nil {
				return "", err
			}
			pid, err := c.startClient(ctx, executable, webDirectory, cid)
			if err != nil {
				return "", fmt.Errorf("web app seeded, but the local API could not restart with its IPFS origin enabled: %w", err)
			}
			return fmt.Sprintf("Web app is seeded at https://%s.ipfs.dweb.link/; local API restarted (PID %d).", cid, pid), nil
		}
		return fmt.Sprintf("Web app is seeded at https://%s.ipfs.dweb.link/", cid), nil
	}
	cid, err := c.site.CurrentCID()
	if err != nil {
		return "", err
	}
	if err := c.ensureIPFS(ctx); err != nil {
		return "", err
	}
	selections.WebApp = false
	if cid != "" {
		other := selectedProjectCIDs(c.projects, selections, "")
		if !containsCID(other, cid) {
			if _, err := c.site.Support(ctx, false); err != nil {
				return "", err
			}
		}
	}
	if err := saveSelections(c.selections, selections); err != nil {
		return "", err
	}
	if err := c.stopIPFSIfUnused(ctx); err != nil {
		return "", err
	}
	return "Web app unpinned here; cached copies and other IPFS peers may still serve it.", nil
}

func (c *Controller) startClient(ctx context.Context, executable, webDirectory, cid string) (int, error) {
	arguments := []string{
		"--ipfs-api", c.options.Endpoint,
		"--stortor-socket", c.options.StorTorSocket,
		"--listen", c.options.ListenAddress,
		"--projects", c.options.Projects,
		"--timeout", c.options.Timeout.String(),
		"--web", webDirectory,
		"--web-origins", strings.Join(webOriginsForCID(cid, c.options.WebOrigins), ","),
		"run-client",
	}
	pid, err := c.process.Start(Service, executable, arguments)
	if err != nil {
		return 0, err
	}
	if err := c.waitForClient(ctx, pid); err != nil {
		if current, running, _ := c.process.Status(Service); running && current == pid {
			_, stopErr := c.process.Stop(Service)
			err = errors.Join(err, stopErr)
		}
		return 0, fmt.Errorf("%w; see %s", err, c.process.LogPath(Service))
	}
	return pid, nil
}

func webOriginsForCID(cid string, configured []string) []string {
	origins := append([]string(nil), configured...)
	if cid == "" {
		return origins
	}
	return append(origins,
		"http://"+cid+".ipfs.localhost:8080",
		"http://"+cid+".ipfs.localhost",
		"https://"+cid+".ipfs.dweb.link",
	)
}

func (c *Controller) setProjectSeeding(ctx context.Context, name string, enable bool) (string, error) {
	if c.projects == nil {
		return "", errors.New("local project registry is unavailable")
	}
	selections, err := loadSelections(c.selections)
	if err != nil {
		return "", err
	}
	if selections.Projects == nil {
		selections.Projects = map[string][]string{}
	}
	if enable {
		cids, err := c.projects.SeedCIDs(name)
		if err != nil {
			if errors.Is(err, project.ErrMissingCheckout) {
				selections.Orphaned = uniqueCIDs(selections.Orphaned, selections.Projects[name])
				delete(selections.Projects, name)
				if saveErr := saveSelections(c.selections, selections); saveErr != nil {
					return "", saveErr
				}
				return fmt.Sprintf("Project %q was removed locally and has been removed from services.", name), nil
			}
			return "", err
		}
		if len(cids) == 0 {
			return "", fmt.Errorf("project %q has no published history to seed", name)
		}
		if err := c.ensureProjectStorage(ctx, cids); err != nil {
			return "", err
		}
		for _, cid := range cids {
			pinned, err := c.storage.IsPinned(ctx, cid)
			if err != nil {
				return "", fmt.Errorf("check project %q commit %s pin: %w", name, cid, err)
			}
			if pinned {
				continue
			}
			if err := c.storage.Pin(ctx, cid); err != nil {
				return "", fmt.Errorf("seed project %q commit %s: %w", name, cid, err)
			}
		}
		selections.Projects[name] = cids
		if err := saveSelections(c.selections, selections); err != nil {
			return "", err
		}
		return fmt.Sprintf("Project %q is seeding %d commit objects.", name, len(cids)), nil
	}
	currentCIDs, _ := c.projects.SeedCIDs(name)
	cids := uniqueCIDs(selections.Projects[name], currentCIDs)
	if err := c.ensureProjectStorage(ctx, cids); err != nil {
		return "", err
	}
	other := selectedProjectCIDs(c.projects, selections, name)
	webCID, err := c.site.CurrentCID()
	if err != nil {
		return "", err
	}
	if selections.WebApp && webCID != "" {
		other = append(other, webCID)
	}
	for _, cid := range cids {
		if containsCID(other, cid) {
			continue
		}
		if err := c.unpinIfPinned(ctx, cid); err != nil {
			return "", fmt.Errorf("stop seeding project %q commit %s: %w", name, cid, err)
		}
	}
	delete(selections.Projects, name)
	if err := saveSelections(c.selections, selections); err != nil {
		return "", err
	}
	if err := c.stopIPFSIfUnused(ctx); err != nil {
		return "", err
	}
	return fmt.Sprintf("Project %q unpinned here; cached copies and other peers may still serve it.", name), nil
}

func (c *Controller) unpinIfPinned(ctx context.Context, cid string) error {
	pinned, err := c.storage.IsPinned(ctx, cid)
	if err != nil || !pinned {
		return err
	}
	return c.storage.Unpin(ctx, cid)
}

func containsCID(cids []string, target string) bool {
	for _, cid := range cids {
		if cid == target {
			return true
		}
	}
	return false
}

func (c *Controller) ensureProjectStorage(ctx context.Context, cids []string) error {
	if len(cids) == 0 || storage.BackendForCID(cids[0]) == storage.IPFS {
		return c.ensureIPFS(ctx)
	}
	stortorContext, _ := storage.WithBackend(ctx, storage.StorTor)
	if err := c.storage.Ready(stortorContext); err != nil {
		return fmt.Errorf("StorTor unavailable; start it with stortor start: %w", err)
	}
	return nil
}
