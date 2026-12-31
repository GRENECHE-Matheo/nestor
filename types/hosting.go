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
		AdmissionReady        bool                      `json:"admissionReady" doc:"False here: this diagnostic does not evaluate the separate hosting capacity policy"`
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
		CPUBudget        float64    `json:"cpuBudget" doc:"Requested CPU budget; zero means unspecified; inspect the separate reservation for admitted capacity"`
		MemoryBudgetMiB  int64      `json:"memoryBudgetMiB" doc:"Requested memory budget in MiB; zero means unspecified"`
		StorageBudgetMiB int64      `json:"storageBudgetMiB" doc:"Requested storage budget in MiB; zero means unspecified"`
		ProjectCount     int64      `json:"projectCount"`
		BudgetsEnforced  bool       `json:"budgetsEnforced" doc:"False until runtime resource limits are applied and verified"`
	}

	HostingSpaceProject struct {
		AttachedAt time.Time `json:"attachedAt"`
		ID         string    `json:"id"`
		Name       string    `json:"name"`
	}

	CreateHostingSpace struct {
		Name             string  `json:"name" minLength:"1" maxLength:"63"`
		Description      string  `json:"description,omitempty" maxLength:"2000"`
		Usage            string  `json:"usage,omitempty" enum:"development,test,production" default:"development"`
		CPUBudget        float64 `json:"cpuBudget,omitempty" minimum:"0" maximum:"9223372036"`
		MemoryBudgetMiB  int64   `json:"memoryBudgetMiB,omitempty" minimum:"0" maximum:"8796093022207"`
		StorageBudgetMiB int64   `json:"storageBudgetMiB,omitempty" minimum:"0" maximum:"8796093022207"`
	}

	UpdateHostingSpace struct {
		Name             *string  `json:"name,omitzero" minLength:"1" maxLength:"63"`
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

	HostingCapacity struct {
		UpdatedAt                  *time.Time                  `json:"updatedAt"`
		Observation                *HostingCapacityObservation `json:"observation" doc:"Point-in-time engine evidence, or null when it cannot be established"`
		EngineFingerprint          string                      `json:"engineFingerprint" doc:"Opaque identity of the engine bound to this policy"`
		Reasons                    []HostingCapabilityReason   `json:"reasons"`
		Revision                   int64                       `json:"revision" minimum:"1" doc:"Policy revision; reservations do not advance it"`
		CPUCapacityNano            int64                       `json:"cpuCapacityNano" minimum:"0" doc:"Configured CPU envelope in billionths of one CPU"`
		MemoryCapacityBytes        int64                       `json:"memoryCapacityBytes" minimum:"0"`
		HostCPUReserveNano         int64                       `json:"hostCpuReserveNano" minimum:"0"`
		HostMemoryReserveBytes     int64                       `json:"hostMemoryReserveBytes" minimum:"0"`
		ExternalCPUReserveNano     int64                       `json:"externalCpuReserveNano" minimum:"0"`
		ExternalMemoryReserveBytes int64                       `json:"externalMemoryReserveBytes" minimum:"0"`
		ReservedCPUNano            int64                       `json:"reservedCpuNano" minimum:"0"`
		ReservedMemoryBytes        int64                       `json:"reservedMemoryBytes" minimum:"0"`
		AvailableCPUNano           int64                       `json:"availableCpuNano" minimum:"0" doc:"Unreserved capacity within the configured policy, not measured free CPU"`
		AvailableMemoryBytes       int64                       `json:"availableMemoryBytes" minimum:"0" doc:"Unreserved capacity within the configured policy, not measured free memory"`
		Configured                 bool                        `json:"configured"`
		AdmissionReady             bool                        `json:"admissionReady" doc:"Whether this observation and policy permit ledger reservations; not a guarantee of runtime enforcement"`
		BudgetsEnforced            bool                        `json:"budgetsEnforced" doc:"False; reserving a budget does not apply container limits"`
	}

	HostingCapacityObservation struct {
		ObservedAt           time.Time `json:"observedAt"`
		EngineFingerprint    string    `json:"engineFingerprint"`
		CPUCount             int64     `json:"cpuCount" minimum:"1"`
		MemoryTotalBytes     int64     `json:"memoryTotalBytes" minimum:"1"`
		ExternalCPUNano      int64     `json:"externalCpuNano" minimum:"0" doc:"CPU limits of existing containers, stopped ones included, plus the estimate for running containers without a CPU limit"`
		ExternalMemoryBytes  int64     `json:"externalMemoryBytes" minimum:"0" doc:"Memory limits of existing containers, plus the estimate for running containers without a memory limit"`
		EstimatedCPUNano     int64     `json:"estimatedCpuNano" minimum:"0" doc:"Part of externalCpuNano estimated from measured use plus a margin, not enforced by Docker"`
		EstimatedMemoryBytes int64     `json:"estimatedMemoryBytes" minimum:"0" doc:"Part of externalMemoryBytes estimated from measured use plus a margin, not enforced by Docker"`
		ContainerCount       int64     `json:"containerCount" minimum:"0" maximum:"256"`
		MeasuredCount        int64     `json:"measuredCount" minimum:"0" doc:"Running containers without a limit, counted from their measured use"`
		UncountedCount       int64     `json:"uncountedCount" minimum:"0" doc:"Stopped containers without a limit, not counted until they run"`
	}

	ConfigureHostingCapacity struct {
		ExternalCPUReserve       *float64 `json:"externalCpuReserve" minimum:"0" maximum:"9223372036" doc:"Explicit allowance for existing containers; zero must be provided explicitly"`
		ExternalMemoryReserveMiB *int64   `json:"externalMemoryReserveMiB" minimum:"0" maximum:"8796093022207"`
		Revision                 int64    `json:"revision" minimum:"1"`
		CPUCapacity              float64  `json:"cpuCapacity" minimum:"0.01" maximum:"9223372036"`
		MemoryCapacityMiB        int64    `json:"memoryCapacityMiB" minimum:"6" maximum:"8796093022207"`
		HostCPUReserve           float64  `json:"hostCpuReserve" minimum:"0.01" maximum:"9223372036"`
		HostMemoryReserveMiB     int64    `json:"hostMemoryReserveMiB" minimum:"6" maximum:"8796093022207"`
	}

	HostingReservation struct {
		CreatedAt         time.Time  `json:"createdAt"`
		UpdatedAt         *time.Time `json:"updatedAt"`
		EngineFingerprint string     `json:"engineFingerprint"`
		CPUNano           int64      `json:"cpuNano" minimum:"1"`
		MemoryBytes       int64      `json:"memoryBytes" minimum:"1"`
		PolicyRevision    int64      `json:"policyRevision" minimum:"1" doc:"Policy revision under which this reservation was created or resized"`
	}

	HostingSpaceReservation struct {
		Reservation     *HostingReservation `json:"reservation"`
		SpaceID         string              `json:"spaceId"`
		SpaceRevision   int64               `json:"spaceRevision" minimum:"1"`
		BudgetsEnforced bool                `json:"budgetsEnforced" doc:"False; the reservation only occupies capacity in the ledger"`
	}

	ReserveHostingSpace struct {
		Revision        int64   `json:"revision" minimum:"1"`
		PolicyRevision  int64   `json:"policyRevision" minimum:"1"`
		CPUBudget       float64 `json:"cpuBudget" minimum:"0.01" maximum:"9223372036"`
		MemoryBudgetMiB int64   `json:"memoryBudgetMiB" minimum:"6" maximum:"8796093022207"`
	}

	PlanHostingApplication struct {
		ProjectID      string `json:"projectId" minLength:"1" maxLength:"128" doc:"Existing project on this destination"`
		Revision       int64  `json:"revision" minimum:"1" doc:"Current space revision"`
		PolicyRevision int64  `json:"policyRevision" minimum:"1" doc:"Current capacity policy revision"`
	}

	PrepareHostingApplication struct {
		OperationID    string `json:"operationId" minLength:"36" maxLength:"36" doc:"Client-selected canonical lowercase nonzero UUID; reuse it with the same request after an interrupted response"`
		ProjectID      string `json:"projectId" minLength:"1" maxLength:"128" doc:"Existing project on this destination"`
		Revision       int64  `json:"revision" minimum:"1" doc:"Current space revision before preparation"`
		PolicyRevision int64  `json:"policyRevision" minimum:"1" doc:"Current capacity policy revision"`
	}

	HostingApplicationRevision struct {
		Revision int64 `json:"revision" minimum:"1" doc:"Journal revision observed before cancellation; retry the same revision after an interrupted response"`
	}

	HostingApplication struct {
		CreatedAt              time.Time  `json:"createdAt"`
		CancelledAt            *time.Time `json:"cancelledAt"`
		ID                     string     `json:"id"`
		State                  string     `json:"state" enum:"prepared,cancelled" doc:"Durable preparation only; no runtime application is implemented"`
		SpaceID                string     `json:"spaceId"`
		ProjectID              string     `json:"projectId"`
		ProjectName            string     `json:"projectName"`
		ComposeProject         string     `json:"composeProject"`
		ServiceName            string     `json:"serviceName"`
		ComposeFile            string     `json:"composeFile" doc:"Absolute Compose path observed at preparation"`
		ContainerID            string     `json:"containerId"`
		ContainerFingerprint   string     `json:"containerFingerprint" doc:"Fingerprint of the observed container identity, image, generation and raw CPU/RAM/swap limits"`
		EngineFingerprint      string     `json:"engineFingerprint"`
		SourceSHA256           string     `json:"sourceSha256"`
		ProposedSourceSHA256   string     `json:"proposedSourceSha256"`
		Revision               int64      `json:"revision" minimum:"1" doc:"Journal revision, independent of the space revision"`
		RequestedSpaceRevision int64      `json:"requestedSpaceRevision" minimum:"1" doc:"Original request revision used to match idempotent retries"`
		SpaceRevision          int64      `json:"spaceRevision" minimum:"1" doc:"Space revision after the latest journal transition"`
		PolicyRevision         int64      `json:"policyRevision" minimum:"1"`
		CPUNano                int64      `json:"cpuNano" minimum:"1"`
		MemoryBytes            int64      `json:"memoryBytes" minimum:"1"`
		MemorySwapBytes        int64      `json:"memorySwapBytes" minimum:"1"`
		BudgetsEnforced        bool       `json:"budgetsEnforced" doc:"Always false; preparing an operation does not enforce limits"`
		RuntimeChanged         bool       `json:"runtimeChanged" doc:"Always false; preparation and cancellation do not change Docker"`
		ComposeChanged         bool       `json:"composeChanged" doc:"Always false; preparation and cancellation do not write project files"`
	}

	HostingApplicationCheck struct {
		CheckedAt       time.Time          `json:"checkedAt"`
		ExpiresAt       time.Time          `json:"expiresAt" doc:"End of the fresh observation, not an authorization to apply limits"`
		Application     HostingApplication `json:"application"`
		Matches         bool               `json:"matches" doc:"Whether the prepared references match this fresh observation; drift returns a conflict"`
		BudgetsEnforced bool               `json:"budgetsEnforced" doc:"Always false; checking references does not verify physical enforcement"`
		RuntimeChanged  bool               `json:"runtimeChanged"`
		ComposeChanged  bool               `json:"composeChanged"`
	}

	HostingApplicationPlan struct {
		PlannedAt            time.Time `json:"plannedAt"`
		ExpiresAt            time.Time `json:"expiresAt" doc:"End of this point-in-time observation; this is not an application token"`
		SpaceID              string    `json:"spaceId"`
		ProjectID            string    `json:"projectId"`
		ProjectName          string    `json:"projectName"`
		ComposeProject       string    `json:"composeProject"`
		ServiceName          string    `json:"serviceName"`
		ComposeFile          string    `json:"composeFile" doc:"Absolute path of the observed Compose source"`
		ContainerID          string    `json:"containerId" doc:"Full identity observed on the selected engine"`
		ContainerFingerprint string    `json:"containerFingerprint" doc:"Fingerprint of the container identity, image, generation and raw CPU/RAM/swap limits"`
		EngineFingerprint    string    `json:"engineFingerprint"`
		SourceSHA256         string    `json:"sourceSha256" doc:"SHA-256 of the current Compose bytes"`
		ProposedSourceSHA256 string    `json:"proposedSourceSha256" doc:"SHA-256 of composeContent, which has not been written"`
		ComposeContent       string    `json:"composeContent" doc:"Review-only proposal; no apply endpoint or runtime binding is created"`
		SpaceRevision        int64     `json:"spaceRevision" minimum:"1"`
		PolicyRevision       int64     `json:"policyRevision" minimum:"1"`
		CPUNano              int64     `json:"cpuNano" minimum:"1"`
		MemoryBytes          int64     `json:"memoryBytes" minimum:"1"`
		MemorySwapBytes      int64     `json:"memorySwapBytes" minimum:"1" doc:"Proposed total RAM plus swap, equal to RAM: no swap allowance"`
		BudgetsEnforced      bool      `json:"budgetsEnforced" doc:"Always false: this plan does not apply or verify physical limits"`
		RuntimeChanged       bool      `json:"runtimeChanged" doc:"Always false: no Docker mutation is performed"`
		ComposeChanged       bool      `json:"composeChanged" doc:"Always false: no project file is written"`
	}

	// HostingOverview is what the spaces screen shows: the server, what is set aside, each space and its apps.
	HostingOverview struct {
		ObservedAt           time.Time                 `json:"observedAt"`
		Spaces               []HostingOverviewSpace    `json:"spaces"`
		Apps                 []HostingOverviewApp      `json:"apps" doc:"Apps that are in no space, with whether they can join one"`
		Reasons              []HostingCapabilityReason `json:"reasons"`
		CPUCount             int64                     `json:"cpuCount"`
		MemoryTotalBytes     int64                     `json:"memoryTotalBytes"`
		SystemCPUNano        int64                     `json:"systemCpuNano" doc:"Kept for Nestor and the system"`
		SystemMemoryBytes    int64                     `json:"systemMemoryBytes"`
		OthersCPUNano        int64                     `json:"othersCpuNano" doc:"Apps in no space: their limits, or what they use now plus a margin"`
		OthersMemoryBytes    int64                     `json:"othersMemoryBytes"`
		EstimatedCPUNano     int64                     `json:"estimatedCpuNano" doc:"Part of othersCpuNano measured from use, not a limit"`
		EstimatedMemoryBytes int64                     `json:"estimatedMemoryBytes"`
		FreeCPUNano          int64                     `json:"freeCpuNano" doc:"What a space can still take"`
		FreeMemoryBytes      int64                     `json:"freeMemoryBytes"`
	}

	HostingOverviewSpace struct {
		ID          string                    `json:"id"`
		Name        string                    `json:"name"`
		Apps        []HostingOverviewSpaceApp `json:"apps"`
		Revision    int64                     `json:"revision"`
		CPUNano     int64                     `json:"cpuNano" doc:"The space's share; zero before one is set"`
		MemoryBytes int64                     `json:"memoryBytes"`
	}

	HostingOverviewSpaceApp struct {
		ProjectID string `json:"projectId"`
		Name      string `json:"name"`
		HostingAppNeeds
		CPUNano     int64 `json:"cpuNano" doc:"This app's part of the space's share"`
		MemoryBytes int64 `json:"memoryBytes"`
		Weight      int64 `json:"weight" doc:"How much of the share the app gets, compared with the other apps' weights"`
		Running     bool  `json:"running"`
		Limited     bool  `json:"limited" doc:"Docker keeps the app's containers within this part right now"`
	}

	HostingOverviewApp struct {
		ProjectID string `json:"projectId"`
		Name      string `json:"name"`
		Reason    string `json:"reason,omitempty" enum:"not-running,nestor" doc:"Why the app cannot join a space; empty when it can"`
		HostingAppNeeds
	}

	// HostingAppNeeds is what an app asks of the space it joins.
	HostingAppNeeds struct {
		ComposeProject     string `json:"composeProject" doc:"Name of the app's Compose project, as its containers carry it"`
		MinCPUNano         int64  `json:"minCpuNano" doc:"The least CPU the app can be given"`
		MinMemoryBytes     int64  `json:"minMemoryBytes" doc:"The least memory the app can be given: what it uses now, and a margin"`
		CountedCPUNano     int64  `json:"countedCpuNano" doc:"What the app counts for in othersCpuNano, which it frees by joining a space"`
		CountedMemoryBytes int64  `json:"countedMemoryBytes" doc:"What the app counts for in othersMemoryBytes, which it frees by joining a space"`
	}

	// HostingGroup is a space as the home page shows it, read from Nestor's records without measuring the server.
	HostingGroup struct {
		TrialEndsAt  *time.Time        `json:"trialEndsAt,omitempty" doc:"When the apps of a temporary space stop by themselves; missing when it is there to stay"`
		TrialEndedAt *time.Time        `json:"trialEndedAt,omitempty" doc:"When they were stopped, once they were. Nothing is deleted then"`
		ID           string            `json:"id"`
		Name         string            `json:"name"`
		Problem      string            `json:"problem,omitempty" doc:"After a change: why some limits could not be set yet; Nestor keeps trying"`
		Apps         []HostingGroupApp `json:"apps"`
		Revision     int64             `json:"revision"`
		CPUNano      int64             `json:"cpuNano" doc:"The space's share; zero before one is set"`
		MemoryBytes  int64             `json:"memoryBytes"`
	}

	HostingGroupApp struct {
		ProjectID      string `json:"projectId"`
		Name           string `json:"name"`
		ComposeProject string `json:"composeProject"`
		CopyOf         string `json:"copyOf,omitempty" doc:"ID of the app this one is a copy of, made to try something"`
	}

	SaveHostingGroup struct {
		TrialDays  *int     `json:"trialDays,omitempty" minimum:"0" maximum:"365" doc:"Days from now until its apps stop, zero for a space that stays; left as it is when missing"`
		Name       string   `json:"name" minLength:"1" maxLength:"63"`
		ProjectIDs []string `json:"projectIds" maxItems:"256" doc:"Every app of the space; those that are in another space leave it"`
		CPUs       float64  `json:"cpus" minimum:"0.01" maximum:"9223372036" doc:"CPU share in cores"`
		MemoryMiB  int64    `json:"memoryMiB" minimum:"16" maximum:"8796093022207"`
		Revision   int64    `json:"revision,omitempty" minimum:"0" doc:"Current revision of the space; not used to create one"`
	}

	// HostingCopy is a copy of an app that gets a temporary space of its own.
	HostingCopy struct {
		GroupName string
		ProjectID string
		CopyOf    string
		Days      int
	}

	SetHostingTrial struct {
		Days int `json:"days" minimum:"0" maximum:"365" doc:"Days from now after which the apps of the space stop by themselves; zero for a space that stays"`
	}

	SetHostingSpaceShare struct {
		Revision  int64   `json:"revision" minimum:"1"`
		CPUs      float64 `json:"cpus" minimum:"0.01" maximum:"9223372036" doc:"CPU share in cores"`
		MemoryMiB int64   `json:"memoryMiB" minimum:"16" maximum:"8796093022207"`
	}

	SetHostingAppParts struct {
		Parts    []HostingAppPart `json:"parts" minItems:"1" maxItems:"256" doc:"Every app of the space"`
		Revision int64            `json:"revision" minimum:"1"`
	}

	HostingAppPart struct {
		ProjectID string `json:"projectId" minLength:"1"`
		Weight    int64  `json:"weight" minimum:"1" maximum:"1000000" doc:"How much of the share the app gets, compared with the other apps' weights"`
	}

	PlaceHostingApp struct {
		ProjectID string `json:"projectId" minLength:"1"`
		Revision  int64  `json:"revision" minimum:"1"`
	}
)
