package types

import "time"

type (
	HostingSpace struct {
		CreatedAt        time.Time  `json:"createdAt"`
		UpdatedAt        *time.Time `json:"updatedAt,omitempty"`
		ArchivedAt       *time.Time `json:"archivedAt,omitempty"`
		ID               string     `json:"id"`
		Name             string     `json:"name"`
		Description      string     `json:"description"`
		Usage            string     `json:"usage" enum:"development,test,production"`
		OwnerID          string     `json:"ownerId" doc:"Actor authenticated on this destination at creation; metadata only, without an ownership permission grant"`
		Revision         int64      `json:"revision" doc:"Revision for mutations through the space API"`
		CPUBudget        float64    `json:"cpuBudget" doc:"Requested CPU budget; zero means unspecified, without admission or enforcement"`
		MemoryBudgetMiB  int64      `json:"memoryBudgetMiB" doc:"Requested memory budget in MiB; zero means unspecified"`
		StorageBudgetMiB int64      `json:"storageBudgetMiB" doc:"Requested storage budget in MiB; zero means unspecified"`
		ProjectCount     int64      `json:"projectCount"`
		BudgetsEnforced  bool       `json:"budgetsEnforced" doc:"False until a later resource admission and enforcement implementation"`
	}

	HostingSpaceProject struct {
		AttachedAt time.Time `json:"attachedAt"`
		ID         string    `json:"id"`
		Name       string    `json:"name"`
	}

	CreateHostingSpace struct {
		Name             string  `json:"name" minLength:"1" maxLength:"63" pattern:"^[a-z0-9][a-z0-9_-]*$"`
		Description      string  `json:"description,omitempty" maxLength:"2000"`
		Usage            string  `json:"usage,omitempty" enum:"development,test,production" default:"development"`
		CPUBudget        float64 `json:"cpuBudget,omitempty" minimum:"0" maximum:"9223372036"`
		MemoryBudgetMiB  int64   `json:"memoryBudgetMiB,omitempty" minimum:"0" maximum:"8796093022207"`
		StorageBudgetMiB int64   `json:"storageBudgetMiB,omitempty" minimum:"0" maximum:"8796093022207"`
	}

	UpdateHostingSpace struct {
		Name             *string  `json:"name,omitzero" minLength:"1" maxLength:"63" pattern:"^[a-z0-9][a-z0-9_-]*$"`
		Description      *string  `json:"description,omitzero" maxLength:"2000"`
		Usage            *string  `json:"usage,omitzero" enum:"development,test,production"`
		CPUBudget        *float64 `json:"cpuBudget,omitzero" minimum:"0" maximum:"9223372036"`
		MemoryBudgetMiB  *int64   `json:"memoryBudgetMiB,omitzero" minimum:"0" maximum:"8796093022207"`
		StorageBudgetMiB *int64   `json:"storageBudgetMiB,omitzero" minimum:"0" maximum:"8796093022207"`
		Revision         int64    `json:"revision" minimum:"1"`
	}

	HostingSpaceRevision struct {
		Revision int64 `json:"revision" minimum:"1"`
	}
)
