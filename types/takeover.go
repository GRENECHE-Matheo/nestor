package types

type (
	// TakeoverApp is an app that runs outside Nestor (started by another tool or by hand), that Nestor can take over.
	TakeoverApp struct {
		ContainerID string   `json:"containerId" doc:"One of its containers, to take it over"`
		Name        string   `json:"name" doc:"Its compose project, or its container's name"`
		Project     string   `json:"project,omitempty" doc:"Compose project it belongs to"`
		Manager     string   `json:"manager,omitempty" enum:",portainer,compose" doc:"Tool that started it, when Nestor recognises it"`
		Containers  []string `json:"containers" doc:"Names of its containers"`
	}

	TakeoverAppList struct {
		Apps []TakeoverApp `json:"apps"`
	}

	// TakeoverPack is the resource pack of a Minecraft server set in its configuration, that Nestor takes over with it.
	TakeoverPack struct {
		URL string `json:"url" doc:"Address the pack is offered at now"`
		// ShareAddress and SharePort: the public address and port the pack is offered at, when a container of this
		// server serves it; Nestor can serve its packs there in its place.
		ShareAddress string `json:"shareAddress,omitempty"`
		PortTakenBy  string `json:"portTakenBy,omitempty" doc:"Container that serves the pack now"`
		SharePort    int    `json:"sharePort,omitempty"`
		Required     bool   `json:"required" doc:"Whether players must accept it"`
		Shared       bool   `json:"shared" doc:"Whether Nestor already shares the packs on the Internet"`
	}

	// TakeoverPlan says what taking an app over does, before anything is done.
	TakeoverPlan struct {
		Pack       *TakeoverPack `json:"pack,omitempty" doc:"Minecraft: the pack Nestor takes over with the server"`
		Name       string        `json:"name" doc:"Name of the project Nestor will keep it in"`
		Project    string        `json:"project,omitempty" doc:"Compose project it comes from"`
		Manager    string        `json:"manager,omitempty" enum:",portainer,compose" doc:"Tool that started it, when Nestor recognises it"`
		Blocked    string        `json:"blocked,omitempty" enum:",self,managed,internal,swarm" doc:"Why Nestor cannot take it over"`
		Compose    string        `json:"compose,omitempty" doc:"The compose file Nestor will write"`
		Containers []string      `json:"containers" doc:"Names of the containers taken over"`
		Players    []string      `json:"players,omitempty" doc:"Minecraft: players online, who will be disconnected for about a minute"`
		Notes      []string      `json:"notes,omitempty" doc:"What will not be kept exactly as it is"`
		Running    bool          `json:"running" doc:"Whether it runs now: it restarts once"`
		Minecraft  bool          `json:"minecraft" doc:"Whether it is a Minecraft server: its world is saved first"`
	}

	TakeoverInput struct {
		// Confirm disconnects the players online.
		Confirm bool `json:"confirm,omitempty" doc:"Go on even though players are online"`
		// SharePacks serves Nestor's packs at the address and port the pack is offered at now, in place of the container
		// that serves it (it is stopped, and kept).
		SharePacks bool `json:"sharePacks,omitempty" doc:"Serve the packs where the pack is offered now"`
	}

	TakeoverResult struct {
		Containers  map[string]string `json:"containers,omitempty" doc:"The new containers: identifier by name"`
		ProjectID   string            `json:"projectId"`
		ProjectName string            `json:"projectName"`
		Backup      string            `json:"backup,omitempty" doc:"Minecraft: the copy of the world made first"`
		PackError   string            `json:"packError,omitempty" doc:"Minecraft: why the pack could not be taken over"`
		Notes       []string          `json:"notes,omitempty"`
		PackTaken   bool              `json:"packTaken" doc:"Minecraft: whether Nestor now offers the pack"`
	}
)
