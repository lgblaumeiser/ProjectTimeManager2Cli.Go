package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/api"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/legacybackup"
)

func fixture(t *testing.T, dir string) (string, []byte) {
	t.Helper()
	data, err := os.ReadFile("../../internal/legacybackup/testdata/legacy-single-user.zip")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "input.zip")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path, data
}

func assertFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("file %s changed or cannot be read: %v", path, err)
	}
}

func assertEntries(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(want) {
		t.Fatalf("unexpected files in %s: %v", dir, entries)
	}
	for index, name := range want {
		if entries[index].Name() != name {
			t.Fatalf("unexpected files in %s: %v", dir, entries)
		}
	}
}

func TestRunConversion(t *testing.T) {
	dir := t.TempDir()
	input, original := fixture(t, dir)
	output := filepath.Join(dir, "output.zip")
	var stdout, stderr bytes.Buffer
	if code := run([]string{input, output}, &stdout, &stderr); code != 0 {
		t.Fatalf("run returned %d: %s", code, &stderr)
	}
	if stderr.Len() != 0 || !strings.Contains(stdout.String(), "2 activities") || !strings.Contains(stdout.String(), "2 bookings") || !strings.Contains(stdout.String(), output) {
		t.Fatalf("unexpected output: stdout=%q stderr=%q", &stdout, &stderr)
	}
	archive, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.ValidateRestoreArchive(archive); err != nil {
		t.Fatalf("invalid converted archive: %v", err)
	}
	expected, err := legacybackup.Convert(original)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(archive, expected.Archive) {
		t.Fatal("published archive differs from validated conversion")
	}
	info, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("output permissions = %04o, want 0600", info.Mode().Perm())
	}
	assertFile(t, input, original)
	assertEntries(t, dir, "input.zip", "output.zip")
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("stdout failure")
}

func TestRunReportsStdoutFailureAfterPublication(t *testing.T) {
	dir := t.TempDir()
	input, _ := fixture(t, dir)
	output := filepath.Join(dir, "output.zip")
	var stderr bytes.Buffer
	if code := run([]string{input, output}, failingWriter{}, &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1; stderr=%q", code, &stderr)
	}
	if !strings.Contains(stderr.String(), output) || !strings.Contains(stderr.String(), "stdout failure") {
		t.Fatalf("error must identify published output and stdout failure: %q", &stderr)
	}
	archive, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.ValidateRestoreArchive(archive); err != nil {
		t.Fatalf("published archive invalid: %v", err)
	}
}

func TestRunRejectsSwappedTemporaryPath(t *testing.T) {
	for _, replacement := range []string{"symlink", "regular"} {
		t.Run(replacement, func(t *testing.T) {
			testRunRejectsSwappedTemporaryPath(t, replacement)
		})
	}
}

