package types

type (
	// SiteObstacle is why a dropped folder cannot be shown as a website.
	SiteObstacle string

	SitePlanInput struct {
		UploadID string `json:"uploadId" doc:"ID of a complete site-archive upload session"`
	}

	// SitePlan is the website found in what someone dropped.
	SitePlan struct {
		Obstacle SiteObstacle `json:"obstacle,omitempty" enum:"unbuilt,php,nothing,locked,tooBig,broken" doc:"What prevents the site from being shown"`
		Title    string       `json:"title,omitempty" doc:"What its first page calls itself"`
		Folder   string       `json:"folder,omitempty" doc:"Folder the site was found in, when it is inside what was dropped"`
		Pages    int          `json:"pages" doc:"How many pages it has"`
		Files    int          `json:"files" doc:"How many files it has"`
		Size     int64        `json:"size" doc:"Size of its files, in bytes"`
		Partial  bool         `json:"partial,omitempty" doc:"Whether PHP pages are left out, as nothing of the site runs on the server"`
	}

	SiteInput struct {
		InstallContext
		UploadID string `json:"uploadId" doc:"ID of a complete site-archive upload session"`
		Name     string `json:"name" minLength:"1" maxLength:"60" doc:"Name of the site on the home page"`
	}

	SiteChange struct {
		InstallContext
		UploadID string `json:"uploadId" doc:"ID of a complete site-archive upload session"`
	}
)

const (
	// SiteObstacleUnbuilt: these are the sources of a site, to be built before it can be shown.
	SiteObstacleUnbuilt SiteObstacle = "unbuilt"
	// SiteObstaclePHP: every page needs a server that runs PHP.
	SiteObstaclePHP SiteObstacle = "php"
	// SiteObstacleNothing: no first page was found.
	SiteObstacleNothing SiteObstacle = "nothing"
	// SiteObstacleLocked: the archive has a password.
	SiteObstacleLocked SiteObstacle = "locked"
	SiteObstacleTooBig SiteObstacle = "tooBig"
	SiteObstacleBroken SiteObstacle = "broken"

	// SiteKey holds, in the Compose file of a website dropped on Nestor, the version shown and the one before it.
	SiteKey = "x-nestor-site"
	// SiteLabel tells a container that shows a website, and its version. SiteBeforeLabel is the version to go back to, if any.
	SiteLabel       = "io.nestor.site"
	SiteBeforeLabel = "io.nestor.site.before"
)
