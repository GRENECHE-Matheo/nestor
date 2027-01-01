package phone

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	PhoneHandler struct {
		service *PhoneService
	}

	PhoneIDInput struct {
		ID string `path:"id" doc:"Phone identifier"`
	}

	LinkPhoneInput struct {
		Body types.PhoneLinkInput
	}
)

// requireSession returns the signed-in person. Only a session sets a session ID, so keys stop here, on top of the
// BearerAuth-only security of these routes.
func requireSession(ctx context.Context) (*types.Actor, error) {
	if _, ok := middleware.GetCurrentSessionIDFromContext(ctx); !ok {
		return nil, huma.Error403Forbidden("linked phones are managed from a signed-in browser")
	}
	return handlerutil.RequireUser(ctx)
}

func (h *PhoneHandler) ListPhones(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.PhoneList], error) {
	owner, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	phones, err := h.service.List(ctx, owner.ID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.PhoneList]{
		Body: types.ApiResponse[types.PhoneList]{Success: true, Data: types.PhoneList{Phones: phones}},
	}, nil
}

func (h *PhoneHandler) CreateLinkCode(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.LinkCode], error) {
	owner, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	code, err := h.service.CreateLinkCode(owner.ID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.LinkCode]{Body: types.ApiResponse[types.LinkCode]{Success: true, Data: code}}, nil
}

func (h *PhoneHandler) UnlinkPhone(ctx context.Context, input *PhoneIDInput) (*handlerutil.Out[types.MessageResponse], error) {
	owner, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	return h.unlink(ctx, owner.ID, input.ID)
}

func (h *PhoneHandler) LinkPhone(ctx context.Context, input *LinkPhoneInput) (*handlerutil.Out[types.PhoneLink], error) {
	link, err := h.service.Link(ctx, input.Body)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.PhoneLink]{Body: types.ApiResponse[types.PhoneLink]{Success: true, Data: link}}, nil
}

func (h *PhoneHandler) CurrentPhone(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.PhoneAccess], error) {
	owner, err := handlerutil.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	permissions, _ := middleware.PermissionsFromContext(ctx)
	access, err := h.service.Access(ctx, owner, currentKeyID(ctx), permissions)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.PhoneAccess]{Body: types.ApiResponse[types.PhoneAccess]{Success: true, Data: access}}, nil
}

func (h *PhoneHandler) CurrentAlerts(ctx context.Context, _ *struct{}) (*handlerutil.Out[[]types.UsageAlert], error) {
	owner, err := handlerutil.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	alerts, err := h.service.Alerts(ctx, owner.ID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[[]types.UsageAlert]{Body: types.ApiResponse[[]types.UsageAlert]{Success: true, Data: alerts}}, nil
}

func (h *PhoneHandler) UnlinkCurrentPhone(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.MessageResponse], error) {
	owner, err := handlerutil.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	return h.unlink(ctx, owner.ID, currentKeyID(ctx))
}

func (h *PhoneHandler) unlink(ctx context.Context, ownerID, phoneID string) (*handlerutil.Out[types.MessageResponse], error) {
	if err := h.service.Unlink(ctx, ownerID, phoneID); err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MessageResponse]{
		Body: types.ApiResponse[types.MessageResponse]{Success: true, Data: types.MessageResponse{Message: "Phone unlinked"}},
	}, nil
}

// currentKeyID is the key the request came with, empty for a signed-in browser.
func currentKeyID(ctx context.Context) string {
	id, _ := ctx.Value(middleware.ContextKeyApiKeyID).(string)
	return id
}
