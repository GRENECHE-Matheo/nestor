package hosting

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/libtnb/sqlite"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobySystem "github.com/moby/moby/api/types/system"
	mobyClient "github.com/moby/moby/client"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	kit "kit.getarcane.app"

	"getarcane.dev/arcane/v3/internal/config"
	"getarcane.dev/arcane/v3/internal/database"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/settings"
	"getarcane.dev/types/v3"
)

func TestHostingAdmissionCountsUnlimitedContainersFromTheirUse(t *testing.T) {
	const memoryTotal = 16 * 1024 * bytesPerMiB
	limitedID, runningID, stoppedID := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	engine := mobySystem.Info{
		ID: "hosting-admission-fixture", OSType: "linux", NCPU: 8, MemTotal: memoryTotal,
		CPUCfsPeriod: true, CPUCfsQuota: true, MemoryLimit: true,
	}
	limited := mobyContainer.Resources{NanoCPUs: 500_000_000, Memory: 256 * bytesPerMiB}
	// Nestor's "No limit" sets the engine totals: it counts like no limit at all.
	noLimit := mobyContainer.Resources{NanoCPUs: 8 * nanoCPUsPerCPU, Memory: memoryTotal}
	var mutations atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			mutations.Add(1)
			http.Error(w, "unexpected mutation", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var response any
		switch strings.TrimPrefix(r.URL.Path, "/v1.41") {
		case "/info":
			response = engine
		case "/containers/json":
			response = []mobyContainer.Summary{{ID: limitedID, State: "running"}, {ID: runningID, State: "running"}, {ID: stoppedID, State: "exited"}}
		case "/containers/" + limitedID + "/json":
			response = mobyContainer.InspectResponse{ID: limitedID, State: &mobyContainer.State{Running: true}, HostConfig: &mobyContainer.HostConfig{Resources: limited}}
		case "/containers/" + runningID + "/json":
			response = mobyContainer.InspectResponse{ID: runningID, State: &mobyContainer.State{Running: true}, HostConfig: &mobyContainer.HostConfig{Resources: noLimit}}
		case "/containers/" + stoppedID + "/json":
			response = mobyContainer.InspectResponse{ID: stoppedID, State: &mobyContainer.State{}, HostConfig: &mobyContainer.HostConfig{}}
		case "/containers/" + runningID + "/stats":
			// 2 % of the 8 CPUs, and 300 MiB in use once the inactive page cache is left out.
			response = mobyContainer.StatsResponse{
				CPUStats:    mobyContainer.CPUStats{CPUUsage: mobyContainer.CPUUsage{TotalUsage: 2_000_000_000}, SystemUsage: 100_000_000_000},
				PreCPUStats: mobyContainer.CPUStats{CPUUsage: mobyContainer.CPUUsage{TotalUsage: 1_000_000_000}, SystemUsage: 50_000_000_000},
				MemoryStats: mobyContainer.MemoryStats{Usage: 400 * bytesPerMiB, Stats: map[string]uint64{"inactive_file": 100 * bytesPerMiB}},
			}
		default:
			http.NotFound(w, r)
			return
		}
		if err := json.MarshalWrite(w, response); err != nil {
			t.Errorf("encode Docker fixture: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	client, err := mobyClient.New(
		mobyClient.WithHost("tcp://"+strings.TrimPrefix(server.URL, "http://")),
		mobyClient.WithAPIVersion("1.41"), mobyClient.WithHTTPClient(server.Client()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := gdb.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, gdb.AutoMigrate(&settings.SettingVariable{}, &Capacity{}, &Reservation{}, &Space{}, &Membership{}, &Application{}))
	require.NoError(t, gdb.Exec(`CREATE TABLE projects (id TEXT PRIMARY KEY, name TEXT NOT NULL, compose_project_name TEXT)`).Error)
	db := &database.DB{DB: gdb}
	settingsService, err := settings.NewSettingsService(settings.SettingsServiceParams{
		Ctx: t.Context(), DB: db, Config: &config.Config{}, Env: settings.Env{},
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, settingsService.Stop(context.WithoutCancel(t.Context()))) })
	dockerService := dockerInternal.NewDockerClientService(t.Context(), db, settingsService, dockerInternal.ClientServiceOptions{}).WithClient(client)
	spaces := NewSpaces(db, dockerService)
	// The running container uses 0.16 CPU and 300 MiB: it counts as 0.32 CPU and 300 × 5/4 + 32 = 407 MiB.
	const estimatedCPU, estimatedMemory = int64(320_000_000), int64(407 * bytesPerMiB)
	policy := Capacity{
		BaseModel: database.BaseModel{ID: hostingCapacityID}, Revision: 1, Configured: true,
		EngineFingerprint: kit.SHA256Hex(engine.ID), CPUCapacityNano: 8 * nanoCPUsPerCPU, MemoryCapacityBytes: memoryTotal,
		HostCPUReserveNano: nanoCPUsPerCPU, HostMemoryReserveBytes: 512 * bytesPerMiB,
		ExternalCPUReserveNano: nanoCPUsPerCPU, ExternalMemoryReserveBytes: 512 * bytesPerMiB,
	}
	require.NoError(t, gdb.Create(&policy).Error)

	capacity, err := spaces.GetCapacity(t.Context())
	require.NoError(t, err)
	require.NotNil(t, capacity.Observation)
	require.Equal(t, limited.NanoCPUs+estimatedCPU, capacity.Observation.ExternalCPUNano)
	require.Equal(t, limited.Memory+estimatedMemory, capacity.Observation.ExternalMemoryBytes)
	require.Equal(t, estimatedCPU, capacity.Observation.EstimatedCPUNano)
	require.Equal(t, estimatedMemory, capacity.Observation.EstimatedMemoryBytes)
	require.Equal(t, int64(3), capacity.Observation.ContainerCount)
	require.Equal(t, int64(1), capacity.Observation.MeasuredCount)
	require.Equal(t, int64(1), capacity.Observation.UncountedCount)
	codes := make([]string, 0, len(capacity.Reasons))
	for _, reason := range capacity.Reasons {
		codes = append(codes, reason.Code)
	}
	require.Contains(t, codes, "external_estimated")
	require.Contains(t, codes, "external_uncounted")
	// 512 MiB set aside for existing containers no longer covers 256 MiB of limits and 407 MiB of estimated use.
	require.False(t, capacity.AdmissionReady)
	require.Contains(t, codes, "external_reserve_insufficient")

	updated, err := spaces.ConfigureCapacity(t.Context(), types.ConfigureHostingCapacity{
		Revision: 1, CPUCapacity: 8, MemoryCapacityMiB: 16 * 1024,
		HostCPUReserve: 1, HostMemoryReserveMiB: 512,
		ExternalCPUReserve: new(float64(1)), ExternalMemoryReserveMiB: new(int64(1024)),
	})
	require.NoError(t, err)
	require.True(t, updated.AdmissionReady)
	space, err := spaces.Create(t.Context(), types.CreateHostingSpace{Name: "admission-fixture", Usage: "test"}, "fixture-owner")
	require.NoError(t, err)
	reservation, err := spaces.Reserve(t.Context(), space.ID, types.ReserveHostingSpace{
		Revision: space.Revision, PolicyRevision: updated.Revision, CPUBudget: 0.25, MemoryBudgetMiB: 64,
	})
	require.NoError(t, err)
	require.NotNil(t, reservation.Reservation)
	require.Equal(t, int64(250_000_000), reservation.Reservation.CPUNano)
	require.Zero(t, mutations.Load(), "observing the engine must not change any container")
}