func testRunRejectsSwappedTemporaryPath(t *testing.T, replacement string) {
	t.Helper()
	dir := t.TempDir()
	input, _ := fixture(t, dir)
	output := filepath.Join(dir, "output.zip")
	attacker := filepath.Join(dir, "attacker")
	if err := os.WriteFile(attacker, []byte("attacker content"), 0644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	hooks := conversionHooks{beforePublish: func(temp string) {
		replace := func() {
			if replacement == "symlink" {
				if err := os.Symlink(attacker, temp); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(temp, []byte("attacker content"), 0644); err != nil {
				t.Fatal(err)
			}
		}
		private := filepath.Dir(temp)
		if private == dir {
			if err := os.Rename(temp, temp+"-moved"); err != nil {
				t.Fatal(err)
			}
			replace()
			return
		}
		if err := os.Rename(private, private+"-moved"); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(private, 0700); err != nil {
			t.Fatal(err)
		}
		replace()
	}}
	code := runWithHooks([]string{input, output}, &stdout, &stderr, hooks)
	info, err := os.Lstat(output)
	if os.IsNotExist(err) {
		if code == 0 || stderr.Len() == 0 {
			t.Fatalf("missing output reported as success: stdout=%q stderr=%q", &stdout, &stderr)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Fatalf("published attacker-controlled file: mode %v", info.Mode())
	}
	archive, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.ValidateRestoreArchive(archive); err != nil {
		t.Fatalf("published invalid archive: %v", err)
	}
	inputBytes, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := legacybackup.Convert(inputBytes)
	if err != nil || !bytes.Equal(archive, expected.Archive) {
		t.Fatalf("published archive differs from validated conversion: %v", err)
	}
	if code != 0 && (!strings.Contains(stderr.String(), output) || stdout.Len() != 0) {
		t.Fatalf("published output not reported on failure: stdout=%q stderr=%q", &stdout, &stderr)
	}
}

func TestRunReportsWriteAndCleanupFailures(t *testing.T) {
	dir := t.TempDir()
	input, _ := fixture(t, dir)
	output := filepath.Join(dir, "output.zip")
	var stdout, stderr bytes.Buffer
	created := false
	hooks := conversionHooks{
		afterTemp: func(string) { created = true },
		write: func(file *os.File, data []byte) (int, error) {
			if _, err := file.Write(data[:1]); err != nil {
				t.Fatal(err)
			}
			return 1, errors.New("simulated write failure")
		},
		cleanup: func(remove func() error) error {
			if err := remove(); err != nil {
				t.Fatal(err)
			}
			return errors.New("simulated cleanup failure")
		},
	}
	code := runWithHooks([]string{input, output}, &stdout, &stderr, hooks)
	if !created || code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "simulated write failure") || !strings.Contains(stderr.String(), "simulated cleanup failure") {
		t.Fatalf("code=%d created=%v stdout=%q stderr=%q", code, created, &stdout, &stderr)
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		t.Fatalf("partial output exists: %v", err)
	}
}

func TestRunReportsCleanupFailureAfterPublication(t *testing.T) {
	dir := t.TempDir()
	input, _ := fixture(t, dir)
	output := filepath.Join(dir, "output.zip")
	var stdout, stderr bytes.Buffer
	hooks := conversionHooks{cleanup: func(remove func() error) error {
		if err := remove(); err != nil {
			t.Fatal(err)
		}
		return errors.New("simulated cleanup failure")
	}}
	code := runWithHooks([]string{input, output}, &stdout, &stderr, hooks)
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "simulated cleanup failure") || !strings.Contains(stderr.String(), output) {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	archive, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.ValidateRestoreArchive(archive); err != nil {
		t.Fatal(err)
	}
}

func TestRunDestinationRacePreservesWinner(t *testing.T) {
	dir := t.TempDir()
	input, _ := fixture(t, dir)
	output := filepath.Join(dir, "output.zip")
	winner := []byte("race winner")
	hooks := conversionHooks{beforePublish: func(string) {
		if err := os.WriteFile(output, winner, 0644); err != nil {
			t.Fatal(err)
		}
	}}
	var stdout, stderr bytes.Buffer
	if code := runWithHooks([]string{input, output}, &stdout, &stderr, hooks); code != 1 || stdout.Len() != 0 || stderr.Len() == 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	assertFile(t, output, winner)
	assertEntries(t, dir, "input.zip", "output.zip")
}

func TestRunRejectsReplacedDestinationDirectory(t *testing.T) {
	dir := t.TempDir()
	input, _ := fixture(t, dir)
	targetDir := filepath.Join(dir, "target")
	if err := os.Mkdir(targetDir, 0700); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(targetDir, "output.zip")
	hooks := conversionHooks{beforePublish: func(string) {
		if err := os.Rename(targetDir, targetDir+"-moved"); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(targetDir, 0700); err != nil {
			t.Fatal(err)
		}
	}}
	var stdout, stderr bytes.Buffer
	if code := runWithHooks([]string{input, output}, &stdout, &stderr, hooks); code != 1 || stdout.Len() != 0 || stderr.Len() == 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	for _, path := range []string{output, filepath.Join(targetDir+"-moved", "output.zip")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected output at %s: %v", path, err)
		}
	}
}

func TestRunReportsRemainingTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	input, _ := fixture(t, dir)
	output := filepath.Join(dir, "output.zip")
	var tempPath string
	hooks := conversionHooks{
		afterTemp: func(path string) { tempPath = path },
		write: func(file *os.File, data []byte) (int, error) {
			return file.Write(data[:1])
		},
		cleanup: func(func() error) error { return errors.New("cleanup denied") },
	}
	var stdout, stderr bytes.Buffer
	if code := runWithHooks([]string{input, output}, &stdout, &stderr, hooks); code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "cleanup denied") || !strings.Contains(stderr.String(), filepath.Dir(tempPath)) {
		t.Fatalf("code=%d stdout=%q stderr=%q temp=%q", code, &stdout, &stderr, tempPath)
	}
	if _, err := os.Stat(tempPath); err != nil {
		t.Fatalf("expected temporary file to remain: %v", err)
	}
}

func TestRunReportsHelpStdoutFailure(t *testing.T) {
	var stderr bytes.Buffer
	if code := run([]string{"--help"}, failingWriter{}, &stderr); code != 1 || !strings.Contains(stderr.String(), "stdout failure") {
		t.Fatalf("code=%d stderr=%q", code, &stderr)
	}
}

