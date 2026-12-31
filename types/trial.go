package types

type (
	// TrialObstacle says why an app cannot have a copy running beside it.
	TrialObstacle string

	ProjectTrialCheck struct {
		Copy     *ProjectTrial `json:"copy,omitempty" doc:"The last copy asked for since Nestor started, and how it goes"`
		Obstacle TrialObstacle `json:"obstacle,omitempty" enum:"unique,network,device,docker,shared,files,server,disk,crash" doc:"Why a copy cannot run beside the app; missing when it can"`
		Reason   string        `json:"reason,omitempty" doc:"What exactly prevents it"`
	}

	StartProjectTrial struct {
		Name      string `json:"name" minLength:"1" maxLength:"60" doc:"Name of the copy; a number is added when it is taken"`
		GroupName string `json:"groupName" minLength:"1" maxLength:"60" doc:"Name of the temporary space that holds the copy; a number is added when it is taken"`
		BackupID  string `json:"backupId,omitempty" doc:"Backup of the project to copy; one is taken now when missing"`
		Days      int    `json:"days" minimum:"1" maximum:"365" doc:"Days after which the copy stops by itself. Nothing is deleted then"`
		Newest    bool   `json:"newest,omitempty" doc:"Run the newest versions of the images instead of those of the backup"`
	}

	ProjectTrial struct {
		State     string        `json:"state" enum:"running,done,failed" doc:"Whether the copy is being made, runs, or could not be made"`
		ProjectID string        `json:"projectId,omitempty" doc:"ID of the copy, once it runs"`
		Name      string        `json:"name"`
		GroupID   string        `json:"groupId,omitempty" doc:"ID of the temporary space that holds it"`
		Obstacle  TrialObstacle `json:"obstacle,omitempty" enum:"unique,network,device,docker,shared,files,server,disk,crash" doc:"What stood in the way, when it is known"`
		Reason    string        `json:"reason,omitempty" doc:"Why the copy could not be made"`
		ReadOnly  []string      `json:"readOnly" doc:"Folders of the original that the copy reads without being able to change them"`
		Empty     []string      `json:"empty" doc:"Folders and volumes that the copy starts without, as the backup does not hold them"`
		Left      bool          `json:"left,omitempty" doc:"True when the copy failed and could not be removed yet"`
	}
)

const (
	// The app holds a connection that only one may have, such as a tunnel.
	TrialObstacleUnique TrialObstacle = "unique"
	// It has no network of its own.
	TrialObstacleNetwork TrialObstacle = "network"
	// It uses a device that serves one app at a time.
	TrialObstacleDevice TrialObstacle = "device"
	// It controls the containers of the server.
	TrialObstacleDocker TrialObstacle = "docker"
	// It writes to the data of another app, or to a database that is not its own.
	TrialObstacleShared TrialObstacle = "shared"
	// Its files do not describe it alone, or in one place.
	TrialObstacleFiles TrialObstacle = "files"
	// The server lacks the memory or the processor for a second one.
	TrialObstacleServer TrialObstacle = "server"
	TrialObstacleDisk   TrialObstacle = "disk"
	// Its copy was made, but it keeps stopping by itself.
	TrialObstacleCrash TrialObstacle = "crash"

	// TrialCopyLabel says, on the containers of a copy, which app it is one of.
	TrialCopyLabel = "nestor.copy-of"

	TrialRunning = "running"
	TrialDone    = "done"
	TrialFailed  = "failed"
)
