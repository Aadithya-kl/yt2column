//go:build test

package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// childInputsChildEnv marks the test binary started by
// TestChildProcessInputsInCacheKey as the child that runs the helpers.
const childInputsChildEnv = "YT2COLUMN_TEST_CHILD_INPUTS_CHILD"

// childInputsScripts are the repository scripts the tests of this package run
// through runScript.
var childInputsScripts = []string{adrCandidatesPath, highReviewDecisionPath, reviewRecordsPath}

// TestChildProcessInputsInCacheKey checks that the helpers that hand a
// repository file to a child process (runScript a script to bash,
// makeDryRun the Makefile to make) make that file part of the test's cache
// key. The go command keys a cached test result on the files the test process
// opened, which it reads from the test log the process writes
// (-test.testlogfile); a file only the child opens is not in that log, so
// editing that file alone would leave a cached PASS behind. The test starts
// this test binary again with a test log, has it run each script through
// runScript and make through makeDryRun, and checks that the log records an
// open of each file.
func TestChildProcessInputsInCacheKey(t *testing.T) {
	if os.Getenv(childInputsChildEnv) == "1" {
		bash := requireBash4(t)
		for _, script := range childInputsScripts {
			// No arguments: every script stops at its argument check, and
			// only the open of the script matters here.
			newGitFixture(t).runScript(bash, script, nil, scriptRunOptions{})
		}
		makeDryRun(t, "build")
		return
	}
	t.Parallel()
	logFile := filepath.Join(t.TempDir(), "testlog")
	cmd := exec.Command(os.Args[0], "-test.run=^TestChildProcessInputsInCacheKey$", "-test.testlogfile="+logFile) //nolint:gosec // the test binary itself, re-run as the child
	cmd.Env = append(os.Environ(), childInputsChildEnv+"=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the child test failed: %v\n%s", err, out)
	}
	opened := readTestLogOpens(t, logFile)
	for _, file := range slices.Concat(childInputsScripts, []string{filepath.Join(repositoryRoot, "Makefile")}) {
		abs, err := filepath.Abs(file)
		if err != nil {
			t.Fatalf("resolve %s: %v", file, err)
		}
		if !opened[abs] {
			t.Errorf("the test process did not open %s, so the file is not part of the test's cache key", file)
		}
	}
}

// readTestLogOpens returns the absolute paths of the "open" lines of the test
// log at path, the format the go command reads to compute a test's cache key.
// A relative path in the log is relative to the child's working directory,
// which is this package's directory as the parent's is.
func readTestLogOpens(t *testing.T, path string) map[string]bool {
	t.Helper()
	f, err := os.Open(path) //nolint:gosec // a path under t.TempDir
	if err != nil {
		t.Fatalf("open the test log: %v", err)
	}
	defer func() { _ = f.Close() }()
	const header = "# test log"
	opened := map[string]bool{}
	sc := bufio.NewScanner(f)
	sawHeader := false
	for sc.Scan() {
		line := sc.Text()
		if !sawHeader {
			if line != header {
				t.Fatalf("the test log starts with %q, not %q", line, header)
			}
			sawHeader = true
			continue
		}
		if name, ok := strings.CutPrefix(line, "open "); ok {
			abs, err := filepath.Abs(name)
			if err != nil {
				t.Fatalf("resolve %s: %v", name, err)
			}
			opened[abs] = true
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read the test log: %v", err)
	}
	if !sawHeader {
		t.Fatal("the test log is empty")
	}
	return opened
}
