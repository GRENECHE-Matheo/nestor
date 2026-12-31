package hosting

import (
	"time"

	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/types/v3"
)

type (
	Space struct {
		database.BaseModel
		ArchivedAt *time.Time `gorm:"column:archived_at"`
		// When the apps of a temporary space stop, when to say so beforehand, and when they were stopped.
		TrialEndsAt      *time.Time `gorm:"column:trial_ends_at"`
		TrialWarnAt      *time.Time `gorm:"column:trial_warn_at"`
		TrialEndedAt     *time.Time `gorm:"column:trial_ended_at"`
		Name             string     `gorm:"column:name"`
		Description      string     `gorm:"column:description"`
		Usage            string     `gorm:"column:usage"`
		OwnerID          string     `gorm:"column:owner_id"`
		Revision         int64      `gorm:"column:revision"`
		CPUBudget        float64    `gorm:"column:cpu_budget"`
		MemoryBudgetMiB  int64      `gorm:"column:memory_budget_mib"`
		StorageBudgetMiB int64      `gorm:"column:storage_budget_mib"`
		ProjectCount     int64      `gorm:"column:project_count;->;-:migration"`
	}

	Membership struct {
		// The limits each of its Compose services had before the app got a part, to come back when it leaves.
		PreviousLimits map[string]ServiceLimits `gorm:"column:previous_limits;type:text;not null;serializer:json"`
		AttachedAt     time.Time                `gorm:"column:attached_at"`
		ProjectID      string                   `gorm:"column:project_id;primaryKey"`
		SpaceID        string                   `gorm:"column:space_id"`
		// The app this one is a copy of, made to try something.
		CopyOf string `gorm:"column:copy_of"`
		// The app's part of its space's share; zero before it gets one.
		CPUNano     int64 `gorm:"column:cpu_nano"`
		MemoryBytes int64 `gorm:"column:memory_bytes"`
		// How much of the share the app gets, compared with the other apps' weights.
		Weight int64 `gorm:"column:weight"`
	}

	// ServiceLimits are the limits of a Compose service; zero means no limit.
	ServiceLimits struct {
		CPUNano     int64 `json:"cpuNano"`
		MemoryBytes int64 `json:"memoryBytes"`
	}

	Capacity struct {
		database.BaseModel
		EngineFingerprint          string `gorm:"column:engine_fingerprint"`
		Revision                   int64  `gorm:"column:revision"`
		CPUCapacityNano            int64  `gorm:"column:cpu_capacity_nano"`
		MemoryCapacityBytes        int64  `gorm:"column:memory_capacity_bytes"`
		HostCPUReserveNano         int64  `gorm:"column:host_cpu_reserve_nano"`
		HostMemoryReserveBytes     int64  `gorm:"column:host_memory_reserve_bytes"`
		ExternalCPUReserveNano     int64  `gorm:"column:external_cpu_reserve_nano"`
		ExternalMemoryReserveBytes int64  `gorm:"column:external_memory_reserve_bytes"`
		ReservedCPUNano            int64  `gorm:"column:reserved_cpu_nano"`
		ReservedMemoryBytes        int64  `gorm:"column:reserved_memory_bytes"`
		Configured                 bool   `gorm:"column:configured"`
	}

	Reservation struct {
		database.BaseModel
		SpaceID           string `gorm:"column:space_id;uniqueIndex"`
		EngineFingerprint string `gorm:"column:engine_fingerprint"`
		CPUNano           int64  `gorm:"column:cpu_nano"`
		MemoryBytes       int64  `gorm:"column:memory_bytes"`
		PolicyRevision    int64  `gorm:"column:policy_revision"`
	}

	// UsageRecord is what an app, or the whole server when it has no project ID, used on average over a quarter of an hour.
	UsageRecord struct {
		ProjectID string `gorm:"column:project_id;primaryKey"`
		// Start of the quarter, in Unix seconds.
		At          int64 `gorm:"column:at;primaryKey;autoIncrement:false"`
		Samples     int64 `gorm:"column:samples"`
		CPUNano     int64 `gorm:"column:cpu_nano"`
		MemoryBytes int64 `gorm:"column:memory_bytes"`
	}

	Application struct {
		database.BaseModel
		CancelledAt            *time.Time `gorm:"column:cancelled_at"`
		SpaceID                string     `gorm:"column:space_id"`
		ProjectID              string     `gorm:"column:project_id"`
		ReservationID          string     `gorm:"column:reservation_id"`
		ProjectName            string     `gorm:"column:project_name"`
		ComposeProject         string     `gorm:"column:compose_project"`
		ComposeFile            string     `gorm:"column:compose_file"`
		ServiceName            string     `gorm:"column:service_name"`
		ContainerID            string     `gorm:"column:container_id"`
		ContainerFingerprint   string     `gorm:"column:container_fingerprint"`
		EngineFingerprint      string     `gorm:"column:engine_fingerprint"`
		SourceSHA256           string     `gorm:"column:source_sha256"`
		ProposedSourceSHA256   string     `gorm:"column:proposed_source_sha256"`
		State                  string     `gorm:"column:state"`
		Revision               int64      `gorm:"column:revision"`
		RequestedSpaceRevision int64      `gorm:"column:requested_space_revision"`
		SpaceRevision          int64      `gorm:"column:space_revision"`
		PolicyRevision         int64      `gorm:"column:policy_revision"`
		CPUNano                int64      `gorm:"column:cpu_nano"`
		MemoryBytes            int64      `gorm:"column:memory_bytes"`
		MemorySwapBytes        int64      `gorm:"column:memory_swap_bytes"`
	}
)

