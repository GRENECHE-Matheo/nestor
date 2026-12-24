package types

type (
	// FileSharing is what « Partage de fichiers » offers to the computers and phones of the home network.
	FileSharing struct {
		State     string            `json:"state" enum:"off,starting,on,stopped,failed"`
		Reason    FileSharingReason `json:"reason,omitempty" enum:"portTaken,folderGone,stillOpen" doc:"Why it failed, when the interface can explain it"`
		Problem   string            `json:"problem,omitempty" doc:"What went wrong, in the words of Docker"`
		ProjectID string            `json:"projectId,omitempty" doc:"Project that shares the folders"`
		Revision  string            `json:"revision,omitempty" doc:"Version of the shares, to give back with a change"`
		Shares    []FileShare       `json:"shares"`
		People    []string          `json:"people"`
		Port      int               `json:"port" doc:"Port of the server that answers: 445 unless someone chose another one"`
	}

	FileSharingReason string

	FileShare struct {
		Name string `json:"name" doc:"Name of the share on the network"`
		// Folder starts with « ./folders/ » when Nestor made it.
		Folder  string   `json:"folder" doc:"Folder of the server; empty for a new one made by Nestor"`
		Writers []string `json:"writers" doc:"People who can add, change and delete files"`
		Readers []string `json:"readers" doc:"People who can only open and copy files"`
	}

	FileSharingInput struct {
		Revision string              `json:"revision,omitempty" doc:"Version of the shares this change starts from"`
		Shares   []FileShare         `json:"shares" maxItems:"50"`
		People   []FileSharingPerson `json:"people" maxItems:"50"`
	}

	FileSharingPerson struct {
		Name     string `json:"name"`
		Password string `json:"password,omitempty" doc:"Needed for someone new; leave it out to keep the current one"`
	}

	// ServerFolders is what a folder of the server holds, to choose one to share.
	ServerFolders struct {
		Path    string         `json:"path"`
		Refused string         `json:"refused,omitempty" enum:"system,settings" doc:"Why this folder itself cannot be shared"`
		Folders []ServerFolder `json:"folders"`
		// Suggested are the folders the apps already use, and those Nestor made for an earlier share.
		Suggested []ServerFolder `json:"suggested"`
		Truncated bool           `json:"truncated" doc:"Whether there are more folders than those listed"`
	}

	ServerFolder struct {
		Path    string   `json:"path"`
		Refused string   `json:"refused,omitempty" enum:"system,settings" doc:"Why it cannot be shared, although what is inside may be"`
		UsedBy  []string `json:"usedBy,omitempty" doc:"Apps that keep their files there"`
	}
)

const (
	// FileSharingKey marks the Compose file that shares folders, and holds what it shares.
	FileSharingKey = "x-nestor-files"

	// FileSharingPortTaken: another program of the server already shares files.
	FileSharingPortTaken FileSharingReason = "portTaken"
	// FileSharingFolderGone: a shared folder is not there any more, such as on a disk that was removed.
	FileSharingFolderGone FileSharingReason = "folderGone"
	// FileSharingStillOpen: the last change is not in place, and the folders open as they did before it.
	FileSharingStillOpen FileSharingReason = "stillOpen"
)
