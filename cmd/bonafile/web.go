package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/ipelmar/bonafile/internal/ipfs"
	"github.com/ipelmar/bonafile/internal/site"
)

func runWeb(ctx context.Context, args []string, defaultDirectory string, storage *ipfs.Kubo, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: bonafile web publish [build-directory] | support on|off|status")
	}
	service, err := site.New(storage)
	if err != nil {
		return err
	}
	switch args[0] {
	case "publish":
		if len(args) > 2 {
			return errors.New("usage: bonafile web publish [build-directory]")
		}
		directory := defaultDirectory
		if len(args) == 2 {
			directory = args[1]
		}
		cid, err := service.Publish(ctx, filepath.Clean(directory))
		if err != nil {
			return err
		}
		return printWebLocation(stdout, cid, "Published and pinned web app")
	case "support":
		if len(args) != 2 || (args[1] != "on" && args[1] != "off" && args[1] != "status") {
			return errors.New("usage: bonafile web support on|off|status")
		}
		if args[1] == "status" {
			cid, pinned, err := service.Status(ctx)
			if err != nil {
				return err
			}
			if cid == "" {
				_, err = fmt.Fprintln(stdout, "No web app has been published.")
				return err
			}
			state := "off"
			if pinned {
				state = "on"
			}
			if _, err := fmt.Fprintf(stdout, "Web app support is %s.\n", state); err != nil {
				return err
			}
			return printWebLocation(stdout, cid, "")
		}
		cid, err := service.Support(ctx, args[1] == "on")
		if err != nil {
			return err
		}
		state := "off"
		if args[1] == "on" {
			state = "on"
		}
		if _, err := fmt.Fprintf(stdout, "Web app support is %s.\n", state); err != nil {
			return err
		}
		if err := printWebLocation(stdout, cid, ""); err != nil {
			return err
		}
		if args[1] == "on" {
			_, err = fmt.Fprintln(stdout, "Keep `bonafile ipfs seed on` running to serve the pinned app to other IPFS peers.")
		}
		return err
	default:
		return fmt.Errorf("unknown web action %q; use publish or support", args[0])
	}
}

func printWebLocation(out io.Writer, cid, heading string) error {
	if heading != "" {
		if _, err := fmt.Fprintln(out, heading+":"); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(out, "CID: %s\nIPFS: ipfs://%s/\nGateway: https://%s.ipfs.dweb.link/\n", cid, cid, cid); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "For local API access, allow this site origin with --web-origins https://%s.ipfs.dweb.link\n", cid)
	return err
}
