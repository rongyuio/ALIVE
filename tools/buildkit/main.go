// Command buildkit holds the build-time actions the Makefile used to express
// in PowerShell. Each subcommand is a thin, testable action; the Makefile owns
// the constants and calls it in one line per target.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fatal("buildkit: usage: buildkit <run|preflight|clean|fetch-mpv|lint-version|when-code|fork-diff> [args]")
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = runCmd(os.Args[2:])
	case "preflight":
		err = preflightCmd(os.Args[2:])
	case "clean":
		err = cleanCmd(os.Args[2:])
	case "fetch-mpv":
		err = fetchMPVCmd(os.Args[2:])
	case "lint-version":
		err = lintVersionCmd(os.Args[2:])
	case "when-code":
		err = whenCodeCmd(os.Args[2:])
	case "fork-diff":
		err = forkDiffCmd(os.Args[2:])
	default:
		err = fmt.Errorf("buildkit: unknown subcommand %q", os.Args[1])
	}
	if err != nil {
		fatal(err.Error())
	}
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// run sets the requested environment, optionally creates a socket parent
// directory, prints the automation line, then execs the child with its args.
func runCmd(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	var envs stringList
	fs.Var(&envs, "env", "NAME=VALUE (repeatable)")
	socketDir := fs.String("socket-dir", "", "directory to create before starting the child")
	execName := fs.String("exec", "go", "child executable")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *socketDir != "" {
		if err := os.MkdirAll(*socketDir, 0o755); err != nil {
			return fmt.Errorf("create socket dir: %w", err)
		}
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return fmt.Errorf("run: missing child arguments")
	}
	for _, pair := range envs {
		name, value, ok := strings.Cut(pair, "=")
		if !ok || name == "" {
			return fmt.Errorf("run: bad -env %q", pair)
		}
		if err := os.Setenv(name, value); err != nil {
			return err
		}
		if name == "MYGO_AUTOMATION" {
			fmt.Printf("MYGO_AUTOMATION=%s\n", value)
		}
	}
	cmd := exec.Command(*execName, rest...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// preflight checks a build prerequisite. Missing gcc gets the cgo explanation;
// golangci-lint also gets its version checked against -want.
func preflightCmd(args []string) error {
	fs := flag.NewFlagSet("preflight", flag.ContinueOnError)
	tool := fs.String("tool", "", "tool name")
	want := fs.String("want", "", "required version, e.g. v2.15.0")
	searchPath := fs.String("path", "", "PATH to search (default: current PATH)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *tool == "" {
		return fmt.Errorf("preflight: -tool is required")
	}
	path := *searchPath
	if path == "" {
		path = os.Getenv("PATH")
	}
	found, err := lookPath2(*tool, path)
	if err != nil {
		if *tool == "gcc" {
			return fmt.Errorf("race needs cgo, cgo needs gcc: no gcc in PATH")
		}
		return fmt.Errorf("%s not in PATH: install the official %s release, not go install", *tool, *want)
	}
	if *want == "" {
		return nil
	}
	out, err := exec.Command(found, "--version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s --version: %w", *tool, err)
	}
	needle := strings.TrimPrefix(*want, "v")
	if !strings.Contains(string(out), needle) {
		return fmt.Errorf("golangci-lint version mismatch: %s / want %s", strings.TrimSpace(string(out)), *want)
	}
	return nil
}

// clean removes only the literal build directory; it accepts no arguments.
func cleanCmd(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("clean: usage: buildkit clean")
	}
	return os.RemoveAll(filepath.Join(".", "build"))
}

// lookPath2 is LookPath against an explicit PATH, so tests can use a fixture
// directory without mutating the process environment.
func lookPath2(name, path string) (string, error) {
	names := []string{name}
	if runtime.GOOS == "windows" {
		for _, ext := range []string{".exe", ".bat", ".cmd"} {
			if !strings.EqualFold(filepath.Ext(name), ext) {
				names = append(names, name+ext)
			}
		}
	}
	for _, dir := range filepath.SplitList(path) {
		for _, candidateName := range names {
			candidate := filepath.Join(dir, candidateName)
			if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
				return candidate, nil
			}
		}
	}
	return "", fmt.Errorf("%s not found in PATH", name)
}
