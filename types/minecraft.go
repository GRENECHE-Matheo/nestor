package types

type (
	// MinecraftServer is a Minecraft Java server running in a container of the itzg/minecraft-server image.
	MinecraftServer struct {
		Players *MinecraftPlayers `json:"players,omitempty" doc:"Who is online; absent while the server is stopped or does not answer"`
		ID      string            `json:"id" doc:"Container identifier"`
		Name    string            `json:"name" doc:"Container name"`
		State   string            `json:"state" doc:"Container state, such as running, paused or exited"`
		Type    string            `json:"type,omitempty" doc:"Server type, such as VANILLA, PAPER or FABRIC"`
		Version string            `json:"version,omitempty" doc:"Minecraft version asked for, such as LATEST or 1.21.4"`
		MOTD    string            `json:"motd,omitempty" doc:"Message shown in the server list of the game"`
		Port    int               `json:"port,omitempty" doc:"Port players connect to on the host; absent when none is published"`
	}

	MinecraftPlayers struct {
		Names  []string `json:"names" doc:"Players online"`
		Online int      `json:"online" doc:"Number of players online"`
		Max    int      `json:"max" doc:"Most players at once"`
	}

	MinecraftServerList struct {
		Servers []MinecraftServer `json:"servers"`
	}

	// MinecraftAccess is who may join a server (the whitelist) and who may run its commands (operators).
	MinecraftAccess struct {
		Whitelist []string `json:"whitelist" doc:"Players allowed to join when the whitelist is on"`
		Operators []string `json:"operators" doc:"Players who may run server commands"`
	}

	MinecraftPlayerInput struct {
		Name string `json:"name" minLength:"2" maxLength:"16" pattern:"^[A-Za-z0-9_]+$" doc:"Minecraft player name"`
	}

	// MinecraftPowerInput stops or restarts a server. With players online it needs confirm: they are disconnected.
	MinecraftPowerInput struct {
		Confirm bool `json:"confirm,omitempty" doc:"Go ahead even with players online"`
	}

	MinecraftLogs struct {
		Lines []string `json:"lines" doc:"Last lines of the server log, oldest first"`
	}

	MinecraftCommandInput struct {
		Command string `json:"command" minLength:"1" maxLength:"256" doc:"Server command, without the leading slash"`
	}

	MinecraftCommandOutput struct {
		Output string `json:"output" doc:"What the server answered"`
	}

	// MinecraftSettings are the settings of server.properties Nestor can change. A setting fixed by the container's
	// configuration (an environment variable of the image) is locked: the server would put it back at start.
	MinecraftSettings struct {
		Values map[string]string `json:"values" doc:"Setting name → value"`
		Locked map[string]string `json:"locked" doc:"Setting name → environment variable that fixes it"`
	}

	MinecraftSettingsInput struct {
		Values map[string]string `json:"values" maxProperties:"20" doc:"Settings to change: name → value"`
	}
)
