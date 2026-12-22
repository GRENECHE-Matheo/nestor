package upgrade

import (
	"testing"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyImage "github.com/moby/moby/api/types/image"
	"github.com/stretchr/testify/require"
)

func TestOldVersions(t *testing.T) {
	images := []mobyImage.Summary{
		{ID: "oldest", Created: 1},
		{ID: "running", Created: 6, RepoTags: []string{"nestor:latest"}},
		{ID: "named", Created: 2, RepoTags: []string{"nestor:before"}},
		{ID: "used", Created: 3},
		{ID: "old", Created: 4, RepoTags: []string{"<none>:<none>"}},
		{ID: "previous", Created: 5},
		{ID: "newer", Created: 7},
	}
	containers := []mobyContainer.Summary{{ImageID: "running"}, {ImageID: "used"}}

	require.Equal(t, []string{"old", "oldest"}, oldVersions(images, containers, "running"))
	require.Empty(t, oldVersions(images, containers, "built here"))
	require.Empty(t, oldVersions(images[:2], containers, "running"))
	require.Empty(t, oldVersions(images[:1], containers, "oldest"))
}
