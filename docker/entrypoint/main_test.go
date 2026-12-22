package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestParseIDs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		vars    map[string]string
		wantUID int
		wantGID int
		wantErr string
	}{
		{name: "unset defaults to root", vars: map[string]string{}},
		{name: "zero defaults to root", vars: map[string]string{"PUID": "0", "PGID": "0"}},
		{name: "valid ids", vars: map[string]string{"PUID": "1000", "PGID": "2000"}, wantUID: 1000, wantGID: 2000},
		{name: "invalid uid", vars: map[string]string{"PUID": "abc"}, wantErr: "PUID"},
		{name: "negative uid", vars: map[string]string{"PUID": "-1"}, wantErr: "PUID"},
		{name: "invalid gid", vars: map[string]string{"PGID": "abc"}, wantErr: "PGID"},
		{name: "negative gid", vars: map[string]string{"PGID": "-1"}, wantErr: "PGID"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uid, gid, err := parseIDs(env(tt.vars))
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantUID, uid)
			assert.Equal(t, tt.wantGID, gid)
		})
	}
}

func TestPrepareHome(t *testing.T) {
	t.Parallel()

	uid, gid := chownIDs()
	home := filepath.Join(t.TempDir(), "home", "wrtag")

	require.NoError(t, prepareHome(home, uid, gid))
	assertOwnedBy(t, home, uid, gid)

	// Idempotent when the directory already exists.
	require.NoError(t, prepareHome(home, uid, gid))
	assertOwnedBy(t, home, uid, gid)
}

func TestPrepareStateDir(t *testing.T) {
	t.Parallel()

	uid, gid := chownIDs()

	t.Run("no path", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, prepareStateDir("", uid, gid))
	})

	t.Run("creates missing directory and skips missing file", func(t *testing.T) {
		t.Parallel()

		stateDir := filepath.Join(t.TempDir(), "state")
		dbPath := filepath.Join(stateDir, "wrtag.db")

		require.NoError(t, prepareStateDir(dbPath, uid, gid))
		assertOwnedBy(t, stateDir, uid, gid)

		_, err := os.Stat(dbPath)
		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("chowns existing file", func(t *testing.T) {
		t.Parallel()

		stateDir := t.TempDir()
		dbPath := filepath.Join(stateDir, "wrtag.db")
		require.NoError(t, os.WriteFile(dbPath, []byte("data"), 0o600))

		require.NoError(t, prepareStateDir(dbPath, uid, gid))
		assertOwnedBy(t, stateDir, uid, gid)
		assertOwnedBy(t, dbPath, uid, gid)
	})

	t.Run("ignores non-regular file", func(t *testing.T) {
		t.Parallel()

		stateDir := t.TempDir()
		dbPath := filepath.Join(stateDir, "wrtag.db")
		require.NoError(t, os.Mkdir(dbPath, 0o755))

		require.NoError(t, prepareStateDir(dbPath, uid, gid))
		assertOwnedBy(t, stateDir, uid, gid)
	})
}

func TestRunErrors(t *testing.T) {
	t.Parallel()

	err := run(nil, env(nil))
	require.ErrorContains(t, err, "no command specified")

	err = run([]string{"wrtag"}, env(map[string]string{"PUID": "abc"}))
	require.ErrorContains(t, err, "invalid PUID")

	err = run([]string{"wrtag"}, env(map[string]string{"PGID": "-1"}))
	require.ErrorContains(t, err, "invalid PGID")

	if os.Geteuid() != 0 {
		err = run([]string{"wrtag"}, env(map[string]string{"PUID": "1000"}))
		require.ErrorContains(t, err, "not running as root")
	}

	err = run([]string{"docker-entry-test-nonexistent-command"}, env(nil))
	require.ErrorContains(t, err, "find command")
}

func TestSwitchUserWith(t *testing.T) {
	t.Parallel()

	t.Run("order", func(t *testing.T) {
		t.Parallel()

		var calls []string
		var groups []int
		require.NoError(t, switchUserWith(
			1000,
			2000,
			func(g []int) error {
				calls = append(calls, "setgroups")
				groups = g
				return nil
			},
			func(gid int) error {
				assert.Equal(t, 2000, gid)
				calls = append(calls, "setgid")
				return nil
			},
			func(uid int) error {
				assert.Equal(t, 1000, uid)
				calls = append(calls, "setuid")
				return nil
			},
		))
		assert.Equal(t, []int{2000}, groups)
		assert.Equal(t, []string{"setgroups", "setgid", "setuid"}, calls)
	})

	t.Run("errors stop the chain", func(t *testing.T) {
		t.Parallel()

		stop := errors.New("stop")
		noopGroups := func([]int) error { return nil }
		noopID := func(int) error { return nil }

		err := switchUserWith(1000, 2000, func([]int) error { return stop }, noopID, noopID)
		require.ErrorIs(t, err, stop)
		assert.ErrorContains(t, err, "setgroups")

		err = switchUserWith(1000, 2000, noopGroups, func(int) error { return stop }, noopID)
		require.ErrorIs(t, err, stop)
		assert.ErrorContains(t, err, "setgid")

		err = switchUserWith(1000, 2000, noopGroups, noopID, func(int) error { return stop })
		require.ErrorIs(t, err, stop)
		assert.ErrorContains(t, err, "setuid")
	})
}

// chownIDs returns a uid/gid pair this test process is permitted to chown to.
func chownIDs() (int, int) {
	if os.Geteuid() == 0 {
		return 65532, 65532
	}
	return os.Getuid(), os.Getgid()
}

func assertOwnedBy(t *testing.T, path string, uid, gid int) {
	t.Helper()

	info, err := os.Stat(path)
	require.NoError(t, err)

	stat, ok := info.Sys().(*syscall.Stat_t)
	require.True(t, ok)
	assert.Equal(t, uid, int(stat.Uid))
	assert.Equal(t, gid, int(stat.Gid))
}
