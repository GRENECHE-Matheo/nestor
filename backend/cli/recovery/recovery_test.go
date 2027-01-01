package recovery

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/libtnb/sqlite"
	mobyMount "github.com/moby/moby/api/types/mount"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"getarcane.dev/arcane/v3/internal/activity"
	"getarcane.dev/arcane/v3/internal/backup"
	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/internal/kv"
	"getarcane.dev/arcane/v3/internal/settings"
	"getarcane.dev/arcane/v3/internal/system"
	"getarcane.dev/arcane/v3/internal/volume"
	"getarcane.dev/types/v3"
)

func newRestoredDatabaseForTest(t *testing.T, runIDs ...string) (string, string) {
	t.Helper()
	databaseURL := "file:" + filepath.Join(t.TempDir(), "arcane.db")
	dsn, err := database.ParseSQLiteConnectionString(databaseURL)
	require.NoError(t, err)
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&system.SystemBackupRun{}, &volume.VolumeBackup{}, &activity.Activity{}, &settings.SettingVariable{}, &backup.SystemBackupRecoveryConfig{}, &kv.KVEntry{},
	))
	require.NoError(t, db.Exec("CREATE TABLE project_backups (id text PRIMARY KEY, destination text, local_snapshot_id text, remote_snapshot_id text)").Error)
	require.NoError(t, db.Exec("INSERT INTO project_backups VALUES ('elsewhere-too', 'local_s3', 'gone', 'remote'), ('gone', 'local', 'gone', ''), ('here', 'local', 'safety-snapshot', '')").Error)
	require.NoError(t, db.Create(&settings.SettingVariable{Key: "projectsDirectory", Value: "/app/data/projects"}).Error)
	for i, id := range runIDs {
		require.NoError(t, db.Create(&system.SystemBackupRun{
			ID: id, CreatedAt: time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC),
			Status: system.SystemBackupStatusRunning,
		}).Error)
	}
	resourceType := "system_backup"
	require.NoError(t, db.Create(&activity.Activity{
		ID: "activity-1", EnvironmentID: "0", Type: types.ActivityTypeResourceAction,
		Status: types.ActivityStatusRunning, ResourceType: &resourceType,
		StartedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
	}).Error)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	return databaseURL, dsn
}

