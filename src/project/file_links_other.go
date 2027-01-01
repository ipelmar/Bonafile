//go:build !unix

package project

import "os"

func singleLink(info os.FileInfo) bool {
	return false
}
