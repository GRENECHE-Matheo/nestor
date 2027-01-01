package types

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	composeTypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/docker/go-units"
	mobyRegistry "github.com/moby/moby/api/types/registry"
	mobyClient "github.com/moby/moby/client"

	buildtypes "kit.getarcane.app/builds/types"
)

type (
	ProjectIncludeFile struct {
		Path         string `json:"path"`
		RelativePath string `json:"relativePath"`
		Content      string `json:"content,omitempty"`
	}

	CreateProject struct {
		EnvContent     *string                    `json:"envContent,omitempty"`
		TagColors      map[string]ProjectTagColor `json:"tagColors,omitempty"`
		Name           string                     `json:"name" binding:"required"`
		ComposeContent string                     `json:"composeContent" binding:"required"`
		Directory      string                     `json:"directory,omitempty"`
		Tags           []string                   `json:"tags,omitempty"`
	}

	PrepareHostingProject struct {
		Name             string  `json:"name" required:"true" minLength:"1" maxLength:"63" doc:"Compose project name; lowercase letters, digits, hyphens and underscores"`
		Image            string  `json:"image" required:"true" minLength:"1" maxLength:"255" doc:"Existing container image to run; no source build or image pull is performed"`
		VolumeTarget     string  `json:"volumeTarget,omitempty" maxLength:"1024" doc:"Optional absolute Linux path for a project-owned named volume; never a host bind mount"`
		CPUs             float64 `json:"cpus" required:"true" minimum:"0.01" maximum:"9223372036" doc:"CPU limit for the app container, not reserved processor cores"`
		MemoryMiB        int64   `json:"memoryMiB" required:"true" minimum:"6" maximum:"8796093022207" doc:"Memory limit in MiB; swap is disabled in the generated configuration"`
		ContainerPort    int     `json:"containerPort,omitempty" minimum:"0" maximum:"65535" doc:"Optional TCP port exposed by the app; 0 omits it"`
		HostPort         int     `json:"hostPort,omitempty" minimum:"0" maximum:"65535" doc:"Optional port bound only to 127.0.0.1 on the Docker host; requires containerPort"`
		StorageBudgetMiB int64   `json:"storageBudgetMiB,omitempty" minimum:"0" maximum:"8796093022207" doc:"Indicative storage budget in MiB, not a disk quota; requires volumeTarget"`
	}

	HostingProjectPreparation struct {
		Name                   string `json:"name" doc:"Name to use when creating the project"`
		ComposeContent         string `json:"composeContent" doc:"Prepared Compose file; nothing has been created or deployed"`
		Access                 string `json:"access" enum:"internal,loopback" doc:"internal publishes no host port; loopback binds only to 127.0.0.1 on the Docker host"`
		LoopbackURL            string `json:"loopbackUrl,omitempty" doc:"Candidate HTTP URL on the Docker host; app protocol and availability have not been checked"`
		StorageBudgetMiB       int64  `json:"storageBudgetMiB" doc:"Indicative budget copied into the Compose metadata"`
		StorageBudgetEnforced  bool   `json:"storageBudgetEnforced" doc:"Always false until a real storage quota provider is implemented"`
		RemoteAccessConfigured bool   `json:"remoteAccessConfigured" doc:"Always false; no tunnel, reverse proxy, DNS or TLS has been configured"`
	}

	ImportProjectArchive struct {
		UploadID  string   `json:"uploadId" required:"true" doc:"ID of a complete project-archive upload session"`
		Name      string   `json:"name" required:"true" minLength:"1" doc:"Name of the project to create"`
		ProjectID string   `json:"projectId,omitempty" format:"uuid" doc:"ID for the new project, chosen by the caller so it can recognize the project after an interrupted import"`
		Tags      []string `json:"tags,omitempty" doc:"Project tags"`
		Start     bool     `json:"start,omitempty" doc:"Deploy the project after the import"`
	}

	ExportProjectArchive struct {
		Volumes     []string `json:"volumes,omitempty" doc:"Compose keys of the named and local external volumes whose data the export includes; empty exports only the project files"`
		StopProject bool     `json:"stopProject,omitempty" doc:"Stop a running project while its volumes are exported and start it again afterwards"`
	}

	ProjectExportOptions struct {
		Volumes []ProjectVolume `json:"volumes" doc:"The project's volumes; kind explains why external and driverOpts volumes cannot be included"`
		Running bool            `json:"running" doc:"True when the project has running or restarting containers"`
	}

	ProjectVolumeKind string

	ProjectVolume struct {
		Labels       map[string]string `json:"labels,omitempty" doc:"Compose volume labels"`
		DockerLabels map[string]string `json:"dockerLabels,omitempty" doc:"Docker labels of an included external volume, which an import recreates it with"`
		Key          string            `json:"key" doc:"Volume key in the compose file"`
		Name         string            `json:"name" doc:"Docker volume name"`
		Kind         ProjectVolumeKind `json:"kind" enum:"named,external,driverOpts" doc:"named and local external volumes hold Docker-managed data; driverOpts and other external volumes do not"`
		Driver       string            `json:"driver,omitempty" doc:"Compose volume driver"`
		Archive      string            `json:"archive,omitempty" doc:"Path of the volume's data archive inside a project bundle; volumes naming one Docker volume share it"`
		Included     bool              `json:"included" doc:"Whether the volume's data is included; by default named and local external volumes that exist are"`
		Missing      bool              `json:"missing,omitempty" doc:"True when the volume has not been created in Docker yet, so it has no data to export"`
		InUse        bool              `json:"inUse,omitempty" doc:"True when a running container that is not stopped mounts the volume, so its data may change during an export or backup"`
		BackupStore  bool              `json:"backupStore,omitempty" doc:"True when the volume holds Arcane's local backups, which are never exported or backed up"`
	}

	// ProjectBackupSkip says why a backup leaves a folder or a volume out.
	ProjectBackupSkip string

	// ProjectFolder is a folder, or a single file, of the server that a project's services mount.
	ProjectFolder struct {
		Key         string            `json:"key" doc:"Name of the folder inside a backup"`
		Path        string            `json:"path" doc:"Path on the server"`
		ProjectPath string            `json:"projectPath,omitempty" doc:"Path inside the project's own folder, for a folder it holds"`
		Skipped     ProjectBackupSkip `json:"skipped,omitempty" enum:"readOnly,tooBig,missing,excluded,protected" doc:"Why the backup leaves the folder out"`
		SharedWith  []string          `json:"sharedWith,omitempty" doc:"Containers of other apps that write to the folder too"`
		Size        int64             `json:"size,omitempty" doc:"Size of its data in bytes, without the listed folders it holds"`
		File        bool              `json:"file,omitempty" doc:"True for a single file"`
		Included    bool              `json:"included" doc:"Whether the backup holds its data"`
		Apart       bool              `json:"apart,omitempty" doc:"True when the backup keeps it on its own, so it can be restored without the project files"`
	}

	ProjectManifestProject struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		ComposeName string `json:"composeName"`
	}

	ProjectManifest struct {
		CreatedAt     time.Time              `json:"createdAt"`
		Kind          string                 `json:"kind"`
		ArcaneVersion string                 `json:"arcaneVersion"`
		Project       ProjectManifestProject `json:"project"`
		ProjectDirs   []string               `json:"projectDirs,omitempty" doc:"The project directory as configured and fully resolved, which links into it may name"`
		Volumes       []ProjectVolume        `json:"volumes"`
		Folders       []ProjectFolder        `json:"folders,omitzero" doc:"Folders of the server the project's services mount; missing from a backup made before they were listed"`
		Images        []ProjectImage         `json:"images,omitempty" doc:"Images the project's services ran; missing from a backup made before they were listed, and from an export"`
		FormatVersion int                    `json:"formatVersion"`
		Consistent    bool                   `json:"consistent" doc:"True only when no project container ran, and no other running container mounted an included volume, while the volumes were copied"`
		ExternalEnv   bool                   `json:"externalEnv,omitempty" doc:"True when the .env links outside the project directory and the backup stored its contents"`
	}

	// ProjectImage is an image that a service of a project runs.
	ProjectImage struct {
		Service string `json:"service"`
		Ref     string `json:"ref" doc:"Image as the service names it"`
		ID      string `json:"id,omitempty"`
		Digest  string `json:"digest,omitempty" doc:"What the registry knows the image by; none for one that was built here"`
		Version string `json:"version,omitempty" doc:"Version the image says it is, or that its name tells"`
	}

	CreateProjectBackupRequest struct {
		StopContainers  *bool                   `json:"stopContainers,omitempty" doc:"Stop the project's running containers during the snapshot; other containers keep running; defaults to true"`
		Destination     VolumeBackupDestination `json:"destination,omitempty" enum:"local,s3,local_s3" doc:"Where the backup is stored; defaults to local"`
		S3DestinationID string                  `json:"s3DestinationId,omitempty" doc:"Saved S3 destination for s3 and local_s3"`
		Volumes         []string                `json:"volumes,omitzero" doc:"Compose keys of the volumes to include; omitted means every volume that exists and keeps its data in Docker, empty means none"`
		AllowMissing    bool                    `json:"allowMissing,omitempty" doc:"Go on without data the latest backup holds and that is gone now; the backup fails otherwise"`
	}

	// ProjectBackupChoices is what someone decided about a project's data; the backup decides for the rest.
	ProjectBackupChoices struct {
		Folders map[string]bool `json:"folders,omitempty" doc:"Whether to copy a folder of the server, by path"`
		Volumes map[string]bool `json:"volumes,omitempty" doc:"Whether to copy a volume, by compose key"`
		Files   bool            `json:"files,omitempty" doc:"Copy the project's own folder however big it is"`
	}

	// ProjectRestoreStatus is how the latest return of a project to one of its backups went.
	ProjectRestoreStatus struct {
		BackedUpAt time.Time      `json:"backedUpAt" doc:"When the backup it went back to was taken"`
		StartedAt  time.Time      `json:"startedAt"`
		Since      time.Time      `json:"since" doc:"When the first of the restores that are still to undo began; an undo with none left after it counts from the backup it goes back to"`
		EndedAt    *time.Time     `json:"endedAt,omitempty"`
		DownSince  *time.Time     `json:"downSince,omitempty" doc:"Set while the project is still stopped because of a failed restore: when that one began"`
		BackupID   string         `json:"backupId" doc:"The backup it went back to"`
		Status     string         `json:"status" enum:"running,succeeded,failed"`
		Error      string         `json:"error,omitempty"`
		Obstacle   string         `json:"obstacle,omitempty" doc:"What was in the way, when it is one of the known reasons"`
		ObstacleBy string         `json:"obstacleBy,omitempty" doc:"Name of what was in the way"`
		Images     []ProjectImage `json:"images,omitempty" doc:"Images it brought back in place of other ones"`
		Shared     []string       `json:"shared,omitempty" doc:"Images it left at their current version, as another app runs them too"`
		Undo       bool           `json:"undo" doc:"True when it went back to how the project was before the previous restore"`
		Unsettled  bool           `json:"unsettled" doc:"True while the project is not as it was, because of this restore or of a failed one before it"`
		Lost       bool           `json:"lost,omitempty" doc:"True when the project was gone from the server, as after a recovery"`
	}

	ProjectBackupStatus struct {
		LastGood    *ProjectBackup         `json:"lastGood,omitempty" doc:"Newest backup that can be restored, safety backups aside"`
		LastRun     *ProjectBackup         `json:"lastRun,omitempty" doc:"Newest backup when it is still running or failed"`
		LastRestore *ProjectRestoreStatus  `json:"lastRestore,omitempty"`
		Fuller      *ProjectBackup         `json:"fuller,omitempty" doc:"Latest backup that held more than twice what the newest one does of the same data, for a month"`
		AwayAt      *time.Time             `json:"awayAt,omitempty" doc:"When the newest backup that is also kept away from this server was made, safety backups aside"`
		Undo        *ProjectBackup         `json:"undo,omitempty" doc:"Safety backup that puts things back as they were before the latest restore, or before several in a row when it covers them all"`
		NextRun     *time.Time             `json:"nextRun,omitempty" doc:"When a schedule backs the project up next; missing when none does"`
		ProjectID   string                 `json:"projectId"`
		ProjectName string                 `json:"projectName"`
		Asleep      ProjectBackupErrorCode `json:"asleep,omitempty" enum:"restart,saving" doc:"What the latest backup or restore left stopped and still is: the app, or the saves of its Minecraft server"`
		Choices     ProjectBackupChoices   `json:"choices"`
		Count       int                    `json:"count" doc:"Backups that can be restored, safety backups aside"`
		OwnSchedule bool                   `json:"ownSchedule" doc:"True when the project has a schedule of its own, which replaces those of every project"`
		Late        bool                   `json:"late" doc:"True when its schedule went by twice since its latest backup"`
		Lost        bool                   `json:"lost" doc:"True while the project still has to come back from a backup, on a server that was recovered"`
	}

	ProjectBackupStore struct {
		Used     int64 `json:"used" doc:"Bytes the backups take on this server"`
		Free     int64 `json:"free" doc:"Bytes left on the disk that holds them"`
		Total    int64 `json:"total" doc:"Size of that disk in bytes"`
		SameDisk bool  `json:"sameDisk" doc:"True when they sit on the same disk as Docker's data, and are lost with it"`
	}

	ProjectBackupsOverview struct {
		Store       *ProjectBackupStore   `json:"store,omitempty"`
		Apps        []ProjectBackupStatus `json:"apps"`
		ClockOffset int                   `json:"clockOffset" doc:"Minutes the clock the schedules follow is ahead of UTC"`
		Searching   bool                  `json:"searching" doc:"True while the backups made after the one a server was recovered from are looked for"`
		KeyUnsaved  bool                  `json:"keyUnsaved" doc:"True when the encryption key of the recovered server is still to be noted where Nestor was installed from; only administrators learn it"`
	}

	ProjectBackupVolume struct {
		Key      string            `json:"key" doc:"Volume key in the compose file"`
		Name     string            `json:"name" doc:"Docker volume name"`
		Kind     ProjectVolumeKind `json:"kind,omitempty" enum:"named,external,driverOpts" doc:"How the compose file declares the volume; an external one keeps its name in a project restored as new"`
		Skipped  ProjectBackupSkip `json:"skipped,omitempty" enum:"tooBig,excluded,missing" doc:"Why the backup leaves out a volume it could copy, or that earlier ones hold"`
		Size     int64             `json:"size,omitempty" doc:"Size of its data in bytes; at least this much when it is left out as too big"`
		Included bool              `json:"included" doc:"Whether the volume's data is in the backup"`
	}

	ProjectBackupErrorCode string

	ProjectBackup struct {
		CreatedAt         time.Time               `json:"createdAt"`
		CompletedAt       *time.Time              `json:"completedAt,omitempty"`
		ActivityID        *string                 `json:"activityId,omitempty"`
		RemoteAvailable   *bool                   `json:"remoteAvailable,omitempty" doc:"Whether S3 still holds the backup's snapshot; omitted when unknown"`
		ID                string                  `json:"id"`
		ProjectID         string                  `json:"projectId"`
		ProjectName       string                  `json:"projectName"`
		ComposeName       string                  `json:"composeName"`
		Status            string                  `json:"status" enum:"running,succeeded,failed"`
		Trigger           string                  `json:"trigger"`
		Destination       VolumeBackupDestination `json:"destination"`
		LocalSnapshotID   string                  `json:"localSnapshotId,omitempty"`
		RemoteSnapshotID  string                  `json:"remoteSnapshotId,omitempty"`
		S3DestinationID   string                  `json:"s3DestinationId,omitempty"`
		S3DestinationName string                  `json:"s3DestinationName,omitempty"`
		PolicyID          string                  `json:"policyId,omitempty" doc:"Backup policy that scheduled the backup"`
		Error             string                  `json:"error,omitempty"`
		ErrorCode         ProjectBackupErrorCode  `json:"errorCode,omitempty" enum:"diskFull,tooBig,missing,compose,interrupted,restart,saving,unread,version" doc:"Reason, when it is a known one"`
		ErrorAbout        string                  `json:"errorAbout,omitempty" doc:"The folder or volume that is missing, or a file that could not be read"`
		Unread            string                  `json:"unread,omitempty" doc:"One of the files the backup misses because they could not be read"`
		Volumes           []ProjectBackupVolume   `json:"volumes"`
		Folders           []ProjectFolder         `json:"folders" doc:"Folders of the server the project's services mount"`
		Images            []ProjectImage          `json:"images,omitempty" doc:"Images the project's services ran; missing from a backup made before they were listed"`
		Size              int64                   `json:"size" doc:"Total size of the captured files"`
		StoppedContainers bool                    `json:"stoppedContainers" doc:"Whether the project's containers were stopped for the snapshot"`
		Files             bool                    `json:"files" doc:"Whether the backup includes the project files"`
	}

	ProjectBackupPolicy struct {
		LastRun           *ProjectBackup `json:"lastRun,omitempty"`
		ID                string         `json:"id"`
		ProjectID         string         `json:"projectId"`
		Schedule          string         `json:"schedule"`
		S3DestinationID   string         `json:"s3DestinationId,omitempty"`
		S3DestinationName string         `json:"s3DestinationName,omitempty"`
		Volumes           []string       `json:"volumes,omitzero" doc:"Compose keys of the volumes to include; omitted means every volume that exists and keeps its data in Docker, empty means none"`
		RetentionCount    int            `json:"retentionCount"`
		Enabled           bool           `json:"enabled"`
		StopContainers    bool           `json:"stopContainers"`
		LocalEnabled      bool           `json:"localEnabled"`
		S3Enabled         bool           `json:"s3Enabled"`
	}

	ProjectBackupPolicyCollection struct {
		Policies    []ProjectBackupPolicy `json:"policies"`
		S3Available bool                  `json:"s3Available"`
	}

	UpdateProjectBackupPolicy struct {
		StopContainers *bool    `json:"stopContainers,omitempty" doc:"Stop the project's running containers during the snapshot; defaults to true"`
		Volumes        []string `json:"volumes,omitzero" doc:"Compose keys of the volumes to include; omitted means every volume that exists and keeps its data in Docker, empty means none"`
		UpdateBackupPolicy
	}

	UpdateProjectBackupPolicies struct {
		Policies []UpdateProjectBackupPolicy `json:"policies"`
	}

	GlobalProjectBackupPolicy struct {
		LastRun           *ProjectBackup            `json:"lastRun,omitempty"`
		ID                string                    `json:"id"`
		Schedule          string                    `json:"schedule"`
		S3DestinationID   string                    `json:"s3DestinationId,omitempty"`
		S3DestinationName string                    `json:"s3DestinationName,omitempty"`
		SelectionMode     SystemVolumeSelectionMode `json:"selectionMode"`
		ProjectIDs        []string                  `json:"projectIds" doc:"Projects the allowlist includes or the blocklist excludes; empty for all"`
		VolumeSelection   SystemVolumeSelectionMode `json:"volumeSelectionMode" doc:"Which volumes of each project the backup includes; all includes every volume, including ones added later"`
		Volumes           []GlobalProjectVolume     `json:"volumes" doc:"Volumes the volume allowlist includes or the volume blocklist excludes; empty for all"`
		RetentionCount    int                       `json:"retentionCount" doc:"Backups kept per project; 0 keeps all"`
		Enabled           bool                      `json:"enabled"`
		StopContainers    bool                      `json:"stopContainers"`
		LocalEnabled      bool                      `json:"localEnabled"`
		S3Enabled         bool                      `json:"s3Enabled"`
	}

	GlobalProjectBackupPolicyCollection struct {
		Policies []GlobalProjectBackupPolicy `json:"policies"`
	}

	UpdateGlobalProjectBackupPolicy struct {
		StopContainers  *bool                     `json:"stopContainers,omitempty" doc:"Stop each project's running containers during its snapshot; defaults to true"`
		SelectionMode   SystemVolumeSelectionMode `json:"selectionMode" enum:"all,allowlist,blocklist"`
		ProjectIDs      []string                  `json:"projectIds" doc:"Projects the allowlist includes or the blocklist excludes; an empty allowlist backs up nothing"`
		VolumeSelection SystemVolumeSelectionMode `json:"volumeSelectionMode,omitempty" enum:"all,allowlist,blocklist" doc:"Volumes of each project to include; defaults to all, even ones added later"`
		Volumes         []GlobalProjectVolume     `json:"volumes,omitzero" doc:"Volumes the allowlist includes or the blocklist excludes; an empty allowlist keeps only files"`
		UpdateBackupPolicy
	}

	UpdateGlobalProjectBackupPolicies struct {
		Policies []UpdateGlobalProjectBackupPolicy `json:"policies"`
	}

	RunGlobalProjectBackupsRequest struct {
		Policy   *GlobalProjectBackupPolicy `json:"policy,omitempty" doc:"Policy snapshot forwarded by the manager when running on a remote agent"`
		PolicyID string                     `json:"policyId"`
	}

	GlobalProjectBackupOption struct {
		EnvironmentTag
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Volumes   []ProjectVolume `json:"volumes" doc:"Volumes a backup of the project can include, with ones not created yet marked missing"`
		Available bool            `json:"available"`
	}

	GlobalProjectVolume struct {
		EnvironmentID string `json:"environmentId,omitempty" doc:"Environment owning the project; empty matches the local environment"`
		ProjectID     string `json:"projectId" minLength:"1"`
		Key           string `json:"key" minLength:"1" doc:"Volume key in the project's compose file"`
	}

	RestoreProjectBackupRequest struct {
		Versions *bool    `json:"versions,omitempty" doc:"Bring back the images the project ran when it was backed up; defaults to true with the project files"`
		Files    *bool    `json:"files,omitempty" doc:"Restore the project files; defaults to whether the backup includes them"`
		Redeploy *bool    `json:"redeploy,omitempty" doc:"Deploy the project after the restore, which requires projects:deploy; defaults to true when it runs"`
		Volumes  []string `json:"volumes,omitzero" doc:"Compose keys of the backup's volumes to restore; omitted means every volume the backup includes, empty means none"`
		Folders  []string `json:"folders,omitzero" doc:"Keys of the folders kept apart to restore; omitted means every one the project uses, or none when volumes are listed"`
	}

	RestoreProjectBackupAsNewRequest struct {
		Name                 string   `json:"name" required:"true" minLength:"1" doc:"Name of the project to create"`
		Volumes              []string `json:"volumes,omitzero" doc:"Compose keys of the volumes to restore into new volumes; omitted means every included volume except external ones"`
		Start                bool     `json:"start,omitempty" doc:"Deploy the new project after the restore, which requires projects:deploy"`
		ShareExternalVolumes bool     `json:"shareExternalVolumes,omitempty" doc:"Let the new project share unrestored external volumes and bind mounts into the original project's folder"`
	}

	ProjectBackupRestore struct {
		Report      func(ctx context.Context, message string)
		ProjectID   string
		BackupID    string
		ProjectPath string
		Volumes     []ProjectBackupRestoreVolume
		Folders     []ProjectFolder
		// Untouched are the folders of the server the restore leaves as they are, even inside a folder it writes.
		Untouched   []string
		LockVolumes bool
		OwnEnv      bool
		// MayWriteFolders lets a new project have back the folders outside its own one that this server lacks.
		MayWriteFolders bool
		// FoldersElsewhere tells that the caller puts those folders somewhere else.
		FoldersElsewhere bool
	}

	ProjectBackupRestoreVolume struct {
		Key      string `json:"key"`
		Snapshot string `json:"snapshot"`
		Name     string `json:"name"`
	}

	ProjectTransferMode string

	ProjectTransferSeverity string

	ProjectTransferResourceKind string

	ProjectTransferRequest struct {
		TargetEnvironmentID string              `json:"targetEnvironmentId" required:"true" minLength:"1" doc:"Environment that receives the project"`
		Mode                ProjectTransferMode `json:"mode" required:"true" enum:"copy,move" doc:"copy keeps the source running as before; move stops the source after the target succeeds"`
		Name                string              `json:"name" required:"true" minLength:"1" doc:"Project name on the target environment"`
		IncludeVolumes      bool                `json:"includeVolumes,omitempty" doc:"Copy the data of the project's named volumes; the source is stopped while it is copied"`
		Start               bool                `json:"start,omitempty" doc:"Deploy the project on the target after the copy"`
	}

	ProjectTransferCheck struct {
		Code     string                  `json:"code" doc:"Stable check code"`
		Severity ProjectTransferSeverity `json:"severity" enum:"error,warning" doc:"error blocks the transfer; warning does not"`
		Message  string                  `json:"message" doc:"Human-readable description"`
		Resource string                  `json:"resource,omitempty" doc:"Name of the missing external volume or network the check is about"`
	}

	ProjectTransferResource struct {
		TargetEnvironmentID string                      `json:"targetEnvironmentId" required:"true" minLength:"1" doc:"Environment to create the resource on"`
		Kind                ProjectTransferResourceKind `json:"kind" required:"true" enum:"volume,network" doc:"Kind of external resource to create"`
		Name                string                      `json:"name" required:"true" minLength:"1" doc:"Name of the project's external volume or network"`
	}

	ProjectTransferVolume struct {
		Key        string `json:"key" doc:"Volume key in the compose file"`
		SourceName string `json:"sourceName" doc:"Docker volume name on the source environment"`
		TargetName string `json:"targetName" doc:"Expected Docker volume name on the target environment"`
	}

	ProjectTransferPreflight struct {
		ProjectName   string                  `json:"projectName"`
		Volumes       []ProjectTransferVolume `json:"volumes" doc:"Named, non-external volumes whose data is copied when includeVolumes is set"`
		Checks        []ProjectTransferCheck  `json:"checks"`
		SourceRunning bool                    `json:"sourceRunning"`
		Allowed       bool                    `json:"allowed" doc:"True when no check has severity error"`
	}

	ProjectTransferStarted struct {
		ActivityID string `json:"activityId" doc:"Activity that reports the transfer's progress on the source environment"`
	}

	ProjectWebhookRetarget struct {
		SourceEnvironmentID string
		SourceProjectID     string
		TargetEnvironmentID string
		TargetProjectID     string
	}

	ProjectsDirectoryStatus struct {
		Path          string `json:"path"`
		ContainerPath string `json:"containerPath"`
		Error         string `json:"error,omitempty"`
		Primary       bool   `json:"primary"`
		Enabled       bool   `json:"enabled"`
		Exists        bool   `json:"exists"`
		// NotMounted is set when Arcane runs in a container and the directory sits on none of its mounts.
		NotMounted bool `json:"notMounted,omitempty"`
	}

	ProjectTagSource string

	ProjectTagColor string

	ProjectTag struct {
		Name    string             `json:"name"`
		Color   ProjectTagColor    `json:"color"`
		Sources []ProjectTagSource `json:"sources"`
	}

	ProjectTagOption struct {
		Name  string          `json:"name"`
		Color ProjectTagColor `json:"color"`
	}

	ProjectURL struct {
		URL   string `json:"url"`
		Label string `json:"label,omitempty"`
	}

	ProjectReference struct {
		ComposeProjectName *string `json:"composeProjectName,omitempty"`
		ID                 string  `json:"id"`
		Name               string  `json:"name"`
		IsArchived         bool    `json:"isArchived"`
	}

	UpdateProjectTag struct {
		Name     string          `json:"name"`
		Color    ProjectTagColor `json:"color,omitempty"`
		Attached bool            `json:"attached"`
	}

	UpdateProjectTagResponse struct {
		ActivityID *string      `json:"activityId,omitempty"`
		Tags       []ProjectTag `json:"tags"`
	}

	ProjectBuildRequest struct {
		Push     *bool    `json:"push,omitempty" doc:"Push images"`
		Load     *bool    `json:"load,omitempty" doc:"Load images into Docker"`
		Provider string   `json:"provider,omitempty" doc:"Build provider override"`
		Services []string `json:"services,omitempty" doc:"Service names to build"`
	}

	ProjectDeployOptions struct {
		PullPolicy    string `json:"pullPolicy,omitempty" binding:"omitempty,oneof=missing always never"`
		ForceRecreate bool   `json:"forceRecreate,omitempty"`
		Build         bool   `json:"build,omitempty"`
		RemoveOrphans bool   `json:"removeOrphans,omitempty"`

		RecreateVolumes bool `json:"recreateVolumes,omitempty"`
	}

	ProjectRuntimeService struct {
		ContainerLabels  map[string]string           `json:"-"`
		Health           *string                     `json:"health,omitempty"`
		ServiceConfig    *composeTypes.ServiceConfig `json:"serviceConfig,omitempty"`
		ImageID          string                      `json:"-"`
		Name             string                      `json:"name"`
		Image            string                      `json:"image"`
		Status           string                      `json:"status"`
		ContainerID      string                      `json:"containerId,omitempty"`
		ContainerName    string                      `json:"containerName,omitempty"`
		IconLightURL     string                      `json:"iconLightUrl,omitempty"`
		IconDarkURL      string                      `json:"iconDarkUrl,omitempty"`
		Ports            []string                    `json:"ports,omitempty"`
		RedeployDisabled bool                        `json:"redeployDisabled,omitempty"`
	}

	ProjectJobSchedule struct {
		Cron     string `json:"cron" doc:"Cron expression"`
		Timezone string `json:"timezone,omitempty" doc:"IANA timezone the cron expression is evaluated in"`
	}

	ProjectJob struct {
		Name          string               `json:"name" doc:"Job name"`
		Image         string               `json:"image,omitempty" doc:"Job image"`
		Profiles      []string             `json:"profiles,omitempty" doc:"Compose profiles the job belongs to"`
		Schedules     []ProjectJobSchedule `json:"schedules" doc:"Schedule triggers registered with the engine on deploy"`
		ManualAllowed bool                 `json:"manualAllowed" doc:"Whether the job can be run on demand"`
		Disabled      bool                 `json:"disabled" doc:"Whether the job is disabled by inactive profiles"`
		HasBuild      bool                 `json:"hasBuild" doc:"Whether the job declares a build"`
	}

	ProjectServiceUpdateInfo struct {
		UpdateInfo *ImageUpdateInfo `json:"updateInfo,omitempty"`
		ImageRef   string           `json:"imageRef"`
	}

	ProjectUpdateInfo struct {
		ServiceUpdates     map[string]ProjectServiceUpdateInfo `json:"serviceUpdates,omitempty"`
		ErrorMessage       *string                             `json:"errorMessage,omitempty"`
		UpdateInfoByRef    map[string]ImageUpdateInfo          `json:"updateInfoByRef,omitempty"`
		LastCheckedAt      *time.Time                          `json:"lastCheckedAt,omitempty"`
		Status             string                              `json:"status"`
		ImageRefs          []string                            `json:"imageRefs,omitempty"`
		UpdatedImageRefs   []string                            `json:"updatedImageRefs,omitempty"`
		NotPulledImageRefs []string                            `json:"notPulledImageRefs,omitempty"`
		ImageCount         int                                 `json:"imageCount"`
		CheckedImageCount  int                                 `json:"checkedImageCount"`
		ImagesWithUpdates  int                                 `json:"imagesWithUpdates"`
		ImagesNotPulled    int                                 `json:"imagesNotPulled"`
		ErrorCount         int                                 `json:"errorCount"`
		HasUpdate          bool                                `json:"hasUpdate"`
	}

	ProjectDetailsOptions struct {
		IncludeComposeContent  bool
		IncludeEnvState        bool
		IncludeIncludeFiles    bool
		IncludeServiceConfigs  bool
		IncludeRuntimeServices bool
		IncludeUpdateInfo      bool
	}

	CreateProjectResponse struct {
		StatusReason    *string      `json:"statusReason,omitempty"`
		GitOpsManagedBy *string      `json:"gitOpsManagedBy,omitempty"`
		ArchivedAt      *time.Time   `json:"archivedAt,omitempty"`
		ActivityID      *string      `json:"activityId,omitempty"`
		ID              string       `json:"id"`
		Name            string       `json:"name"`
		DirName         string       `json:"dirName,omitempty"`
		RelativePath    string       `json:"relativePath,omitempty"`
		Path            string       `json:"path"`
		Status          string       `json:"status"`
		CreatedAt       string       `json:"createdAt"`
		UpdatedAt       string       `json:"updatedAt"`
		Tags            []ProjectTag `json:"tags"`
		ServiceCount    int          `json:"serviceCount"`
		RunningCount    int          `json:"runningCount"`
		IsArchived      bool         `json:"isArchived"`
	}

	ProjectConfigurationError struct {
		Code             string `json:"code"`
		Path             string `json:"path"`
		UID              int    `json:"uid"`
		GID              int    `json:"gid"`
		BlocksOperations bool   `json:"blocksOperations"`
	}

	Project struct {
		StatusReason       *string                    `json:"statusReason,omitempty" readOnly:"true"`
		ActivityID         *string                    `json:"activityId,omitempty" readOnly:"true"`
		LastSyncCommit     *string                    `json:"lastSyncCommit,omitempty" readOnly:"true"`
		GitOpsManagedBy    *string                    `json:"gitOpsManagedBy,omitempty" readOnly:"true"`
		UpdateInfo         *ProjectUpdateInfo         `json:"updateInfo,omitempty" readOnly:"true"`
		ArchivedAt         *time.Time                 `json:"archivedAt,omitempty" readOnly:"true"`
		ConfigurationError *ProjectConfigurationError `json:"configurationError,omitempty" readOnly:"true"`
		EnvironmentTag
		Status                string       `json:"status" readOnly:"true"`
		DirName               string       `json:"dirName,omitempty" readOnly:"true"`
		ComposeContent        string       `json:"composeContent,omitempty"`
		ComposeFileName       string       `json:"composeFileName,omitempty" readOnly:"true"`
		EnvContent            string       `json:"envContent,omitempty"`
		OverrideContent       string       `json:"overrideContent,omitempty"`
		OverrideFileName      string       `json:"overrideFileName,omitempty" readOnly:"true"`
		Name                  string       `json:"name" required:"false"`
		GitRepositoryURL      string       `json:"gitRepositoryURL,omitempty" readOnly:"true"`
		GitRepositoryProvider string       `json:"gitRepositoryProvider,omitempty" readOnly:"true"`
		GitOpsSyncMode        string       `json:"gitOpsSyncMode,omitempty" readOnly:"true"`
		IconLightURL          string       `json:"iconLightUrl,omitempty" readOnly:"true"`
		RelativePath          string       `json:"relativePath,omitempty" readOnly:"true"`
		ProjectsRoot          string       `json:"projectsRoot,omitempty" readOnly:"true"`
		ID                    string       `json:"id" readOnly:"true"`
		IconDarkURL           string       `json:"iconDarkUrl,omitempty" readOnly:"true"`
		Path                  string       `json:"path" readOnly:"true"`
		UpdatedAt             string       `json:"updatedAt" readOnly:"true"`
		CreatedAt             string       `json:"createdAt" readOnly:"true"`
		Tags                  []ProjectTag `json:"tags" readOnly:"true"`

		ComposeFiles    []string                     `json:"composeFiles,omitempty" readOnly:"true"`
		RuntimeServices []ProjectRuntimeService      `json:"runtimeServices,omitempty" readOnly:"true"`
		Services        []composeTypes.ServiceConfig `json:"services,omitempty" readOnly:"true"`
		Jobs            []ProjectJob                 `json:"jobs,omitempty" readOnly:"true"`
		ComposeName     string                       `json:"composeName,omitempty" readOnly:"true"`
		Volumes         composeTypes.Volumes         `json:"volumes,omitempty" readOnly:"true"`
		Networks        composeTypes.Networks        `json:"networks,omitempty" readOnly:"true"`
		URLs            []ProjectURL                 `json:"urls,omitempty" readOnly:"true"`
		IncludeFiles    []ProjectIncludeFile         `json:"includeFiles,omitempty" readOnly:"true"`
		RunningCount    int                          `json:"runningCount" readOnly:"true"`
		ServiceCount    int                          `json:"serviceCount" readOnly:"true"`

		IsDiscovered      bool `json:"isDiscovered,omitzero" readOnly:"true"`
		IsArchived        bool `json:"isArchived" readOnly:"true"`
		HasBuildDirective bool `json:"hasBuildDirective,omitzero" readOnly:"true"`
		RedeployDisabled  bool `json:"redeployDisabled,omitzero" readOnly:"true"`
		EnvFileExists     bool `json:"envFileExists,omitzero" readOnly:"true"`
	}

	ProjectDestroyOptions struct {
		RemoveFiles    bool
		RemoveVolumes  bool
		KeepContainers bool
	}

	ProjectDestroy struct {
		RemoveFiles   *bool `json:"removeFiles,omitempty"`
		RemoveVolumes bool  `json:"removeVolumes,omitempty"`
	}

	ProjectStatusCounts struct {
		RunningProjects  int `json:"runningProjects"`
		StoppedProjects  int `json:"stoppedProjects"`
		TotalProjects    int `json:"totalProjects"`
		ArchivedProjects int `json:"archivedProjects"`

		UpdatesAvailable int `json:"updatesAvailable" doc:"Active projects with a pending image update"`
	}

	ComposeCache[T any] interface {
		Get(ctx context.Context, projectID, fingerprint string) (T, bool)
		Set(ctx context.Context, projectID, fingerprint, projectPath, projectsDirectory, composePath string, composeFiles, envFiles []string, loadedAt time.Time, value T) error
		Invalidate(projectID string)
	}

	ComposeDependencies struct {
		EnvFiles []string
	}

	VolumeSourcePathMapper interface {
		TranslateVolumeSources(project *composeTypes.Project, translateFileResources bool) error
		ContainerToHost(containerPath string) (hostPath string, mapped bool, err error)
	}

	ComposeContentOptions struct {
		PathMapper      VolumeSourcePathMapper
		ProjectName     string
		ComposeContent  string
		OverrideContent string
		EnvContent      string
		WorkingDir      string
		// ProjectsDirectory, when set, loads its global variables under EnvContent and injects them into services, as for projects.
		ProjectsDirectory string
	}

	ProjectBuildOptions struct {
		Push     *bool
		Load     *bool
		Provider string
		Services []string
	}

	ComposeImageOperations struct {
		Exists        func(context.Context, string) (bool, error)
		LastTagged    func(context.Context, string) (time.Time, error)
		Pull          func(context.Context, string, io.Writer) error
		Build         func(context.Context, buildtypes.BuildRequest, io.Writer, string) error
		BuildProvider string
	}

	ComposeDeployment struct {
		Progress          io.Writer
		Options           *ProjectDeployOptions
		AuthConfigs       map[string]mobyRegistry.AuthConfig
		PreDeploy         func(context.Context) error
		Load              func(context.Context) (*composeTypes.Project, error)
		ResolveImages     func(context.Context) (ComposeImageOperations, error)
		Recover           func(context.Context)
		ProjectID         string
		ProjectPath       string
		DockerHost        string
		DefaultPullPolicy string
		WaitTimeout       time.Duration
		GitOpsManaged     bool
	}

	// ProjectUpdateStart tells that the images of a project are about to change.
	ProjectUpdateStart struct {
		User      Actor
		ProjectID string
		// Certain is unset when deploying the project may as well leave its images as they are, and Downloads tells then that
		// it looks for newer ones.
		Certain   bool
		Downloads bool
	}

	ComposeServiceUpdate struct {
		Progress              io.Writer
		Project               *composeTypes.Project
		AuthConfigs           map[string]mobyRegistry.AuthConfig
		RestoreBeforeMutation func(context.Context)
		Recover               func(context.Context)
		Images                ComposeImageOperations
		DockerHost            string
		Services              []string
		// Dependents share a member's namespace or volumes and are never pulled; StoppedDependents stay stopped.
		Dependents        []string
		StoppedDependents []string
		WaitTimeout       time.Duration
	}

	ComposeTarget struct {
		Project    *composeTypes.Project
		DockerHost string
		Services   []string
	}

	ComposeUpOptions struct {
		AuthConfigs map[string]mobyRegistry.AuthConfig
		ComposeTarget
		WaitTimeout     time.Duration
		RemoveOrphans   bool
		ForceRecreate   bool
		RecreateVolumes bool
	}

	ComposeCreateOptions struct {
		AuthConfigs map[string]mobyRegistry.AuthConfig
		ComposeTarget
	}

	ComposeDownOptions struct {
		ComposeTarget
		RemoveVolumes bool
	}

	ComposePsOptions struct {
		ComposeTarget
		All bool
	}

	ComposeRunJobOptions struct {
		AuthConfigs map[string]mobyRegistry.AuthConfig
		Project     *composeTypes.Project
		DockerHost  string
		Job         string
		Timeout     time.Duration
	}

	ComposeCommands struct {
		Stop   func(context.Context, ComposeTarget) error
		Up     func(context.Context, ComposeUpOptions) error
		Create func(context.Context, ComposeCreateOptions) error
	}

	ComposeCoordinator interface {
		Deploy(ctx context.Context, request ComposeDeployment) (*composeTypes.Project, error)
		UpdateServices(ctx context.Context, request ComposeServiceUpdate) error
		PullServices(ctx context.Context, model *composeTypes.Project, services []string, operations ComposeImageOperations, progress io.Writer) error
		EnsureImagesPresent(ctx context.Context, model *composeTypes.Project, progress io.Writer, operations ComposeImageOperations) error
		BuildServices(ctx context.Context, projectID string, model *composeTypes.Project, options ProjectBuildOptions, progress io.Writer, operations ComposeImageOperations) error
	}

	runtimeServiceAlias ProjectRuntimeService

	projectAlias Project

	ProjectRecord struct {
		CreatedAt          time.Time
		DirName            *string
		StatusReason       *string
		GitOpsManagedBy    *string
		ComposeProjectName *string
		BuildImageRefsJSON *string
		ArchivedAt         *time.Time
		UpdatedAt          *time.Time
		ID                 string
		Name               string
		Path               string
		Status             string
		ImageRefsJSON      string
		ServiceCount       int
		RunningCount       int
		IsArchived         bool
	}

	ProjectTagAssignment struct {
		ProjectID string
		Name      string
		Source    ProjectTagSource
		Color     ProjectTagColor
	}

	ComposeIdentity struct {
		ComposeProjectName       *string
		ResolvedProjectName      string
		ComposeFile              string
		ProjectTags              []ProjectTagOption
		ServiceCount             int
		ExplicitProjectName      bool
		ProjectTagsAuthoritative bool
	}

	ProjectRenameJournal struct {
		UpdatedAt  time.Time             `json:"updatedAt"`
		OldDirName *string               `json:"oldDirName,omitempty"`
		ProjectID  string                `json:"projectId"`
		OldName    string                `json:"oldName"`
		NewName    string                `json:"newName"`
		OldPath    string                `json:"oldPath"`
		NewPath    string                `json:"newPath"`
		NewDirName string                `json:"newDirName"`
		Phase      string                `json:"phase"`
		Volumes    []VolumeJournalVolume `json:"volumes,omitempty"`
	}

	ProjectRenameRollbackCleanup struct {
		UpdatedAt time.Time             `json:"updatedAt"`
		ProjectID string                `json:"projectId"`
		OldName   string                `json:"oldName"`
		OldPath   string                `json:"oldPath"`
		NewName   string                `json:"newName"`
		NewPath   string                `json:"newPath"`
		Volumes   []VolumeJournalVolume `json:"volumes,omitempty"`
	}

	ProjectRenameRecoveryOperations struct {
		Docker                func(context.Context, bool) (*mobyClient.Client, error)
		InvalidateVolumeUsage func(*mobyClient.Client)
		WriteJournal          func(context.Context, *ProjectRenameJournal, string) error
		ClearJournal          func(context.Context, string) error
		ClearRollbackCleanup  func(context.Context, string) error
		RestoreState          func(context.Context, *ProjectRenameJournal) error
		WriteRollbackCleanup  func(context.Context, *ProjectRenameJournal) error
	}

	ProjectWorkspaceUpdateManifest struct {
		FileChanges []WorkspaceFileChange `json:"fileChanges" binding:"required" minItems:"1" maxItems:"500"`
	}

	CreateProjectWorkspaceManifest struct {
		FileChanges []WorkspaceFileChange `json:"fileChanges" binding:"required" maxItems:"500"`
	}
)

