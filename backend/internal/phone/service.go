// Package phone links phones to an account. A linked phone keeps a key of its own, which opens only the few routes meant
// for it and never more than its owner may do.
package phone

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"getarcane.dev/arcane/v3/internal/apikey"
	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/internal/project"
	"getarcane.dev/arcane/v3/internal/role"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/linkcode"
	"getarcane.dev/types/v3"
)

type PhoneService struct {
	apiKeys  *apikey.ApiKeyService
	roles    *role.RoleService
	projects *project.Module
	// linkCodes each carry the user who asked for the code: the phone is linked to them.
	linkCodes linkcode.Codes[string]
}

var (
	errBadLinkCode  = common.Classify(common.ErrValidation, errors.New("this code is wrong or expired: ask Nestor for a new one"))
	errTooManyCodes = common.Classify(common.ErrUnavailable, errors.New("too many wrong codes: wait a minute, then try again"))
	errNoPhone      = common.Classify(common.ErrNotFound, errors.New("this phone is not linked"))
	errNoName       = common.Classify(common.ErrValidation, errors.New("the phone needs a name"))
)

func NewPhoneService(apiKeys *apikey.ApiKeyService, roles *role.RoleService, projects *project.Module) *PhoneService {
	return &PhoneService{apiKeys: apiKeys, roles: roles, projects: projects}
}

// List returns the phones of a user, the last linked first.
func (s *PhoneService) List(ctx context.Context, ownerID string) ([]types.Phone, error) {
	keys, err := s.apiKeys.ListPhoneKeys(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	phones := make([]types.Phone, 0, len(keys))
	for _, key := range keys {
		phones = append(phones, types.Phone{ID: key.ID, Name: key.Name, LinkedAt: key.CreatedAt, SeenAt: key.LastUsedAt})
	}
	return phones, nil
}

// CreateLinkCode makes a one-time code that links a phone to a user.
func (s *PhoneService) CreateLinkCode(ownerID string) (types.LinkCode, error) {
	code, expiresAt, err := s.linkCodes.New(ownerID)
	if err != nil {
		return types.LinkCode{}, err
	}
	return types.LinkCode{Code: code, ExpiresAt: expiresAt}, nil
}

// Link spends a one-time code and gives the phone its key, once.
func (s *PhoneService) Link(ctx context.Context, input types.PhoneLinkInput) (types.PhoneLink, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return types.PhoneLink{}, errNoName
	}
	ownerID, err := s.linkCodes.Use(middleware.GetRemoteAddrFromContext(ctx), input.Code)
	if errors.Is(err, linkcode.ErrTooManyFailures) {
		return types.PhoneLink{}, errTooManyCodes
	}
	if err != nil {
		return types.PhoneLink{}, errBadLinkCode
	}
	key, err := s.apiKeys.CreatePhoneApiKey(ctx, ownerID, name)
	if err != nil {
		return types.PhoneLink{}, err
	}
	slog.InfoContext(ctx, "Phone linked", "phoneId", key.ID, "userId", ownerID)
	return types.PhoneLink{ID: key.ID, Key: key.Key}, nil
}

// Unlink removes one of a user's phones: its key stops working at once.
func (s *PhoneService) Unlink(ctx context.Context, ownerID, phoneID string) error {
	if _, err := s.find(ctx, ownerID, phoneID); err != nil {
		return err
	}
	if err := s.apiKeys.DeleteApiKey(ctx, phoneID); err != nil {
		return err
	}
	slog.InfoContext(ctx, "Phone unlinked", "phoneId", phoneID, "userId", ownerID)
	return nil
}

// Access tells a phone its name, its owner, what it may do and how the owner arranged the home page, without the
// owner's notes or the place of their weather.
func (s *PhoneService) Access(ctx context.Context, owner *types.Actor, phoneID string, permissions *authz.PermissionSet) (types.PhoneAccess, error) {
	phone, err := s.find(ctx, owner.ID, phoneID)
	if err != nil {
		return types.PhoneAccess{}, err
	}
	access := types.PhoneAccess{Name: phone.Name, Owner: owner.Username, Permissions: []string{}}
	if owner.DisplayName != nil && *owner.DisplayName != "" {
		access.Owner = *owner.DisplayName
	}
	for _, permission := range authz.PhonePermissions() {
		if permissions.Allows(permission, types.LocalDockerEnvironmentID) {
			access.Permissions = append(access.Permissions, permission)
		}
	}
	if board := owner.Preferences.HomeBoard; board != nil {
		access.Home = &types.HomeBoard{Apps: board.Apps, Sections: board.Sections, ShowAll: board.ShowAll}
	}
	return access, nil
}

// Alerts returns what needs attention on the server, when the owner of the phone may see it. The measures they come from
// stay out of reach of the phone.
func (s *PhoneService) Alerts(ctx context.Context, ownerID string) ([]types.UsageAlert, error) {
	owner, err := s.roles.ResolvePermissions(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	for _, permission := range []string{authz.PermProjectsList, authz.PermContainersRead} {
		if !owner.Allows(permission, types.LocalDockerEnvironmentID) {
			return []types.UsageAlert{}, nil
		}
	}
	return s.projects.UsageAlerts(ctx)
}

func (s *PhoneService) find(ctx context.Context, ownerID, phoneID string) (types.Phone, error) {
	phones, err := s.List(ctx, ownerID)
	if err != nil {
		return types.Phone{}, err
	}
	i := slices.IndexFunc(phones, func(phone types.Phone) bool { return phone.ID == phoneID })
	if i < 0 {
		return types.Phone{}, errNoPhone
	}
	return phones[i], nil
}
