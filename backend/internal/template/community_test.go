package template

import (
	"testing"

	"github.com/stretchr/testify/require"

	"kit.getarcane.app/cache"

	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/arcane/v3/internal/kv"
)

func communityTestService(db *database.DB) *TemplateService {
	return &TemplateService{
		db:                db,
		remoteCache:       &cache.Cache[uint64, []ComposeTemplate]{Capacity: 1},
		registryFetchMeta: map[string]*registryFetchMeta{},
		registryErrors:    map[string]string{},
	}
}

func TestEnsureCommunityRegistryOnce(t *testing.T) {
	db := setupTemplateServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&kv.KVEntry{}))
	service := communityTestService(db)

	require.NoError(t, service.ensureCommunityRegistry(t.Context()))
	var registries []TemplateRegistry
	require.NoError(t, db.Find(&registries).Error)
	require.Len(t, registries, 1)
	require.Equal(t, CommunityRegistryURL, registries[0].URL)
	require.True(t, registries[0].Enabled)

	// Started again: no second copy.
	require.NoError(t, service.ensureCommunityRegistry(t.Context()))
	var count int64
	require.NoError(t, db.Model(&TemplateRegistry{}).Count(&count).Error)
	require.EqualValues(t, 1, count)

	// Removed by the user: it does not come back.
	require.NoError(t, db.Delete(&registries[0]).Error)
	require.NoError(t, service.ensureCommunityRegistry(t.Context()))
	require.NoError(t, db.Model(&TemplateRegistry{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestEnsureCommunityRegistryKeepsExistingCatalogues(t *testing.T) {
	db := setupTemplateServiceTestDB(t)
	require.NoError(t, db.AutoMigrate(&kv.KVEntry{}))
	own := &TemplateRegistry{Name: "Mine", URL: "https://example.com/registry.json", Enabled: true}
	own.ID = "mine"
	require.NoError(t, db.Create(own).Error)
	service := communityTestService(db)

	require.NoError(t, service.ensureCommunityRegistry(t.Context()))
	var registries []TemplateRegistry
	require.NoError(t, db.Find(&registries).Error)
	require.Len(t, registries, 1)
	require.Equal(t, "mine", registries[0].ID)
}