const (
	ProjectTagSourceUI      ProjectTagSource = "ui"
	ProjectTagSourceCompose ProjectTagSource = "compose"
	ProjectTagColorGray     ProjectTagColor  = "gray"
	ProjectTagColorPurple   ProjectTagColor  = "purple"
	ProjectTagColorBlue     ProjectTagColor  = "blue"
	ProjectTagColorGreen    ProjectTagColor  = "green"
	ProjectTagColorYellow   ProjectTagColor  = "yellow"
	ProjectTagColorOrange   ProjectTagColor  = "orange"
	ProjectTagColorRed      ProjectTagColor  = "red"
	ProjectTagColorPink     ProjectTagColor  = "pink"

	ProjectStatusRunning          = "running"
	ProjectStatusStopped          = "stopped"
	ProjectStatusPartiallyRunning = "partially running"
	ProjectStatusUnknown          = "unknown"
	ProjectStatusDeploying        = "deploying"
	ProjectStatusStopping         = "stopping"
	ProjectStatusRestarting       = "restarting"

	ProjectRenameJournalKeyPrefix                   = "project_rename_journal:"
	ProjectRenameRollbackCleanupKeyPrefix           = "project_rename_rollback_cleanup:"
	ProjectRenameJournalPhaseStarted                = "started"
	ProjectRenameJournalPhaseTargetsCopied          = "targets_copied"
	ProjectRenameJournalPhaseOldVolumesRemoved      = "old_volumes_removed"
	ProjectRenameJournalPhaseProjectStateCommitted  = "project_state_committed"
	ProjectRenameJournalPhaseSourceCleanupPending   = "source_cleanup_pending"
	ProjectRenameJournalPhaseProjectStateRolledBack = "project_state_rolled_back"

	ProjectTransferModeCopy           ProjectTransferMode         = "copy"
	ProjectTransferModeMove           ProjectTransferMode         = "move"
	ProjectTransferSeverityError      ProjectTransferSeverity     = "error"
	ProjectTransferSeverityWarning    ProjectTransferSeverity     = "warning"
	ProjectTransferResourceVolume     ProjectTransferResourceKind = "volume"
	ProjectTransferResourceNetwork    ProjectTransferResourceKind = "network"
	ProjectTransferSourceOffline                                  = "source_offline"
	ProjectTransferTargetOffline                                  = "target_offline"
	ProjectTransferSourceOutdated                                 = "source_unsupported"
	ProjectTransferTargetOutdated                                 = "target_unsupported"
	ProjectTransferSameProject                                    = "same_project"
	ProjectTransferNameConflict                                   = "name_conflict"
	ProjectTransferVolumeExists                                   = "volume_exists"
	ProjectTransferNetworkMissing                                 = "external_network_missing"
	ProjectTransferExternalMissing                                = "external_volume_missing"
	ProjectTransferGitOpsMove                                     = "gitops_move"
	ProjectTransferBuildRequired                                  = "build_required"
	ProjectTransferGitOpsCopy                                     = "gitops_copy"
	ProjectTransferVolumesNotCopied                               = "volume_data_not_copied"
	ProjectTransferVolumeDataExternal                             = "volume_data_external"
	ProjectTransferComposeInvalid                                 = "compose_invalid"
	ProjectTransferVolumeMissing                                  = "volume_missing"
	ProjectTransferVolumeShared                                   = "volume_shared"
	ProjectTransferTargetSpace                                    = "target_space"
	ProjectTransferVolumeBackupStore                              = "volume_backup_store"

	ProjectVolumeNamed      ProjectVolumeKind = "named"
	ProjectVolumeExternal   ProjectVolumeKind = "external"
	ProjectVolumeDriverOpts ProjectVolumeKind = "driverOpts"

	ProjectBackupSkipReadOnly  ProjectBackupSkip = "readOnly"
	ProjectBackupSkipTooBig    ProjectBackupSkip = "tooBig"
	ProjectBackupSkipMissing   ProjectBackupSkip = "missing"
	ProjectBackupSkipExcluded  ProjectBackupSkip = "excluded"
	ProjectBackupSkipProtected ProjectBackupSkip = "protected"

	ProjectBackupErrorDiskFull    ProjectBackupErrorCode = "diskFull"
	ProjectBackupErrorTooBig      ProjectBackupErrorCode = "tooBig"
	ProjectBackupErrorMissing     ProjectBackupErrorCode = "missing"
	ProjectBackupErrorCompose     ProjectBackupErrorCode = "compose"
	ProjectBackupErrorInterrupted ProjectBackupErrorCode = "interrupted"
	ProjectBackupErrorRestart     ProjectBackupErrorCode = "restart"
	ProjectBackupErrorSaving      ProjectBackupErrorCode = "saving"
	ProjectBackupErrorUnread      ProjectBackupErrorCode = "unread"
	ProjectBackupErrorVersion     ProjectBackupErrorCode = "version"
	ProjectBackupErrorNamed       ProjectBackupErrorCode = "named"
	ProjectBackupErrorStart       ProjectBackupErrorCode = "start"

	// ProjectBackupFormatVersion marks a backup that keeps folders apart or leaves some out: an older version would restore
	// it without the first and empty the second, so it must refuse it.
	ProjectBackupFormatVersion   = 2
	ProjectManifestFormatVersion = 1
	ProjectManifestKindExport    = "export"
	ProjectManifestKindBackup    = "backup"
	ProjectBundleExtension       = ".arcane.tar.gz"
)

