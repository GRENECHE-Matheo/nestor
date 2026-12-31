package types

import "time"

type (
	// ServerUse is what the server Nestor runs on uses at a moment, for its apps and everything else.
	ServerUse struct {
		// How long its processors worked, and could have worked, since the server started.
		CPUBusy  time.Duration
		CPUTotal time.Duration

		MemoryBytes      int64
		MemoryTotalBytes int64
		DiskFreeBytes    int64
		DiskTotalBytes   int64
	}

	// Usage is what the server and its apps use, now and over a period.
	Usage struct {
		MeasuredAt       *time.Time   `json:"measuredAt" doc:"When the values of now were measured; null before the first measure since Nestor started"`
		Alerts           []UsageAlert `json:"alerts" doc:"What needs attention now, the most pressing first"`
		Apps             []UsageApp   `json:"apps" doc:"The apps Nestor manages, those that use the most memory now first"`
		Server           []UsagePoint `json:"server" doc:"The whole server over the period, oldest first; empty for now"`
		StepSeconds      int64        `json:"stepSeconds" doc:"Time each point stands for; zero for now"`
		CPUNano          int64        `json:"cpuNano" doc:"What the whole server uses now"`
		CPUTotalNano     int64        `json:"cpuTotalNano"`
		MemoryBytes      int64        `json:"memoryBytes"`
		MemoryTotalBytes int64        `json:"memoryTotalBytes"`
		DiskFreeBytes    int64        `json:"diskFreeBytes" doc:"Free space of the disk that holds the apps"`
		DiskTotalBytes   int64        `json:"diskTotalBytes"`
	}

	UsageApp struct {
		ProjectID   string       `json:"projectId"`
		Name        string       `json:"name"`
		Space       string       `json:"space,omitempty" doc:"Name of the space the app is in"`
		Points      []UsagePoint `json:"points" doc:"The app over the period, oldest first; empty for now"`
		CPUNano     int64        `json:"cpuNano" doc:"What the app uses now, on average since the previous measure"`
		MemoryBytes int64        `json:"memoryBytes"`
		Running     bool         `json:"running"`
	}

	// UsagePoint is an average over one step of the period.
	UsagePoint struct {
		At          int64 `json:"at" doc:"Start of the step, in Unix seconds"`
		CPUNano     int64 `json:"cpuNano"`
		MemoryBytes int64 `json:"memoryBytes"`
	}

	UsageAlert struct {
		Since     time.Time      `json:"since"`
		Code      UsageAlertCode `json:"code" enum:"disk-full,server-memory,server-cpu,app-memory,app-cpu,trial-ending,trial-ended"`
		ProjectID string         `json:"projectId,omitempty" doc:"The app the alert is about, or the one that uses the most when it is about the server"`
		Name      string         `json:"name,omitempty"`
		Used      int64          `json:"used" doc:"Bytes, or billionths of a processor core"`
		Limit     int64          `json:"limit" doc:"What is available for it, in the same unit"`
	}

	UsageAlertCode string
)

const (
	UsageAlertDiskFull     UsageAlertCode = "disk-full"
	UsageAlertServerMemory UsageAlertCode = "server-memory"
	UsageAlertServerCPU    UsageAlertCode = "server-cpu"
	UsageAlertAppMemory    UsageAlertCode = "app-memory"
	UsageAlertAppCPU       UsageAlertCode = "app-cpu"
	// The apps of a temporary space stop soon, or did. Name is the space's, and Since the moment they stop.
	UsageAlertTrialEnding UsageAlertCode = "trial-ending"
	UsageAlertTrialEnded  UsageAlertCode = "trial-ended"
)
