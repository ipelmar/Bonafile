package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/ipelmar/bonafile/src/ipfs"
)

func runIPFS(ctx context.Context, args []string, timeout time.Duration, store *ipfs.Kubo, stdout, stderr io.Writer) error {
	if len(args) != 2 || (args[0] != "add" && args[0] != "cat") {
		fmt.Fprintln(stderr, "Usage: bonafile ipfs add <file> | bonafile ipfs cat <cid>")
		return errors.New("expected an IPFS command and one argument")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if args[0] == "cat" {
		return store.Cat(ctx, args[1], stdout)
	}
	file, err := os.Open(args[1])
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("input must be a regular file")
	}
	cid, err := store.Add(ctx, filepath.Base(args[1]), file)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, cid)
	return err
}
