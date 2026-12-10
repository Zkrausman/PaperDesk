//go:build !linux && !windows

package main

import "errors"

func openPort(string) (port, error) {
	return nil, errors.New("local serial transport is qualified only on Linux and Windows")
}
