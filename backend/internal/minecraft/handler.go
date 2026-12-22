package minecraft

import (
	"context"
	"mime/multipart"

	"github.com/danielgtaylor/huma/v2"

	"getarcane.dev/arcane/v3/internal/middleware"
	"getarcane.dev/arcane/v3/pkg/authz"
	"getarcane.dev/arcane/v3/pkg/handlerutil"
	"getarcane.dev/types/v3"
)

type (
	MinecraftHandler struct {
		service *MinecraftService
	}

	ServerIDInput struct {
		ID string `path:"id" doc:"Container identifier of the server"`
	}

	PlayerInput struct {
		ID   string `path:"id" doc:"Container identifier of the server"`
		Body types.MinecraftPlayerInput
	}

	PowerInput struct {
		ID   string `path:"id" doc:"Container identifier of the server"`
		Body types.MinecraftPowerInput
	}

	LogsInput struct {
		ID    string `path:"id" doc:"Container identifier of the server"`
		Lines int    `query:"lines" default:"200" minimum:"1" maximum:"500" doc:"How many of the last lines"`
	}

	CommandInput struct {
		ID   string `path:"id" doc:"Container identifier of the server"`
		Body types.MinecraftCommandInput
	}

	SettingsInput struct {
		Body types.MinecraftSettingsInput
		ID   string `path:"id" doc:"Container identifier of the server"`
	}

	UploadPackInput struct {
		RawBody multipart.Form `contentType:"multipart/form-data"`
		ID      string         `path:"id" doc:"Container identifier of the server"`
	}

	PackSharingInput struct {
		Body types.MinecraftPackSharingInput
	}

	PackFileInput struct {
		File string `path:"file" doc:"Pack file name"`
	}

	PlayerPathInput struct {
		ID   string `path:"id" doc:"Container identifier of the server"`
		Name string `path:"name" minLength:"2" maxLength:"16" pattern:"^[A-Za-z0-9_]+$" doc:"Minecraft player name"`
	}
)

func (h *MinecraftHandler) ListServers(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.MinecraftServerList], error) {
	servers, err := h.service.List(ctx)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftServerList]{
		Body: types.ApiResponse[types.MinecraftServerList]{Success: true, Data: types.MinecraftServerList{Servers: servers}},
	}, nil
}

func (h *MinecraftHandler) GetAccess(ctx context.Context, input *ServerIDInput) (*handlerutil.Out[types.MinecraftAccess], error) {
	access, err := h.service.Access(ctx, input.ID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftAccess]{Body: types.ApiResponse[types.MinecraftAccess]{Success: true, Data: access}}, nil
}

func (h *MinecraftHandler) AddToWhitelist(ctx context.Context, input *PlayerInput) (*handlerutil.Out[types.MessageResponse], error) {
	return done(h.service.SetWhitelisted(ctx, input.ID, input.Body.Name, true), "Player added to the whitelist")
}

func (h *MinecraftHandler) RemoveFromWhitelist(ctx context.Context, input *PlayerPathInput) (*handlerutil.Out[types.MessageResponse], error) {
	return done(h.service.SetWhitelisted(ctx, input.ID, input.Name, false), "Player removed from the whitelist")
}

func (h *MinecraftHandler) AddOperator(ctx context.Context, input *PlayerInput) (*handlerutil.Out[types.MessageResponse], error) {
	return done(h.service.SetOperator(ctx, input.ID, input.Body.Name, true), "Player made an operator")
}

func (h *MinecraftHandler) RemoveOperator(ctx context.Context, input *PlayerPathInput) (*handlerutil.Out[types.MessageResponse], error) {
	return done(h.service.SetOperator(ctx, input.ID, input.Name, false), "Operator rights taken back")
}

func done(err error, message string) (*handlerutil.Out[types.MessageResponse], error) {
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MessageResponse]{
		Body: types.ApiResponse[types.MessageResponse]{Success: true, Data: types.MessageResponse{Message: message}},
	}, nil
}

func (h *MinecraftHandler) GetServer(ctx context.Context, input *ServerIDInput) (*handlerutil.Out[types.MinecraftServer], error) {
	server, err := h.service.Get(ctx, input.ID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftServer]{Body: types.ApiResponse[types.MinecraftServer]{Success: true, Data: server}}, nil
}

func (h *MinecraftHandler) power(ctx context.Context, id, action string, confirm bool, message string) (*handlerutil.Out[types.MessageResponse], error) {
	return done(h.service.Power(ctx, handlerutil.CurrentActor(ctx), id, action, confirm), message)
}

func (h *MinecraftHandler) Start(ctx context.Context, input *ServerIDInput) (*handlerutil.Out[types.MessageResponse], error) {
	return h.power(ctx, input.ID, "start", false, "Server starting")
}

func (h *MinecraftHandler) Stop(ctx context.Context, input *PowerInput) (*handlerutil.Out[types.MessageResponse], error) {
	return h.power(ctx, input.ID, "stop", input.Body.Confirm, "Server stopped")
}