func TestFinalizeRestoredBackup(t *testing.T) {
	databaseURL, dsn := newRestoredDatabaseForTest(t, "older", "selected")
	recoveryKey, err := backup.GenerateRecoveryKey()
	require.NoError(t, err)

	install := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(install, ".env"), []byte("NESTOR_URL=http://192.168.1.50:3552\nNESTOR_ENCRYPTION_KEY=hex:new\n"), 0o600))
	require.NoError(t, finalizeRestoredBackup(t.Context(), types.RecoveryManifest{Environment: map[string]string{
		"ARCANE_DATABASE_URL":   databaseURL,
		"ARCANE_ENCRYPTION_KEY": "recovery-finalize-test-key-32bytes",
		"ARCANE_ENVIRONMENT":    "test",
	}, BackupID: "selected", ActivityID: "activity-1"}, types.RecoveryRestoreRequest{
		BackupID: "request-id", RemoteSnapshotID: "snapshot-1", S3DestinationID: "destination-1", Size: 1234,
		RecoveryKey:                recoveryKey,
		Missing:                    "a file could not be read",
		ProjectsSetting:            "/srv/projects",
		ProjectsDirectoriesSetting: `[{"path":"/srv/more","enabled":true}]`,
		SafetyBackup: &types.RecoverySafetyBackup{
			ID: "safety", LocalSnapshotID: "safety-snapshot", Size: 4321, Missing: "another file could not be read",
			CreatedAt: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC),
		},
	}, localCopies("safety-snapshot"), func(ctx context.Context) error {
		return saveInstallKey(ctx, install, "hex:new", "hex:former")
	}))

	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	var selected, older, safety system.SystemBackupRun
	require.NoError(t, db.First(&selected, "id = ?", "selected").Error)
	require.Equal(t, system.SystemBackupStatusSucceeded, selected.Status)
	require.EqualValues(t, 1234, selected.Size)
	require.Equal(t, "snapshot-1", selected.RemoteSnapshotID)
	require.Equal(t, "destination-1", selected.S3DestinationID)
	require.Equal(t, "a file could not be read", selected.Error)
	require.NoError(t, db.First(&older, "id = ?", "older").Error)
	require.Equal(t, system.SystemBackupStatusRunning, older.Status)
	require.NoError(t, db.First(&safety, "id = ?", "safety").Error)
	require.Equal(t, system.SystemBackupStatusSucceeded, safety.Status)
	require.Equal(t, system.SystemBackupTriggerSafety, safety.Trigger)
	require.Equal(t, "safety-snapshot", safety.LocalSnapshotID)
	require.EqualValues(t, 4321, safety.Size)
	require.Equal(t, "another file could not be read", safety.Error)
	var entry activity.Activity
	require.NoError(t, db.First(&entry, "id = ?", "activity-1").Error)
	require.Equal(t, types.ActivityStatusSuccess, entry.Status)
	var projectsSetting settings.SettingVariable
	require.NoError(t, db.First(&projectsSetting, "key = ?", "projectsDirectory").Error)
	require.Equal(t, "/srv/projects", projectsSetting.Value)
	var projectsDirectories settings.SettingVariable
	require.NoError(t, db.First(&projectsDirectories, "key = ?", "projectsDirectories").Error)
	require.JSONEq(t, `[{"path":"/srv/more","enabled":true}]`, projectsDirectories.Value)
	var discoveryPending settings.SettingVariable
	require.NoError(t, db.First(&discoveryPending, "key = ?", backup.ProjectDiscoveryPendingKey).Error)
	require.Equal(t, "true", discoveryPending.Value)
	storedKey, err := backup.NewRecoveryKeyStore(&database.DB{DB: db}).Get(t.Context(), backup.RecoveryKeyConfigID)
	require.NoError(t, err)
	require.Equal(t, recoveryKey, storedKey)

	// Without the former key there, the next container made from this folder could not open the restored data.
	env, err := os.ReadFile(filepath.Join(install, ".env"))
	require.NoError(t, err)
	require.Equal(t, "NESTOR_URL=http://192.168.1.50:3552\nNESTOR_ENCRYPTION_KEY=hex:former\n", string(env))
	notes := kv.NewKVService(&database.DB{DB: db})
	unsaved, err := notes.GetBool(t.Context(), backup.RecoveryKeyUnsavedKey, true)
	require.NoError(t, err)
	require.False(t, unsaved)
	pending, err := notes.GetBool(t.Context(), backup.RecoveryPendingKey, false)
	require.NoError(t, err)
	require.True(t, pending)
	var copies []struct{ ID, Destination, LocalSnapshotID string }
	require.NoError(t, db.Table("project_backups").Order("id").Find(&copies).Error)
	require.Equal(t, []struct{ ID, Destination, LocalSnapshotID string }{
		{ID: "elsewhere-too", Destination: "s3"}, {ID: "here", Destination: "local", LocalSnapshotID: "safety-snapshot"},
	}, copies)
}

func localCopies(ids ...string) func(context.Context) ([]backup.DiscoveredSnapshot, error) {
	return func(context.Context) ([]backup.DiscoveredSnapshot, error) {
		snapshots := make([]backup.DiscoveredSnapshot, 0, len(ids))
		for _, id := range ids {
			snapshots = append(snapshots, backup.DiscoveredSnapshot{ID: id})
		}
		return snapshots, nil
	}
}

func TestFinalizeRestoredBackupInternalFallsBackForLegacyManifest(t *testing.T) {
	databaseURL, dsn := newRestoredDatabaseForTest(t, "older", "newest")

	require.NoError(t, finalizeRestoredBackup(t.Context(), types.RecoveryManifest{Environment: map[string]string{
		"ARCANE_DATABASE_URL": databaseURL,
		"ARCANE_ENVIRONMENT":  "test",
	}}, types.RecoveryRestoreRequest{BackupID: "missing-discovery-id"}, localCopies(), func(context.Context) error { return errKeyNotInEnvFile }))

	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	var newest system.SystemBackupRun
	require.NoError(t, db.First(&newest, "id = ?", "newest").Error)
	require.Equal(t, system.SystemBackupStatusSucceeded, newest.Status)
	var entry activity.Activity
	require.NoError(t, db.First(&entry, "id = ?", "activity-1").Error)
	require.Equal(t, types.ActivityStatusSuccess, entry.Status)
}

