package types

import "time"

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

	// MinecraftPack is a resource pack Nestor keeps for a server.
	MinecraftPack struct {
		UploadedAt time.Time `json:"uploadedAt" doc:"When it was added"`
		Name       string    `json:"name" doc:"Name of the file that was added"`
		SHA1       string    `json:"sha1" doc:"SHA-1 hash the game checks"`
		Size       int64     `json:"size" doc:"Size in bytes"`
	}

	// MinecraftPackState is the pack a server offers its players, and where they download it from.
	MinecraftPackState struct {
		Pack             *MinecraftPack `json:"pack,omitempty" doc:"The pack Nestor keeps for this server, if it offers that one"`
		URL              string         `json:"url,omitempty" doc:"Address of the pack the server offers, whoever set it"`
		Address          string         `json:"address" doc:"Address of Nestor the players' game downloads packs from"`
		Project          string         `json:"project,omitempty" doc:"Compose project the server comes from, when the pack is set in its configuration"`
		Manager          string         `json:"manager,omitempty" enum:",portainer" doc:"Tool that keeps that configuration, when Nestor recognises it"`
		Variables        []string       `json:"variables,omitempty" doc:"Lines of the configuration that set the pack"`
		Required         bool           `json:"required" doc:"Whether players must accept the pack to join"`
		ManagedElsewhere bool           `json:"managedElsewhere" doc:"Whether the pack is set in the container's configuration, so Nestor leaves it"`
		FromInternet     bool           `json:"fromInternet" doc:"Whether that address can be reached from the Internet"`
	}
)
