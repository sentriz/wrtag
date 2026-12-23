package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.senan.xyz/wrtag"
	"go.senan.xyz/wrtag/checks"
)

func runLintCommand(ctx context.Context, cfg *wrtag.Config, args []string) error {
	flag := flag.NewFlagSet("lint", flag.ExitOnError)
	var (
		checkNames = flag.String("check", "", "Comma-separated list of checks to run (default tags,orphan)")
		jsonOut    = flag.Bool("json", false, "Output findings as JSON")
		jsonlOut   = flag.Bool("jsonl", false, "Output findings as JSON lines")
		failOn     = flag.String("fail-on", string(checks.SeverityError), "Exit non-zero on findings at or above this severity: info, warning, error, or never")
	)
	flag.Parse(args)

	if *jsonOut && *jsonlOut {
		return errors.New("cannot use both -json and -jsonl")
	}
	var format checks.OutputFormat
	switch {
	case *jsonOut:
		format = checks.OutputJSON
	case *jsonlOut:
		format = checks.OutputJSONL
	default:
		format = checks.OutputHuman
	}

	failEnabled, failSeverity, err := parseFailOn(*failOn)
	if err != nil {
		return err
	}

	var names []string
	for name := range strings.SplitSeq(*checkNames, ",") {
		name = strings.TrimSpace(name)
		if name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		names = checks.DefaultCheckNames()
	}

	available := checks.BuiltinChecks(checks.BuiltinOptions{
		KeepTags:   cfg.TagConfig.Keep,
		IgnoreTags: cfg.LintIgnoreTags,
		KeepFiles:  cfg.KeepFiles,
		PathFormat: &cfg.PathFormat,
		Releases:   &cfg.MusicBrainzClient,
	})
	selected, err := checks.Select(available, names)
	if err != nil {
		return fmt.Errorf("select checks: %w", err)
	}
	for _, c := range selected {
		if c.Name() == checks.NamePath && cfg.PathFormat.Root() == "" {
			return errors.New("path check requires -path-format")
		}
	}

	var dirs []string
	for _, path := range flag.Args() {
		path, err := filepath.Abs(path)
		if err != nil {
			return fmt.Errorf("make path abs: %w", err)
		}
		dirs = append(dirs, path)
	}

	findings, err := checks.Run(ctx, selected, cfg.PathFormat.Root(), dirs)
	if err != nil {
		return fmt.Errorf("run checks: %w", err)
	}

	if err := checks.WriteFindings(os.Stdout, findings, format); err != nil {
		return fmt.Errorf("write findings: %w", err)
	}

	if failEnabled && checks.HasFindingsAtOrAbove(findings, failSeverity) {
		return fmt.Errorf("found findings at or above %s severity", failSeverity)
	}
	return nil
}

func parseFailOn(value string) (enabled bool, severity checks.Severity, err error) {
	if value == "never" {
		return false, "", nil
	}
	severity, err = checks.ParseSeverity(value)
	if err != nil {
		return false, "", fmt.Errorf("parse fail-on: %w", err)
	}
	return true, severity, nil
}
