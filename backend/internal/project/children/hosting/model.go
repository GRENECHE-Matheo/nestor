package hosting

import (
	"time"

	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/types/v3"
)

type (
	Space struct {
		database.BaseModel
		ArchivedAt       *time.Time `gorm:"column:archived_at"`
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
		AttachedAt time.Time `gorm:"column:attached_at"`
		ProjectID  string    `gorm:"column:project_id;primaryKey"`
		SpaceID    string    `gorm:"column:space_id"`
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
