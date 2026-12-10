package types

import "time"

type (
	HostingCapabilities struct {
		ObservedAt            time.Time                 `json:"observedAt" doc:"Time the selected engine was observed; this response is not a reservation"`
		Source                string                    `json:"source" enum:"docker-info"`
		Engine                string                    `json:"engine" enum:"docker-compatible" doc:"A Docker-compatible info endpoint answered; the product is not inferred"`
		ServerVersion         *string                   `json:"serverVersion"`
		OSType                *string                   `json:"osType"`
		Architecture          *string                   `json:"architecture"`
		CPUCount              *int64                    `json:"cpuCount" minimum:"1" doc:"Logical CPUs reported by the selected engine; not allocatable or reserved capacity"`
		MemoryTotalBytes      *int64                    `json:"memoryTotalBytes" minimum:"1" doc:"Total memory reported by the selected engine in bytes; not free or allocatable memory"`
		CgroupVersion         *string                   `json:"cgroupVersion"`
		CgroupDriver          *string                   `json:"cgroupDriver"`
		Rootless              string                    `json:"rootless" enum:"reported,unknown" doc:"Reported only when the engine explicitly announces rootless mode; unknown does not mean rootful"`
		CPULimit              string                    `json:"cpuLimit" enum:"reported,unknown" doc:"Linux CPU period and quota support announced by the engine; not verified under load"`
		MemoryLimit           string                    `json:"memoryLimit" enum:"reported,unknown" doc:"Memory limit support announced by the engine; false or absent flags remain unknown"`
		SwapLimit             string                    `json:"swapLimit" enum:"reported,unknown" doc:"Swap limit support announced by the engine; false or absent flags remain unknown"`
		StorageDriver         *string                   `json:"storageDriver"`
		StorageTotalBytes     *int64                    `json:"storageTotalBytes" minimum:"0" doc:"Unknown until a provider measures persistent storage on the selected host"`
		StorageAvailableBytes *int64                    `json:"storageAvailableBytes" minimum:"0" doc:"Unknown; the Nestor process filesystem is not a measurement of the selected engine host"`
		StorageQuota          string                    `json:"storageQuota" enum:"unconfigured" doc:"A storage driver name does not prove a persistent volume quota"`
		Reasons               []HostingCapabilityReason `json:"reasons"`
		AdmissionReady        bool                      `json:"admissionReady" doc:"False until resource admission and host reserves are implemented"`
		BudgetsEnforced       bool                      `json:"budgetsEnforced" doc:"False; this diagnostic does not apply or verify any limits"`
	}

	HostingCapabilityReason struct {
		Code     string `json:"code"`
		Resource string `json:"resource"`
		Message  string `json:"message"`
	}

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
