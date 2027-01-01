package template

import (
	"context"
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"uuid"

	"golang.org/x/text/unicode/norm"

	"getarcane.dev/arcane/v3/internal/kv"
)

// communityApp is what Nestor says about an app of the community catalogue, which describes them in English only
// and for people who know them already.
type communityApp struct {
	Website *string           `json:"website"`
	About   map[string]string `json:"about"`
}

const (
	// CommunityRegistryURL is the public catalogue of ready-to-install apps maintained by the Arcane community.
	CommunityRegistryURL = "https://registry.getarcane.app/registry.json"
	// communityRegistrySeededKey marks that the catalogue was offered once: removed by the user, it stays removed.
	communityRegistrySeededKey = "templates.communityRegistrySeeded"
)

//go:embed community.json
var communityAppList []byte

// communityApps lists the apps of the community catalogue by the name they have there.
func communityApps() (map[string]communityApp, error) {
	var apps map[string]communityApp
	if err := json.Unmarshal(communityAppList, &apps); err != nil {
		return nil, fmt.Errorf("read community apps: %w", err)
	}
	return apps, nil
}

// aboutSearchText is what an app does in every language, with and without accents: people leave them out.
func aboutSearchText(about map[string]string) string {
	text := strings.ReplaceAll(strings.Join(slices.Sorted(maps.Values(about)), " "), "’", "'")
	plain := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFD.String(text))
	return text + " " + plain
}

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
