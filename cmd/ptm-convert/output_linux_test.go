package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestNewOutputStageWithRestrictiveUmask(t *testing.T) {
	if parent := os.Getenv("PTM_TEST_UMASK_PARENT"); parent != "" {
		unix.Umask(0777)
		stage, err := newOutputStage(filepath.Join(parent, "output.zip"))
		if err == nil {
			if err := stage.cleanup(); err != nil {
				t.Fatalf("cleanup: %v", err)
			}
		}
		entries, readErr := os.ReadDir(parent)
		if readErr != nil || len(entries) != 0 {
			t.Fatalf("temporary entries remain: %v, read error: %v, stage error: %v", entries, readErr, err)
		}
		return
	}
	parent := t.TempDir()
	command := exec.Command(os.Args[0], "-test.run=^TestNewOutputStageWithRestrictiveUmask$")
	command.Env = append(os.Environ(), "PTM_TEST_UMASK_PARENT="+parent)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("child process: %v\n%s", err, output)
	}
}

func TestCleanupUnopenedDirectoryRejectsReplacements(t *testing.T) {
	for _, replacement := range []string{"symlink", "nonempty"} {
		t.Run(replacement, func(t *testing.T) {
			parentPath := t.TempDir()
			target := filepath.Join(parentPath, "target")
			if err := os.Mkdir(target, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(target, "keep"), []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			name := "stage"
			stagePath := filepath.Join(parentPath, name)
			if replacement == "symlink" {
				if err := os.Symlink(target, stagePath); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Rename(target, stagePath); err != nil {
				t.Fatal(err)
			}
			parent, err := os.Open(parentPath)
			if err != nil {
				t.Fatal(err)
			}
			stage := outputStage{parent: parent, name: name, path: stagePath}
			if err := stage.cleanup(); err == nil {
				t.Fatal("cleanup accepted replacement")
			}
			if _, err := os.Lstat(stagePath); err != nil {
				t.Fatalf("replacement removed: %v", err)
			}
			if replacement == "symlink" {
				if _, err := os.Stat(filepath.Join(target, "keep")); err != nil {
					t.Fatalf("symlink target changed: %v", err)
				}
			}
		})
	}
}

func TestNewOutputStageInSetgidDirectory(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, os.ModeSetgid|0700); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(parent, "probe")
	if err := os.Mkdir(probe, 0700); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(probe)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSetgid == 0 {
		t.Skip("filesystem does not retain inherited setgid")
	}

	stage, err := newOutputStage(filepath.Join(parent, "output.zip"))
	if err != nil {
		t.Fatalf("newOutputStage in setgid directory: %v", err)
	}
	t.Cleanup(func() {
		if err := stage.cleanup(); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	var stat unix.Stat_t
	if err := unix.Fstat(int(stage.dir.Fd()), &stat); err != nil {
		t.Fatal(err)
	}
	if stat.Uid != uint32(unix.Geteuid()) || stat.Mode&07777 != 02700 {
		t.Fatalf("temporary directory owner=%d mode=%#o, want owner=%d mode=02700", stat.Uid, stat.Mode&07777, unix.Geteuid())
	}
}

func TestPrivateOutputDirectoryPermissions(t *testing.T) {
	owner := uint32(unix.Geteuid())
	tests := []struct {
		name  string
		uid   uint32
		mode  uint32
		valid bool
	}{
		{"private", owner, 0700, true},
		{"private setgid", owner, 02700, true},
		{"wrong owner", owner ^ 1, 0700, false},
		{"wrong owner setgid", owner ^ 1, 02700, false},
		{"missing owner read", owner, 0300, false},
		{"missing owner write", owner, 0500, false},
		{"missing owner execute", owner, 0600, false},
		{"group read", owner, 0740, false},
		{"group write", owner, 0720, false},
		{"group execute", owner, 0710, false},
		{"other read", owner, 0704, false},
		{"other write", owner, 0702, false},
		{"other execute", owner, 0701, false},
		{"setuid", owner, 04700, false},
		{"sticky", owner, 01700, false},
		{"setgid and setuid", owner, 06700, false},
		{"setgid and sticky", owner, 03700, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stat := unix.Stat_t{Uid: test.uid, Mode: test.mode}
			if got := privateOutputDirectory(stat); got != test.valid {
				t.Errorf("privateOutputDirectory(uid=%d, mode=%#o) = %t, want %t", test.uid, test.mode, got, test.valid)
			}
		})
	}
}
