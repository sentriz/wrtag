// Command docker-entry is the container entrypoint. It optionally drops privileges
// to PUID:PGID, ensuring the writable wrtagweb state directory is owned by that user,
// and then execs the requested command.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

func main() {
	if err := run(os.Args[1:], os.Getenv); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "docker-entry: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, getenv func(string) string) error {
	if len(args) == 0 {
		return errors.New("no command specified")
	}

	uid, gid, err := parseIDs(getenv)
	if err != nil {
		return err
	}

	// Preserve existing behaviour: PUID=0 (the default) keeps the current user.
	if uid != 0 {
		if os.Geteuid() != 0 {
			return errors.New("PUID is set but the container is not running as root")
		}
		if err := prepareHome(wrtagHome, uid, gid); err != nil {
			return err
		}
		if err := prepareStateDir(getenv("WRTAG_WEB_DB_PATH"), uid, gid); err != nil {
			return err
		}
		if err := switchUser(uid, gid); err != nil {
			return err
		}
		if err := os.Setenv("HOME", wrtagHome); err != nil {
			return fmt.Errorf("set HOME: %w", err)
		}
	}

	path, err := exec.LookPath(args[0])
	if err != nil {
		return fmt.Errorf("find command %q: %w", args[0], err)
	}
	return syscall.Exec(path, args, os.Environ()) //nolint:gosec // this entrypoint exists to exec the requested command
}

const wrtagHome = "/home/wrtag"

func parseIDs(getenv func(string) string) (int, int, error) {
	parse := func(key string) (int, error) {
		value := getenv(key)
		if value == "" {
			return 0, nil
		}
		id, err := strconv.Atoi(value)
		if err != nil || id < 0 {
			return 0, fmt.Errorf("invalid %s %q", key, value)
		}
		return id, nil
	}

	uid, err := parse("PUID")
	if err != nil {
		return 0, 0, err
	}
	gid, err := parse("PGID")
	if err != nil {
		return 0, 0, err
	}
	return uid, gid, nil
}

func prepareHome(home string, uid, gid int) error {
	if err := os.MkdirAll(home, 0o755); err != nil { //nolint:gosec // match adduser home directory permissions
		return fmt.Errorf("create home directory %q: %w", home, err)
	}
	if err := os.Chown(home, uid, gid); err != nil {
		return fmt.Errorf("chown home directory %q: %w", home, err)
	}
	return nil
}

func prepareStateDir(dbPath string, uid, gid int) error {
	if dbPath == "" {
		return nil
	}

	dbDir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dbDir, 0o755); err != nil { //nolint:gosec // match mkdir -p permissions from the previous entrypoint
		return fmt.Errorf("create state directory %q: %w", dbDir, err)
	}
	if err := os.Chown(dbDir, uid, gid); err != nil {
		return fmt.Errorf("chown state directory %q: %w", dbDir, err)
	}

	info, err := os.Stat(dbPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("stat state file %q: %w", dbPath, err)
	case info.Mode().IsRegular():
		if err := os.Chown(dbPath, uid, gid); err != nil {
			return fmt.Errorf("chown state file %q: %w", dbPath, err)
		}
	}
	return nil
}

func switchUser(uid, gid int) error {
	return switchUserWith(uid, gid, syscall.Setgroups, syscall.Setgid, syscall.Setuid)
}

func switchUserWith(uid, gid int, setgroups func([]int) error, setgid, setuid func(int) error) error {
	if err := setgroups([]int{gid}); err != nil {
		return fmt.Errorf("setgroups: %w", err)
	}
	if err := setgid(gid); err != nil {
		return fmt.Errorf("setgid %d: %w", gid, err)
	}
	if err := setuid(uid); err != nil {
		return fmt.Errorf("setuid %d: %w", uid, err)
	}
	return nil
}
