//go:build linux || darwin

package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

type outputStage struct {
	parent  *os.File
	dir     *os.File
	file    *os.File
	path    string
	name    string
	target  string
	created bool
}

func newOutputStage(output string) (_ *outputStage, resultErr error) {
	parentPath := filepath.Dir(output)
	target := filepath.Base(output)
	if target == "." || target == ".." || target == string(filepath.Separator) {
		return nil, fmt.Errorf("invalid output name %q", target)
	}
	parent, err := os.Open(parentPath)
	if err != nil {
		return nil, fmt.Errorf("open output directory: %w", err)
	}
	stage := &outputStage{parent: parent, target: target}
	defer func() {
		if resultErr != nil {
			resultErr = errors.Join(resultErr, wrapError("cleanup temporary output", stage.cleanup()))
		}
	}()
	for attempts := 0; attempts < 100; attempts++ {
		var random [16]byte
		if _, err := rand.Read(random[:]); err != nil {
			return nil, fmt.Errorf("generate temporary name: %w", err)
		}
		stage.name = ".ptm-convert-" + hex.EncodeToString(random[:])
		if err := unix.Mkdirat(int(parent.Fd()), stage.name, 0700); err != nil {
			if errors.Is(err, unix.EEXIST) {
				stage.name = ""
				continue
			}
			stage.name = ""
			return nil, fmt.Errorf("create temporary directory: %w", err)
		}
		stage.path = filepath.Join(parentPath, stage.name)
		break
	}
	if stage.name == "" {
		return nil, errors.New("cannot allocate temporary directory")
	}
	dirFD, err := unix.Openat(int(parent.Fd()), stage.name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open temporary directory: %w", err)
	}
	stage.dir = os.NewFile(uintptr(dirFD), stage.path)
	var stat unix.Stat_t
	if err := unix.Fstat(dirFD, &stat); err != nil {
		return nil, fmt.Errorf("stat temporary directory: %w", err)
	}
	if !privateOutputDirectory(stat) {
		return nil, errors.New("temporary directory has unsafe owner or permissions")
	}
	fileFD, err := unix.Openat(dirFD, "archive", unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, fmt.Errorf("create temporary output: %w", err)
	}
	stage.file = os.NewFile(uintptr(fileFD), stage.tempPath())
	stage.created = true
	if err := stage.file.Chmod(0600); err != nil {
		return nil, fmt.Errorf("set output permissions: %w", err)
	}
	return stage, nil
}

func privateOutputDirectory(stat unix.Stat_t) bool {
	return stat.Uid == uint32(unix.Geteuid()) && stat.Mode&05777 == 0700
}

func (stage *outputStage) tempPath() string { return filepath.Join(stage.path, "archive") }

func (stage *outputStage) verifyParent() error {
	opened, err := stage.parent.Stat()
	if err != nil {
		return err
	}
	named, err := os.Stat(filepath.Dir(stage.path))
	if err != nil {
		return fmt.Errorf("output directory is inaccessible: %w", err)
	}
	if !os.SameFile(opened, named) {
		return errors.New("output directory moved or replaced")
	}
	return nil
}

func (stage *outputStage) publish() (bool, error) {
	if err := stage.verifyParent(); err != nil {
		return false, err
	}
	if err := unix.Linkat(int(stage.dir.Fd()), "archive", int(stage.parent.Fd()), stage.target, 0); err != nil {
		return false, err
	}
	return true, stage.verifyParent()
}

func (stage *outputStage) cleanup() error {
	var result error
	if stage.file != nil {
		result = errors.Join(result, wrapError("close temporary output", stage.file.Close()))
	}
	if stage.dir != nil {
		if stage.created {
			if err := unix.Unlinkat(int(stage.dir.Fd()), "archive", 0); err != nil {
				result = errors.Join(result, fmt.Errorf("remove temporary file: %w", err))
			}
		}
		var opened, named unix.Stat_t
		openedErr := unix.Fstat(int(stage.dir.Fd()), &opened)
		namedErr := unix.Fstatat(int(stage.parent.Fd()), stage.name, &named, unix.AT_SYMLINK_NOFOLLOW)
		if openedErr != nil || namedErr != nil || opened.Dev != named.Dev || opened.Ino != named.Ino {
			result = errors.Join(result, fmt.Errorf("temporary directory moved or replaced: %s", stage.path), openedErr, namedErr)
		} else if err := unix.Unlinkat(int(stage.parent.Fd()), stage.name, unix.AT_REMOVEDIR); err != nil {
			result = errors.Join(result, fmt.Errorf("remove temporary directory %s: %w", stage.path, err))
		}
		result = errors.Join(result, wrapError("close temporary directory", stage.dir.Close()))
	} else if stage.name != "" {
		if err := unix.Unlinkat(int(stage.parent.Fd()), stage.name, unix.AT_REMOVEDIR); err != nil {
			result = errors.Join(result, fmt.Errorf("remove unverified temporary directory %s: %w", stage.path, err))
		}
	}
	if stage.parent != nil {
		result = errors.Join(result, wrapError("close output directory", stage.parent.Close()))
	}
	return result
}
