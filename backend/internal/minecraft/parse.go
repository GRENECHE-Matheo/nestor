package minecraft

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

var (
	// "There are 2 of a max of 20 players online: Alex, Steve" (vanilla, Paper and Fabric alike).
	playersLine = regexp.MustCompile(`There are (\d+) of a max(?: of)? (\d+) players online:?(.*)`)
	// "There are 4 whitelisted player(s): Alex, Steve" or "There are no whitelisted players".
	whitelistLine = regexp.MustCompile(`There (?:are|is) \d+ whitelisted players?(?:\(s\))?:(.*)`)
	// Minecraft colour codes, which some server types add to their answers.
	colourCodes = regexp.MustCompile(`§.`)
	playerName  = regexp.MustCompile(`^[A-Za-z0-9_]{2,16}$`)
)

// parsePlayers reads the answer of the "list" command.
func parsePlayers(output string) (online, maxPlayers int, names []string, ok bool) {
	match := playersLine.FindStringSubmatch(colourCodes.ReplaceAllString(output, ""))
	if match == nil {
		return 0, 0, nil, false
	}
	online, _ = strconv.Atoi(match[1])
	maxPlayers, _ = strconv.Atoi(match[2])
	return online, maxPlayers, splitNames(match[3]), true
}

// parseWhitelist reads the answer of the "whitelist list" command.
func parseWhitelist(output string) []string {
	match := whitelistLine.FindStringSubmatch(colourCodes.ReplaceAllString(output, ""))
	if match == nil {
		return []string{}
	}
	return splitNames(match[1])
}

// parseOperators reads ops.json, the list the server keeps of its operators.
func parseOperators(content string) []string {
	var entries []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(content), &entries); err != nil {
		return []string{}
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Name != "" {
			names = append(names, entry.Name)
		}
	}
	return names
}

func splitNames(list string) []string {
	names := []string{}
	for name := range strings.SplitSeq(list, ",") {
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// validPlayerName keeps commands sent to the server to a plain player name.
func validPlayerName(name string) bool {
	return playerName.MatchString(name)
}
