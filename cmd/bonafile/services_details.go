package main

import (
	"bufio"
	"context"
	"fmt"
	"io"

	"github.com/ipelmar/bonafile/src/services"
)

func inspectService(ctx context.Context, controller *services.Controller, status services.Status, input *bufio.Reader, output io.Writer) error {
	cids, note, historyErr := controller.InspectionCIDs(ctx, status.Name)
	page := 0
	lastPage := max(0, (len(cids)-1)/services.AvailabilityPageSize)
	var info services.Availability
	var probeErr error
	refresh := func(providers bool) {
		start := page * services.AvailabilityPageSize
		end := min(start+services.AvailabilityPageSize, len(cids))
		info, probeErr = controller.Inspect(ctx, cids[start:end], providers)
	}
	refresh(false)
	for {
		style := styleFor(output)
		if _, err := fmt.Fprintf(output, "\033[H\033[2J%s\n\n%s\n\n", style.brand(status.Label+" · Storage"), status.Details); err != nil {
			return err
		}
		if note != "" {
			fmt.Fprintln(output, style.muted(note))
		}
		if historyErr != nil {
			fmt.Fprintln(output, style.error(historyErr.Error()))
		}
		if probeErr != nil {
			fmt.Fprintln(output, style.error(probeErr.Error()))
		} else {
			fmt.Fprintln(output, "Local peer    "+info.PeerID)
		}
		if len(cids) > 0 {
			fmt.Fprintf(output, "\n%d objects · page %d/%d\n\n", len(cids), page+1, lastPage+1)
			for _, object := range info.Objects {
				fmt.Fprintf(output, "%s\n  %s · %s · %s\n", object.CID, pinLabel(object), localRootLabel(object), providersLabel(object))
				if object.ConfirmedCopies != nil {
					fmt.Fprintf(output, "  %d confirmed remote pins\n", *object.ConfirmedCopies)
				} else if object.ConfirmationIncomplete {
					fmt.Fprintln(output, "  remote confirmation incomplete")
				}
			}
			fmt.Fprintln(output, "\nProviders advertise content. StorTor also checks remote pins.")
			fmt.Fprintln(output, style.muted("←/→ pages   p check remote copies   r recheck local storage   q back"))
		} else {
			fmt.Fprintln(output, style.muted("\nr recheck local storage   q back"))
		}
		key, err := readMenuKey(input)
		if err != nil {
			return err
		}
		switch key {
		case 'q', 'Q', 'b', 'B', '\r', '\n':
			return nil
		case 'D':
			if page > 0 {
				page--
				refresh(false)
			}
		case 'C':
			if page < lastPage {
				page++
				refresh(false)
			}
		case 'r', 'R':
			refresh(false)
		case 'p', 'P':
			if len(cids) > 0 {
				fmt.Fprintln(output, "\nChecking provider records and remote pins…")
				refresh(true)
			}
		}
	}
}

func pinLabel(object services.ObjectAvailability) string {
	if object.Pinned == nil {
		return "pin unknown"
	}
	if *object.Pinned {
		return "pinned here"
	}
	return "unpinned"
}

func localRootLabel(object services.ObjectAvailability) string {
	if object.LocalComplete != nil && *object.LocalComplete {
		return "fully cached"
	}
	if object.LocalComplete != nil && object.LocalRoot != nil && *object.LocalRoot {
		return "missing linked blocks"
	}
	if object.LocalRoot == nil {
		return "local root unknown"
	}
	if *object.LocalRoot {
		return "root present locally"
	}
	return "root missing locally"
}

func providersLabel(object services.ObjectAvailability) string {
	if object.Providers == nil {
		if object.Partial {
			return "provider lookup incomplete"
		}
		return "providers unchecked"
	}
	count := fmt.Sprintf("%d remote providers found", *object.Providers)
	if object.Partial {
		count += " (partial lookup)"
	}
	if object.SelfProvider {
		count += " + this node"
	}
	return count
}
