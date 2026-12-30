//go:build !linux && !darwin

package main

import (
	"errors"
	"os"
)

type outputStage struct{ file *os.File }

func newOutputStage(string) (*outputStage, error) {
	return nil, errors.New("secure output publication is supported only on Linux and macOS")
}

func (*outputStage) tempPath() string       { return "" }
func (*outputStage) publish() (bool, error) { return false, errors.New("unsupported platform") }
func (*outputStage) cleanup() error         { return nil }
