package types

import "time"

type (
	// RepositoryObstacle says why Nestor cannot install an app from a repository.
	RepositoryObstacle string

	// RepositoryRisk is something an app asks for that reaches beyond itself.
	RepositoryRisk string

	// RepositoryRequest is a repository to install an app from, as the person pasted its address.
	RepositoryRequest struct {
		InstallContext
		Address string `json:"address" minLength:"3" maxLength:"500" doc:"Address of the repository, such as https://github.com/example/app"`
		Branch  string `json:"branch,omitempty" maxLength:"250" doc:"Branch to follow; the repository's own when missing"`
		File    string `json:"file,omitempty" maxLength:"500" doc:"Compose file or Dockerfile to use when the repository has several"`
	}

	RepositoryInstall struct {
		RepositoryRequest
		Ports   map[string]int    `json:"ports,omitempty" doc:"Requested host ports by service and internal port"`
		Answers map[string]string `json:"answers,omitempty" doc:"Answers to the questions, by name"`
		Commit  string            `json:"commit" pattern:"^[0-9a-f]{40}$" doc:"Commit that the plan was made for, installed as it is even if the branch has moved since"`

		AnotherCopy bool `json:"anotherCopy,omitempty" doc:"Install another copy although the app is already on the server"`
	}

	// RepositoryPlan is what installing an app from a repository does.
	RepositoryPlan struct {
		Obstacle RepositoryObstacle `json:"obstacle,omitempty" enum:"address,access,branch,nothing,unsupported" doc:"Why it cannot be installed; missing when it can"`
		Reason   string             `json:"reason,omitempty" doc:"What exactly prevents it"`
		InstallPlan
		Repository RepositorySource `json:"repository"`
	}

	RepositorySource struct {
		Commit  GitCommit        `json:"commit"`
		URL     string           `json:"url" doc:"Address the repository is read from"`
		Page    string           `json:"page,omitempty" doc:"Address of its web page"`
		Branch  string           `json:"branch"`
		File    string           `json:"file,omitempty" doc:"File that tells how the app runs"`
		Files   []string         `json:"files" doc:"Files of the repository that can be used, best first"`
		Built   []string         `json:"built" doc:"Services built on this server from the code of the repository"`
		Risks   []RepositoryRisk `json:"risks" doc:"What the app asks for beyond its own data and ports"`
		Private bool             `json:"private,omitempty" doc:"Whether it is read with a saved access"`
	}

	// ProjectOrigin tells which repository an app was installed from, and the version it runs.
	ProjectOrigin struct {
		CheckedAt *time.Time      `json:"checkedAt,omitempty" doc:"When the repository was last looked at"`
		URL       string          `json:"url"`
		Page      string          `json:"page,omitempty"`
		Branch    string          `json:"branch"`
		File      string          `json:"file"`
		Latest    string          `json:"latest,omitempty" doc:"Newest commit of the branch, when it can be read"`
		Error     string          `json:"error,omitempty" doc:"Why the repository could not be read"`
		Job       string          `json:"job,omitempty" doc:"Change of version in progress"`
		Current   GitCommit       `json:"current"`
		Versions  []OriginVersion `json:"versions" doc:"Versions that ran before, newest first"`
		Built     bool            `json:"built" doc:"Whether the app is built from the code, so that a new commit changes it"`
	}

	OriginVersion struct {
		InstalledAt time.Time `json:"installedAt"`
		GitCommit
		Ready bool `json:"ready" doc:"Whether it is still on the server; it is built again otherwise"`
	}

	// OriginChange is what moving an app to another commit of its repository does.
	OriginChange struct {
		Commit    GitCommit         `json:"commit"`
		Compare   string            `json:"compare,omitempty" doc:"Web page that shows the changes"`
		Questions []InstallQuestion `json:"questions" doc:"What the new version asks for"`
		Risks     []RepositoryRisk  `json:"risks" doc:"What the new version asks for beyond the data and ports of the app, and the one that runs does not"`
		// The file is compared with the one of the commit the app runs.
		FileChanged bool `json:"fileChanged" doc:"Whether the repository changed the file that tells how the app runs"`
	}

	// OriginMove is the change of version of an app that follows its repository. Both are empty when it follows none, and the same
	// when the app runs the newest already.
	OriginMove struct {
		From string `json:"from"`
		To   string `json:"to"`
	}

	MoveOrigin struct {
		InstallContext
		Answers map[string]string `json:"answers,omitempty" doc:"Answers to the questions of the new version"`
		Commit  string            `json:"commit" pattern:"^[0-9a-f]{40}$" doc:"Commit to move the app to; the one it runs builds it again"`

		IfNeeded bool `json:"ifNeeded,omitempty" doc:"Leave an app that runs this commit as it is, and only check that its page answers"`
	}
)

const (
	RepositoryObstacleAddress     RepositoryObstacle = "address"
	RepositoryObstacleAccess      RepositoryObstacle = "access"
	RepositoryObstacleBranch      RepositoryObstacle = "branch"
	RepositoryObstacleNothing     RepositoryObstacle = "nothing"
	RepositoryObstacleUnsupported RepositoryObstacle = "unsupported"

	// The app controls the containers of the server, and with them all of it.
	RepositoryRiskDocker RepositoryRisk = "docker"
	// It is not kept apart from the server.
	RepositoryRiskPrivileged RepositoryRisk = "privileged"
	RepositoryRiskNetwork    RepositoryRisk = "network"
	// It reads or writes folders of the server that are not its own.
	RepositoryRiskFolders RepositoryRisk = "folders"

	// OriginKey holds, in the Compose file of a project, the repository and the commit it was installed from.
	OriginKey = "x-nestor-origin"
)