func (h *MinecraftHandler) Restart(ctx context.Context, input *PowerInput) (*handlerutil.Out[types.MessageResponse], error) {
	return h.power(ctx, input.ID, "restart", input.Body.Confirm, "Server restarting")
}

func (h *MinecraftHandler) Resume(ctx context.Context, input *ServerIDInput) (*handlerutil.Out[types.MessageResponse], error) {
	return h.power(ctx, input.ID, "resume", false, "Server resumed")
}

func (h *MinecraftHandler) GetLogs(ctx context.Context, input *LogsInput) (*handlerutil.Out[types.MinecraftLogs], error) {
	lines, err := h.service.Logs(ctx, input.ID, input.Lines)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftLogs]{Body: types.ApiResponse[types.MinecraftLogs]{Success: true, Data: types.MinecraftLogs{Lines: lines}}}, nil
}

func (h *MinecraftHandler) RunCommand(ctx context.Context, input *CommandInput) (*handlerutil.Out[types.MinecraftCommandOutput], error) {
	output, err := h.service.Command(ctx, input.ID, input.Body.Command)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftCommandOutput]{
		Body: types.ApiResponse[types.MinecraftCommandOutput]{Success: true, Data: types.MinecraftCommandOutput{Output: output}},
	}, nil
}

func (h *MinecraftHandler) GetSettings(ctx context.Context, input *ServerIDInput) (*handlerutil.Out[types.MinecraftSettings], error) {
	settings, err := h.service.Settings(ctx, input.ID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftSettings]{Body: types.ApiResponse[types.MinecraftSettings]{Success: true, Data: settings}}, nil
}

func (h *MinecraftHandler) SaveSettings(ctx context.Context, input *SettingsInput) (*handlerutil.Out[types.MinecraftSettings], error) {
	settings, err := h.service.SaveSettings(ctx, input.ID, input.Body.Values)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftSettings]{Body: types.ApiResponse[types.MinecraftSettings]{Success: true, Data: settings}}, nil
}

func (h *MinecraftHandler) DownloadBackup(ctx context.Context, input *ServerIDInput) (*huma.StreamResponse, error) {
	reader, filename, err := h.service.Backup(ctx, input.ID)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return handlerutil.DownloadResponse(reader, -1, filename), nil
}

func (h *MinecraftHandler) GetPack(ctx context.Context, input *ServerIDInput) (*handlerutil.Out[types.MinecraftPackState], error) {
	return packOut(h.service.Pack(ctx, input.ID))
}

func (h *MinecraftHandler) UploadPack(ctx context.Context, input *UploadPackInput) (*handlerutil.Out[types.MinecraftPackState], error) {
	files := input.RawBody.File["file"]
	if len(files) == 0 {
		return nil, huma.Error400BadRequest("no file uploaded; include a 'file' field in the multipart form")
	}
	file, err := files[0].Open()
	if err != nil {
		return nil, huma.Error500InternalServerError("failed to read the uploaded file")
	}
	defer func() { _ = file.Close() }()
	return packOut(h.service.UploadPack(ctx, input.ID, files[0].Filename, file))
}

func (h *MinecraftHandler) RemovePack(ctx context.Context, input *ServerIDInput) (*handlerutil.Out[types.MinecraftPackState], error) {
	return packOut(h.service.RemovePack(ctx, input.ID))
}

// DownloadPack gives a pack to the players' game: no account, and nothing but the packs Nestor keeps.
func (h *MinecraftHandler) DownloadPack(_ context.Context, input *PackFileInput) (*huma.StreamResponse, error) {
	file, size, err := OpenPack(input.File)
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return handlerutil.DownloadResponse(file, size, input.File), nil
}

func (h *MinecraftHandler) GetPackSharing(ctx context.Context, _ *struct{}) (*handlerutil.Out[types.MinecraftPackSharing], error) {
	return sharingOut(h.service.PackSharing(ctx))
}

func (h *MinecraftHandler) SetPackSharing(ctx context.Context, input *PackSharingInput) (*handlerutil.Out[types.MinecraftPackSharing], error) {
	permissions, _ := middleware.PermissionsFromContext(ctx)
	required := []string{authz.PermContainersUpdate}
	if input.Body.StopOther {
		required = append(required, authz.PermContainersStop)
	}
	for _, perm := range required {
		if !permissions.AllowsRoute(perm, "") {
			return nil, huma.Error403Forbidden("permission denied: " + perm)
		}
	}
	return sharingOut(h.service.SetPackSharing(ctx, handlerutil.CurrentActor(ctx), input.Body))
}

func sharingOut(sharing types.MinecraftPackSharing, err error) (*handlerutil.Out[types.MinecraftPackSharing], error) {
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftPackSharing]{Body: types.ApiResponse[types.MinecraftPackSharing]{Success: true, Data: sharing}}, nil
}

func packOut(state types.MinecraftPackState, err error) (*handlerutil.Out[types.MinecraftPackState], error) {
	if err != nil {
		return nil, handlerutil.APIError(err)
	}
	return &handlerutil.Out[types.MinecraftPackState]{Body: types.ApiResponse[types.MinecraftPackState]{Success: true, Data: state}}, nil
}
