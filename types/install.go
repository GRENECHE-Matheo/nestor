package types

import "time"

type (
	AdGuardSetup struct {
		Action   string `json:"action" enum:"check,configure"`
		Username string `json:"username,omitempty" maxLength:"32"`
		Language string `json:"language,omitempty" enum:"fr,en"`
	}
	AdGuardState struct {
		Credentials *InstallCredentials `json:"credentials,omitempty"`
		Configured  bool                `json:"configured"`
	}

	// InstallContext is what Nestor cannot know on the server: how the person reaches it and who they are. It fills
	// an app's addresses, time zone and admin account.
	InstallContext struct {
		Host     string `json:"host" maxLength:"253" doc:"Address the person reaches Nestor at, such as 192.168.1.50"`
		TimeZone string `json:"timeZone,omitempty" maxLength:"64" doc:"Time zone of the person, such as Europe/Paris"`
		Email    string `json:"email,omitempty" maxLength:"254" doc:"Email of the person, for the app's admin account"`
		Username string `json:"username,omitempty" maxLength:"64" doc:"Name of the person, for the app's admin account"`
	}

	InstallPrepareInput struct {
		InstallContext
	}

	// InstallPlan is what installing a catalogue app does: Nestor fills everything it can, and asks the rest.
	InstallPlan struct {
		Account   *InstallAccount   `json:"account,omitempty"`
		Base      string            `json:"base" doc:"Name shared by installations of this template"`
		Settings  []InstallSetting  `json:"settings" doc:"Optional template inputs without secret values"`
		IconURL   string            `json:"iconUrl,omitempty" doc:"Icon of the app"`
		Name      string            `json:"name" doc:"Name of the app"`
		Project   string            `json:"project" doc:"Name of the project Nestor will make"`
		URL       string            `json:"url,omitempty" doc:"Address of the app once installed"`
		Questions []InstallQuestion `json:"questions" doc:"What Nestor could not guess"`
		Ports     []InstallPort     `json:"ports" doc:"Ports the app will use on the server"`
		Filled    []string          `json:"filled" doc:"Settings Nestor filled by itself, by name (never their values)"`
		Installed []string          `json:"installed" doc:"Projects of this app already on the server: installing it again makes another copy"`
	}

	// InstallQuestion is a setting Nestor could not guess.
	InstallQuestion struct {
		Key     string `json:"key" doc:"Name of the setting, such as BOOKS_PATH"`
		Kind    string `json:"kind" enum:"folder,email,url,secret,text,port,keep,terms" doc:"What it is"`
		Default string `json:"default,omitempty" doc:"Value used when left empty"`
		// Hint is the template's own example, when it gives one.
		Hint     string `json:"hint,omitempty" doc:"Example given by the app"`
		Required bool   `json:"required" doc:"Whether the app cannot start without it"`
	}

	InstallPort struct {
		Service   string `json:"service" doc:"Service of the app"`
		Host      int    `json:"host" doc:"Port on the server"`
		Container int    `json:"container" doc:"Port in the app"`
		Moved     bool   `json:"moved,omitempty" doc:"Whether Nestor moved it off a port already taken"`
	}

	InstallAccount struct {
		Login    string `json:"login,omitempty"`
		Secret   string `json:"secret"`
		Username string `json:"username,omitempty"`
		Email    bool   `json:"email"`
	}

	InstallSetting struct {
		Key   string `json:"key"`
		Kind  string `json:"kind" enum:"folder,secret,text,toggle"`
		Value string `json:"value,omitempty"`
	}

	InstallInput struct {
		Ports   map[string]int    `json:"ports,omitempty" doc:"Requested host ports by service and internal port"`
		Answers map[string]string `json:"answers,omitempty" doc:"Answers to the questions, by name"`
		InstallContext
		AnotherCopy bool `json:"anotherCopy,omitempty" doc:"Install another copy although the app is already on the server"`
	}

	// InstallJob is an install running in the background: pulling an app's images can take minutes.
	InstallJob struct {
		UpdatedAt   time.Time           `json:"updatedAt" doc:"Last change"`
		Credentials *InstallCredentials `json:"credentials,omitempty" doc:"Admin account Nestor made, given once"`
		ID          string              `json:"id" doc:"Identifier of the install"`
		Name        string              `json:"name" doc:"Name of the app"`
		State       string              `json:"state" enum:"preparing,building,starting,checking,done,failed" doc:"Where it stands"`
		ProjectID   string              `json:"projectId,omitempty" doc:"The project made"`
		ProjectName string              `json:"projectName,omitempty" doc:"Name of the project made"`
		URL         string              `json:"url,omitempty" doc:"Address of the app"`
		Error       string              `json:"error,omitempty" doc:"Why it failed"`
		Log         string              `json:"log,omitempty" doc:"Last lines of what building or starting the app wrote"`
		Ports       []InstallPort       `json:"ports,omitempty" doc:"Ports the app uses"`
		Silent      bool                `json:"silent,omitempty" doc:"Whether the app runs but no page answered at its port, so that its address is not given"`
		Site        bool                `json:"site,omitempty" doc:"Whether it is a website dropped on Nestor"`
		Moving      bool                `json:"moving,omitempty" doc:"Whether it changes the version of an app that is on the server already"`
		Unchanged   bool                `json:"unchanged,omitempty" doc:"Whether the app was running the version asked for, so that nothing was done"`
		Restored    bool                `json:"restored,omitempty" doc:"Whether the app went back to the version it ran, as the new one did not start"`
	}

	// InstallCredentials is the admin account Nestor set for an app, when the app has one to set.
	InstallCredentials struct {
		Username string `json:"username,omitempty" doc:"Admin name or email"`
		Password string `json:"password" doc:"Admin password"`
	}
)