var composeUnmarshalers = json.JoinUnmarshalers(
	json.UnmarshalFromFunc(func(decoder *jsontext.Decoder, value *composeTypes.UnitBytes) error {
		token, err := decoder.ReadToken()
		if err != nil {
			return err
		}

		switch token.Kind() {
		case jsontext.KindNull:
			return nil
		case jsontext.KindString:
			parsed, parseMemoryErr := units.RAMInBytes(strings.TrimSpace(token.String()))
			if parseMemoryErr != nil {
				return parseMemoryErr
			}
			*value = composeTypes.UnitBytes(parsed)
			return nil
		case jsontext.KindNumber:
			raw := token.String()
			parsed, parseIntErr := strconv.ParseInt(raw, 10, 64)
			if parseIntErr != nil {
				floatValue, parseErr := strconv.ParseFloat(raw, 64)
				if parseErr != nil {
					return parseErr
				}
				parsed = int64(floatValue)
				if floatValue != float64(parsed) {
					return fmt.Errorf("invalid UnitBytes value %q", raw)
				}
			}
			*value = composeTypes.UnitBytes(parsed)
			return nil
		case jsontext.KindInvalid, jsontext.KindFalse, jsontext.KindTrue,
			jsontext.KindBeginObject, jsontext.KindEndObject,
			jsontext.KindBeginArray, jsontext.KindEndArray:
			return fmt.Errorf("unsupported JSON kind %s for UnitBytes", token.Kind())
		}

		return fmt.Errorf("unsupported JSON kind %s for UnitBytes", token.Kind())
	}),
	json.UnmarshalFromFunc(func(decoder *jsontext.Decoder, value *composeTypes.UlimitsConfig) error {
		if decoder.PeekKind() != jsontext.KindNumber {
			return errors.ErrUnsupported
		}
		return json.UnmarshalDecode(decoder, &value.Single)
	}),
)

func AllProjectDetails() ProjectDetailsOptions {
	return ProjectDetailsOptions{
		IncludeComposeContent:  true,
		IncludeEnvState:        true,
		IncludeIncludeFiles:    true,
		IncludeServiceConfigs:  true,
		IncludeRuntimeServices: true,
		IncludeUpdateInfo:      true,
	}
}

func (r *ProjectRuntimeService) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, (*runtimeServiceAlias)(r), json.WithUnmarshalers(composeUnmarshalers))
}

func (d *Project) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, (*projectAlias)(d), json.WithUnmarshalers(composeUnmarshalers))
}
