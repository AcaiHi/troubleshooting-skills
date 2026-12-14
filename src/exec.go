package main

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
)

// cmdResult captures stdout, stderr, and the process exit code of an external command.
type cmdResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// commandRunner executes external commands so unit tests can intercept or inspect invocations.
type commandRunner interface {
	LookPath(file string) (string, error)
	Run(dir string, name string, args ...string) (cmdResult, error)
}

type osRunner struct{}

func (osRunner) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

func (osRunner) Run(dir string, name string, args ...string) (cmdResult, error) {
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	res := cmdResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: 0,
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
			return res, fmt.Errorf("%s %v exited %d: %s", name, args, res.ExitCode, trimOutput(res.Stderr, res.Stdout))
		}
		res.ExitCode = -1
		return res, fmt.Errorf("run %s: %w", name, err)
	}
	return res, nil
}

func trimOutput(primary, fallback string) string {
	s := primary
	if len(s) == 0 {
		s = fallback
	}
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
