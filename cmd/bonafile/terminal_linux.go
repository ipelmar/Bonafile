package main

import (
	"fmt"
	"io"
	"os"
	"sync"

	"golang.org/x/sys/unix"
)

func isTerminal(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func readSecret(prompt string, input *os.File, output io.Writer) (string, error) {
	if input == nil || !isTerminal(input) {
		return "", fmt.Errorf("password input needs a terminal; set BONAFILE_KEYSTORE_PASSWORD for non-interactive use")
	}
	fmt.Fprint(output, prompt)
	fd := int(input.Fd())
	original, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return "", err
	}
	hidden := *original
	hidden.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &hidden); err != nil {
		return "", err
	}
	defer unix.IoctlSetTermios(fd, unix.TCSETS, original)
	var secret []byte
	for {
		var character [1]byte
		n, err := unix.Read(fd, character[:])
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "", io.EOF
		}
		if character[0] == '\n' || character[0] == '\r' {
			break
		}
		secret = append(secret, character[0])
	}
	fmt.Fprintln(output)
	return string(secret), nil
}

func enableRawTerminal(file *os.File) (func() error, error) {
	fd := int(file.Fd())
	original, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, err
	}
	raw := *original
	raw.Lflag &^= unix.ECHO | unix.ICANON
	raw.Cc[unix.VMIN] = 1
	raw.Cc[unix.VTIME] = 0
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &raw); err != nil {
		return nil, err
	}
	var once sync.Once
	var restoreErr error
	return func() error {
		once.Do(func() { restoreErr = unix.IoctlSetTermios(fd, unix.TCSETS, original) })
		return restoreErr
	}, nil
}
