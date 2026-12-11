package template

import (
	"context"
	"fmt"
	"uuid"

	"getarcane.dev/arcane/v3/internal/kv"
)

const (
	// CommunityRegistryURL is the public catalogue of ready-to-install apps maintained by the Arcane community.
	CommunityRegistryURL = "https://registry.getarcane.app/registry.json"
	// communityRegistrySeededKey marks that the catalogue was offered once: removed by the user, it stays removed.
	communityRegistrySeededKey = "templates.communityRegistrySeeded"
)

// ensureCommunityRegistry adds the community catalogue once, to a server that has no catalogue yet, so
// "Add an app" lists apps to install in one click from the first start.
func (s *TemplateService) ensureCommunityRegistry(ctx context.Context) error {
	var count int64
	if err := s.db.WithContext(ctx).Model(&TemplateRegistry{}).Count(&count).Error; err != nil {
		return fmt.Errorf("count template registries: %w", err)
	}
	first, err := kv.NewKVService(s.db).CreateIfAbsent(ctx, communityRegistrySeededKey, "true")
	if err != nil {
		return err
	}
	if !first || count > 0 {
		return nil
	}

	registry := &TemplateRegistry{
		Name:        "Catalogue communautaire",
		URL:         CommunityRegistryURL,
		Description: "Applis prêtes à installer en un clic, maintenues par la communauté Arcane.",
		Enabled:     true,
	}
	registry.ID = uuid.New().String()
	if createErr := s.db.WithContext(ctx).Create(registry).Error; createErr != nil {
		return fmt.Errorf("create community registry: %w", createErr)
	}
	s.invalidateRemoteCache()
	return nil
}