func TestRunStagesInternalRejectsStagesWithoutDestination(t *testing.T) {
	_, err := runStages(t.Context(), []types.RecoveryRestoreStage{{SourcePath: "/data"}}, nil)
	require.ErrorContains(t, err, "restore stage for /data has no destination")
}

func countingArcane(restarts *int) arcaneContainer {
	return arcaneContainer{
		stop: func(context.Context) error { return nil },
		start: func(context.Context) error {
			*restarts++
			return nil
		},
	}
}

func stagedRestoreRequest(data string) types.RecoveryRestoreRequest {
	stage := func(snapshotID string) types.RecoveryRestoreStage {
		return types.RecoveryRestoreStage{
			Swap: &types.RecoveryRestoreSwap{Directory: data, ID: snapshotID, Preserve: []string{"projects"}},
			Target: types.RecoveryRestoreTarget{
				Path:   "/restore/" + backup.SwapStagingPrefix + snapshotID,
				Mounts: []mobyMount.Mount{{Type: mobyMount.TypeVolume, Source: "arcane-data", Target: "/restore"}},
			},
			SnapshotID: snapshotID,
			SourcePath: "/data",
			Globs:      []string{"!/projects", "!/projects/**"},
			Repository: types.RecoveryRestoreRepository{Environment: nil, Mounts: nil},
		}
	}
	return types.RecoveryRestoreRequest{
		Stages:         []types.RecoveryRestoreStage{stage("restore")},
		RollbackStages: []types.RecoveryRestoreStage{stage("safety")},
		SafetyBackup:   &types.RecoverySafetyBackup{ID: "safety"},
	}
}

func TestRestoreDataInternalSkipsRollbackWhenTheSwapChangesNothing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission bits are ignored when running as root")
	}
	data := t.TempDir()
	t.Cleanup(func() { require.NoError(t, os.Chmod(data, 0o700)) })
	require.NoError(t, os.WriteFile(filepath.Join(data, "arcane.db"), []byte("live"), 0o600))
	var restored []string
	restarts := 0
	err := restoreData(t.Context(), stagedRestoreRequest(data), func(_ context.Context, stage types.RecoveryRestoreStage) error {
		restored = append(restored, stage.SnapshotID)
		staging := filepath.Join(data, backup.SwapStagingPrefix+stage.SnapshotID)
		require.NoError(t, os.MkdirAll(staging, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(staging, "arcane.db"), []byte("restored"), 0o600))
		return os.Chmod(data, 0o500)
	}, countingArcane(&restarts), nil)

	require.ErrorIs(t, err, backup.ErrSwapNotApplied)
	require.ErrorContains(t, err, "nothing was restored")
	require.Equal(t, []string{"restore"}, restored)
	require.Equal(t, 1, restarts)
	entries, err := os.ReadDir(data)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	content, err := os.ReadFile(filepath.Join(data, "arcane.db"))
	require.NoError(t, err)
	require.Equal(t, "live", string(content))
}

func TestRestoreDataInternalSwapsStagedRestoreAroundProjects(t *testing.T) {
	data := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(data, "projects", "demo"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(data, "projects", "demo", "compose.yaml"), []byte("services: {}"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(data, "arcane.db"), []byte("live"), 0o600))
	restarts := 0
	err := restoreData(t.Context(), stagedRestoreRequest(data), func(_ context.Context, stage types.RecoveryRestoreStage) error {
		staging := filepath.Join(data, backup.SwapStagingPrefix+stage.SnapshotID)
		require.NoError(t, os.MkdirAll(staging, 0o700))
		return os.WriteFile(filepath.Join(staging, "arcane.db"), []byte("restored"), 0o600)
	}, countingArcane(&restarts), nil)

	require.NoError(t, err)
	require.Zero(t, restarts)
	content, err := os.ReadFile(filepath.Join(data, "arcane.db"))
	require.NoError(t, err)
	require.Equal(t, "restored", string(content))
	content, err = os.ReadFile(filepath.Join(data, "projects", "demo", "compose.yaml"))
	require.NoError(t, err)
	require.Equal(t, "services: {}", string(content))
	entries, err := os.ReadDir(data)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}