func TestRunPreservesFiles(t *testing.T) {
	for _, scenario := range []string{"existing", "same", "symlink", "hardlink", "dangling-symlink", "multiple-users", "invalid", "missing-input", "missing-directory", "oversized"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			input, original := fixture(t, dir)
			output := filepath.Join(dir, "output.zip")
			var existing []byte
			switch scenario {
			case "existing":
				existing = []byte("existing output")
				if err := os.WriteFile(output, existing, 0600); err != nil {
					t.Fatal(err)
				}
			case "same":
				output = input
			case "symlink":
				if err := os.Symlink(input, output); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			case "hardlink":
				if err := os.Link(input, output); err != nil {
					t.Skipf("hard link unavailable: %v", err)
				}
			case "dangling-symlink":
				if err := os.Symlink(filepath.Join(dir, "absent"), output); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			case "multiple-users":
				var buffer bytes.Buffer
				writer := zip.NewWriter(&buffer)
				for index, user := range []string{"alice", "bob"} {
					entry, err := writer.Create(fmt.Sprintf("%d.user", index+1))
					if err != nil {
						t.Fatal(err)
					}
					if _, err := fmt.Fprintf(entry, `{"id":%d,"username":%q,"password":"private-test-secret"}`, index+1, user); err != nil {
						t.Fatal(err)
					}
				}
				if err := writer.Close(); err != nil {
					t.Fatal(err)
				}
				original = buffer.Bytes()
				if err := os.WriteFile(input, original, 0600); err != nil {
					t.Fatal(err)
				}
			case "invalid":
				original = []byte("not a zip")
				if err := os.WriteFile(input, original, 0600); err != nil {
					t.Fatal(err)
				}
			case "missing-input":
				input = filepath.Join(dir, "missing.zip")
			case "missing-directory":
				output = filepath.Join(dir, "missing", "output.zip")
			case "oversized":
				file, err := os.OpenFile(input, os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				if err := file.Truncate(api.MaxRestoreBytes + 1); err != nil {
					t.Fatal(err)
				}
				if err := file.Close(); err != nil {
					t.Fatal(err)
				}
				original, err = os.ReadFile(input)
				if err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			if code := run([]string{input, output}, &stdout, &stderr); code != 1 || stderr.Len() == 0 || stdout.Len() != 0 {
				t.Fatalf("run: code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
			}
			if strings.Contains(stderr.String(), "private-test-secret") {
				t.Fatal("error disclosed user data")
			}
			if scenario == "missing-input" {
				assertFile(t, filepath.Join(dir, "input.zip"), original)
			} else {
				assertFile(t, input, original)
			}
			if scenario == "existing" {
				assertFile(t, output, existing)
			}
			if scenario == "symlink" || scenario == "hardlink" {
				assertFile(t, output, original)
			}
			if scenario == "dangling-symlink" {
				if info, err := os.Lstat(output); err != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Fatalf("symlink changed: %v", err)
				}
			}
			if scenario == "existing" || scenario == "symlink" || scenario == "hardlink" || scenario == "dangling-symlink" {
				assertEntries(t, dir, "input.zip", "output.zip")
			} else {
				assertEntries(t, dir, "input.zip")
			}
		})
	}
}

func TestRunConcurrentNoReplace(t *testing.T) {
	dir := t.TempDir()
	input, original := fixture(t, dir)
	output := filepath.Join(dir, "output.zip")
	const workers = 16
	results := make(chan int, workers)
	start := make(chan struct{})
	var group sync.WaitGroup
	for index := 0; index < workers; index++ {
		group.Go(func() {
			<-start
			results <- run([]string{input, output}, &bytes.Buffer{}, &bytes.Buffer{})
		})
	}
	close(start)
	group.Wait()
	close(results)
	successes := 0
	for result := range results {
		if result == 0 {
			successes++
		} else if result != 1 {
			t.Fatalf("unexpected status %d", result)
		}
	}
	if successes != 1 {
		t.Fatalf("got %d successful publications, want 1", successes)
	}
	archive, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.ValidateRestoreArchive(archive); err != nil {
		t.Fatal(err)
	}
	assertFile(t, input, original)
	assertEntries(t, dir, "input.zip", "output.zip")
}

func TestRunUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"one"}, {"one", "two", "three"}, {"--unknown"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 || stderr.Len() == 0 {
			t.Errorf("run(%q): code=%d stdout=%q stderr=%q", args, code, &stdout, &stderr)
		}
	}
	for _, flag := range []string{"--help", "-h"} {
		var stdout, stderr bytes.Buffer
		if code := run([]string{flag}, &stdout, &stderr); code != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), "restore") || !strings.Contains(stdout.String(), "replac") {
			t.Errorf("run(%q): code=%d stdout=%q stderr=%q", flag, code, &stdout, &stderr)
		}
	}
}
