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

	// MinecraftPackSharing is how Nestor offers the packs to players on the Internet: on a port of their own that serves
	// the packs and nothing else.
	MinecraftPackSharing struct {
		Address          string `json:"address" doc:"Public address of the home network (a name or an IP address), as players on the Internet reach it"`
		SuggestedAddress string `json:"suggestedAddress,omitempty" doc:"Public address a server's configuration already gives its pack"`
		PortTakenBy      string `json:"portTakenBy,omitempty" doc:"Running container that already publishes the port"`
		LocalAddress     string `json:"localAddress,omitempty" doc:"Address of this server on the home network, where the box sends the port"`
		Port             int    `json:"port" doc:"Port of the packs"`
		SuggestedPort    int    `json:"suggestedPort,omitempty" doc:"Port a server's configuration already gives its pack"`
		Enabled          bool   `json:"enabled" doc:"Whether the packs are shared on the Internet"`
		Running          bool   `json:"running" doc:"Whether they are served right now"`
		Available        bool   `json:"available" doc:"Whether Nestor can share them: it runs in Docker"`
	}

	MinecraftPackSharingInput struct {
		Address   string `json:"address" maxLength:"300" doc:"Public address of the home network (a name or an IP address)"`
		Port      int    `json:"port,omitempty" minimum:"0" maximum:"65535" doc:"Port of the packs (8091 when left out)"`
		Enabled   bool   `json:"enabled" doc:"Share the packs on the Internet"`
		StopOther bool   `json:"stopOther,omitempty" doc:"Stop the container that already publishes the port; it is kept"`
	}
)
