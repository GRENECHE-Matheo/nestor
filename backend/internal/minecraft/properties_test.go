package minecraft

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const sampleProperties = "#Minecraft server properties\n" +
	"motd=Survie \\u00E9t\\u00E9\n" +
	"max-players=10\n" +
	"resource-pack=\n" +
	"pvp=true\n"

func TestReadProperties(t *testing.T) {
	values := readProperties(sampleProperties)
	require.Equal(t, "Survie été", values["motd"])
	require.Equal(t, "10", values["max-players"])
	require.Empty(t, values["resource-pack"])
	require.NotContains(t, values, "#Minecraft server properties")
}

func TestWritePropertiesKeepsTheRest(t *testing.T) {
	written := writeProperties(sampleProperties, map[string]string{
		"motd":          `Été \ ok`,
		"resource-pack": "https://example.com/pack.zip",
		"view-distance": "12",
	})
	require.Contains(t, written, "#Minecraft server properties\n")
	// motd=Été \\ ok, spelt out: accents as \uXXXX, the backslash doubled.
	bs := "\x5c"
	require.Contains(t, written, "motd="+bs+"u00c9t"+bs+"u00e9 "+bs+bs+" ok\n")
	require.Contains(t, written, "resource-pack=https://example.com/pack.zip\n")
	require.Contains(t, written, "max-players=10\n")
	require.Contains(t, written, "view-distance=12\n")
	require.Equal(t, `Été \ ok`, readProperties(written)["motd"])
}

func TestSettingChecks(t *testing.T) {
	require.NoError(t, settings["max-players"].check("20"))
	require.Error(t, settings["max-players"].check("0"))
	require.Error(t, settings["difficulty"].check("insane"))
	require.NoError(t, settings["resource-pack"].check(""))
	require.Error(t, settings["resource-pack"].check("file:///etc/passwd"))
	require.Error(t, settings["resource-pack-sha1"].check("abc"))
	require.Error(t, settings["motd"].check("two\nlines"))
}
