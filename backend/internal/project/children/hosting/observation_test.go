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

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/config"
	"getarcane.dev/arcane/v3/internal/database"
	dockerInternal "getarcane.dev/arcane/v3/internal/docker"
	"getarcane.dev/arcane/v3/internal/settings"
	"getarcane.dev/types/v3"
)

func TestHostingAdmissionRejectsUnlimitedContainerResources(t *testing.T) {
	const memoryTotal = 16 * 1024 * bytesPerMiB
	containerID := strings.Repeat("a", 64)
	engine := mobySystem.Info{
		ID: "hosting-admission-fixture", OSType: "linux", NCPU: 8, MemTotal: memoryTotal,
		CPUCfsPeriod: true, CPUCfsQuota: true, MemoryLimit: true,
	}
	bounded := mobyContainer.Resources{NanoCPUs: 500_000_000, Memory: 256 * bytesPerMiB}
	tests := []struct {
		name, code, resource string
		limits               mobyContainer.Resources
	}{
		{name: "zero CPU", code: "container_cpu_unbounded", resource: "cpu", limits: mobyContainer.Resources{Memory: bounded.Memory}},
		{name: "negative CPU", code: "container_cpu_unbounded", resource: "cpu", limits: mobyContainer.Resources{NanoCPUs: -1, Memory: bounded.Memory}},
		{name: "all CPU cores", code: "container_cpu_unbounded", resource: "cpu", limits: mobyContainer.Resources{NanoCPUs: 8 * nanoCPUsPerCPU, Memory: bounded.Memory}},
		{name: "CPU above host", code: "container_cpu_unbounded", resource: "cpu", limits: mobyContainer.Resources{NanoCPUs: 8*nanoCPUsPerCPU + 1, Memory: bounded.Memory}},
		{name: "quota-only CPU", code: "container_cpu_limit_unsupported", resource: "cpu", limits: mobyContainer.Resources{CPUQuota: 50000, CPUPeriod: 100000, Memory: bounded.Memory}},
		{name: "period-only CPU", code: "container_cpu_limit_unsupported", resource: "cpu", limits: mobyContainer.Resources{CPUPeriod: 100000, Memory: bounded.Memory}},
		{name: "zero memory", code: "container_memory_unbounded", resource: "memory", limits: mobyContainer.Resources{NanoCPUs: bounded.NanoCPUs}},
		{name: "negative memory", code: "container_memory_unbounded", resource: "memory", limits: mobyContainer.Resources{NanoCPUs: bounded.NanoCPUs, Memory: -1}},
		{name: "all host memory", code: "container_memory_unbounded", resource: "memory", limits: mobyContainer.Resources{NanoCPUs: bounded.NanoCPUs, Memory: memoryTotal}},
		{name: "memory above host", code: "container_memory_unbounded", resource: "memory", limits: mobyContainer.Resources{NanoCPUs: bounded.NanoCPUs, Memory: memoryTotal + 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var restored atomic.Bool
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
					if all := r.URL.Query().Get("all"); all != "1" && all != "true" {
						http.Error(w, "stopped containers must be included", http.StatusBadRequest)
						return
					}
					response = []mobyContainer.Summary{{ID: containerID, State: "exited"}}
				case "/containers/" + containerID + "/json":
					limits := test.limits
					if restored.Load() {
						limits = bounded
					}
					response = mobyContainer.InspectResponse{
						ID: containerID, HostConfig: &mobyContainer.HostConfig{Resources: limits},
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
			db := &database.DB{DB: gdb}
			settingsService, err := settings.NewSettingsService(settings.SettingsServiceParams{
				Ctx: t.Context(), DB: db, Config: &config.Config{}, Env: settings.Env{},
			})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, settingsService.Stop(context.WithoutCancel(t.Context()))) })
			dockerService := dockerInternal.NewDockerClientService(t.Context(), db, settingsService, dockerInternal.ClientServiceOptions{}).WithClient(client)
			spaces := NewSpaces(db, dockerService)
			policy := Capacity{
				BaseModel: database.BaseModel{ID: hostingCapacityID}, Revision: 1, Configured: true,
				EngineFingerprint: kit.SHA256Hex(engine.ID), CPUCapacityNano: 8 * nanoCPUsPerCPU, MemoryCapacityBytes: memoryTotal,
				HostCPUReserveNano: nanoCPUsPerCPU, HostMemoryReserveBytes: 512 * bytesPerMiB,
				ExternalCPUReserveNano: nanoCPUsPerCPU, ExternalMemoryReserveBytes: 512 * bytesPerMiB,
			}
			require.NoError(t, gdb.Create(&policy).Error)
			space, err := spaces.Create(t.Context(), types.CreateHostingSpace{Name: "admission-fixture", Usage: "test"}, "fixture-owner")
			require.NoError(t, err)
			snapshot := func() map[string][]map[string]any {
				result := make(map[string][]map[string]any)
				for _, table := range []string{"hosting_capacity", "hosting_reservations", "hosting_spaces", "hosting_space_projects", "hosting_applications"} {
					var rows []map[string]any
					require.NoError(t, gdb.Table(table).Order("1").Find(&rows).Error)
					result[table] = rows
				}
				return result
			}
			before := snapshot()
			capacity, err := spaces.GetCapacity(t.Context())
			require.NoError(t, err)
			require.False(t, capacity.AdmissionReady)
			require.Nil(t, capacity.Observation)
			require.Equal(t, int64(1), capacity.Revision)
			reason := capacity.Reasons[len(capacity.Reasons)-1]
			require.Equal(t, test.code, reason.Code)
			require.Equal(t, test.resource, reason.Resource)
			require.Contains(t, reason.Message, containerID)
			_, err = spaces.ConfigureCapacity(t.Context(), types.ConfigureHostingCapacity{
				Revision: 1, CPUCapacity: 8, MemoryCapacityMiB: 16 * 1024,
				HostCPUReserve: 1, HostMemoryReserveMiB: 512,
				ExternalCPUReserve: new(float64(1)), ExternalMemoryReserveMiB: new(int64(512)),
			})
			require.ErrorIs(t, err, common.ErrConflict)
			var limitErr *inventoryLimitError
			require.ErrorAs(t, err, &limitErr)
			require.Equal(t, test.code, limitErr.reason.Code)
			request := types.ReserveHostingSpace{Revision: space.Revision, PolicyRevision: 1, CPUBudget: 0.25, MemoryBudgetMiB: 64}
			_, err = spaces.Reserve(t.Context(), space.ID, request)
			require.ErrorIs(t, err, common.ErrConflict)
			require.ErrorAs(t, err, &limitErr)
			require.Equal(t, before, snapshot(), "rejected admission must preserve every ledger row")
			require.Zero(t, mutations.Load())
			restored.Store(true)
			capacity, err = spaces.GetCapacity(t.Context())
			require.NoError(t, err)
			require.True(t, capacity.AdmissionReady)
			require.NotNil(t, capacity.Observation)
			require.Equal(t, bounded.NanoCPUs, capacity.Observation.ExternalCPUNano)
			require.Equal(t, bounded.Memory, capacity.Observation.ExternalMemoryBytes)
			require.Equal(t, int64(1), capacity.Observation.ContainerCount)
			reservation, err := spaces.Reserve(t.Context(), space.ID, request)
			require.NoError(t, err)
			require.NotNil(t, reservation.Reservation)
			require.Equal(t, int64(250_000_000), reservation.Reservation.CPUNano)
			require.Equal(t, int64(64*bytesPerMiB), reservation.Reservation.MemoryBytes)
			require.Zero(t, mutations.Load())
		})
	}
}