func (Space) TableName() string {
	return "hosting_spaces"
}

func (Membership) TableName() string {
	return "hosting_space_projects"
}

func (Capacity) TableName() string {
	return "hosting_capacity"
}

func (Reservation) TableName() string {
	return "hosting_reservations"
}

func (Application) TableName() string {
	return "hosting_applications"
}

func (UsageRecord) TableName() string {
	return "hosting_usage"
}

func (a Application) DTO() types.HostingApplication {
	return types.HostingApplication{ //exhaustruct:enforce
		CreatedAt: a.CreatedAt, CancelledAt: a.CancelledAt, ID: a.ID, SpaceID: a.SpaceID,
		ProjectID: a.ProjectID, ProjectName: a.ProjectName, ComposeProject: a.ComposeProject,
		ComposeFile: a.ComposeFile, ServiceName: a.ServiceName, ContainerID: a.ContainerID,
		ContainerFingerprint: a.ContainerFingerprint, EngineFingerprint: a.EngineFingerprint,
		SourceSHA256: a.SourceSHA256, ProposedSourceSHA256: a.ProposedSourceSHA256,
		State: a.State, Revision: a.Revision, RequestedSpaceRevision: a.RequestedSpaceRevision,
		SpaceRevision: a.SpaceRevision, PolicyRevision: a.PolicyRevision,
		CPUNano: a.CPUNano, MemoryBytes: a.MemoryBytes, MemorySwapBytes: a.MemorySwapBytes,
		BudgetsEnforced: false, RuntimeChanged: false, ComposeChanged: false,
	}
}

func (s Space) DTO() types.HostingSpace {
	return types.HostingSpace{ //exhaustruct:enforce
		ID:               s.ID,
		Name:             s.Name,
		Description:      s.Description,
		Usage:            s.Usage,
		OwnerID:          s.OwnerID,
		Revision:         s.Revision,
		CreatedAt:        s.CreatedAt,
		UpdatedAt:        s.UpdatedAt,
		ArchivedAt:       s.ArchivedAt,
		CPUBudget:        s.CPUBudget,
		MemoryBudgetMiB:  s.MemoryBudgetMiB,
		StorageBudgetMiB: s.StorageBudgetMiB,
		ProjectCount:     s.ProjectCount,
		BudgetsEnforced:  false,
	}
}
