// Package config contains defaults shared by the client and service layers.
package config

import "time"

const (
	LocalHealthPath         = "/api/health"
	LocalPIDHeader          = "X-Bonafile-PID"
	DefaultIPFSAPI          = "http://127.0.0.1:5001"
	DefaultLocalHTTPAddress = "127.0.0.1:8000"
	DefaultOperationTimeout = 5 * time.Minute
	LocalChainID            = 31337
	DefaultLocalChainRPC    = "http://127.0.0.1:8545"
)
