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
)

func (Space) TableName() string {
	return "hosting_spaces"
}

func (Membership) TableName() string {
	return "hosting_space_projects"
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
