package minecraft

import (
	"archive/zip"
	"cmp"
	"context"
	"crypto/sha1" //nolint:gosec // Minecraft identifies resource packs by their SHA-1; it is not used for security.
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	mobyContainer "github.com/moby/moby/api/types/container"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/pkg/packserver"
	"getarcane.dev/types/v3"
)

// Resource packs: Nestor keeps the pack of a server in its data folder and offers it to the players at a public address
// that serves nothing but the packs, then sets the server's resource-pack and its SHA-1.

// packInfo is what Nestor remembers of the pack it keeps for a server, next to the file.
type packInfo struct {
	UploadedAt time.Time `json:"uploadedAt"`
	Name       string    `json:"name"`
	File       string    `json:"file"`
	SHA1       string    `json:"sha1"`
	Size       int64     `json:"size"`
}

const (
	packsDir = "data/minecraft-packs"
	// maxPackBytes is what the game accepts for a server resource pack.
	maxPackBytes = 250 << 20
	// PackRoute is where the players' game downloads the packs, without an account.
	PackRoute = "/api/minecraft/packs/"
)

var (
	errPackTooBig     = common.Classify(common.ErrValidation, errors.New("a resource pack is at most 250 MB"))
	errNotAPack       = common.Classify(common.ErrValidation, errors.New("not a resource pack: its .zip has no pack.mcmeta at the top"))
	errPackElsewhere  = common.Classify(common.ErrConflict, errors.New("the pack of this server is set in its configuration (RESOURCE_PACK)"))
	errPackNotFound   = common.Classify(common.ErrNotFound, errors.New("resource pack not found"))
	errNoPackToRemove = common.Classify(common.ErrNotFound, errors.New("this server has no pack from Nestor"))
)

// packPrefix names a server's pack files after its container's name, which stays when the container is made again (an
// update, or Nestor taking the server over).
func packPrefix(name string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimPrefix(name, "/"))))
	return hex.EncodeToString(sum[:])[:12]
}

// packPrefixes are the names a server's pack files may have: after its name, or after its container identifier as
// Nestor 0.4.3 and 0.4.4 named them.
func packPrefixes(inspected mobyContainer.InspectResponse) []string {
	return []string{packPrefix(inspected.Name), strings.ToLower(inspected.ID[:min(12, len(inspected.ID))])}
}

// packOrigin is where the players' game downloads the packs from: the packs' own port when they are shared on the
// Internet, Nestor otherwise.
func (s *MinecraftService) packOrigin(ctx context.Context) string {
	if sharing, err := s.loadSharing(ctx); err == nil && sharing.Enabled && sharing.Address != "" {
		return sharing.base()
	}
	if s.appURL == nil {
		return ""
	}
	return strings.TrimRight(s.appURL(), "/")
}

// packBase is the start of a pack's address, before its file name.
func (s *MinecraftService) packBase(ctx context.Context) string {
	if sharing, err := s.loadSharing(ctx); err == nil && sharing.Enabled && sharing.Address != "" {
		return sharing.base()
	}
	return s.packOrigin(ctx) + strings.TrimRight(PackRoute, "/")
}

// reachableFromInternet tells whether an address can be reached outside the home network: not a private address.
func reachableFromInternet(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := u.Hostname()
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".home") {
		return false
	}
	ip := net.ParseIP(host)
	return ip == nil || (!ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast())
}

func readPackInfo(inspected mobyContainer.InspectResponse) (packInfo, bool) {
	for _, prefix := range packPrefixes(inspected) {
		raw, err := os.ReadFile(filepath.Join(packsDir, prefix+".json"))
		if err != nil {
			continue
		}
		var info packInfo
		if json.Unmarshal(raw, &info) == nil && packserver.ValidName(info.File) {
			return info, true
		}
	}
	return packInfo{}, false
}

// Pack tells what pack a server offers, who sets it, and from where players download it.
func (s *MinecraftService) Pack(ctx context.Context, id string) (types.MinecraftPackState, error) {
	inspected, err := s.server(ctx, id)
	if err != nil {
		return types.MinecraftPackState{}, err
	}
	state := types.MinecraftPackState{Address: s.packOrigin(ctx)}
	state.FromInternet = reachableFromInternet(state.Address)
	values := envMap(inspected.Config.Env)
	if pack := strings.TrimSpace(values["RESOURCE_PACK"]); pack != "" {
		state.ManagedElsewhere = true
		state.URL = pack
		state.Required = strings.EqualFold(values["RESOURCE_PACK_ENFORCE"], "true")
		// Says which lines to take out, and where, so the pack can be handed to Nestor.
		for _, variable := range []string{"RESOURCE_PACK", "RESOURCE_PACK_SHA1", "RESOURCE_PACK_ENFORCE"} {
			if _, set := values[variable]; set {
				state.Variables = append(state.Variables, variable)
			}
		}
		labels := inspected.Config.Labels
		state.Project = labels["com.docker.compose.project"]
		if strings.Contains(strings.ToLower(labels["com.docker.compose.project.config_files"]), "portainer") {
			state.Manager = "portainer"
		}
		return state, nil
	}
	content, _, readErr := s.readProperties(ctx, id)
	if readErr == nil {
		properties := readProperties(string(content))
		state.URL = properties["resource-pack"]
		state.Required = properties["require-resource-pack"] == "true"
	}
	if info, ok := readPackInfo(inspected); ok && strings.HasSuffix(state.URL, "/"+info.File) {
		state.Pack = &types.MinecraftPack{Name: info.Name, Size: info.Size, SHA1: info.SHA1, UploadedAt: info.UploadedAt}
	}
	return state, nil
}

// UploadPack keeps a resource pack for a server and offers it to its players: it applies at the next start.
func (s *MinecraftService) UploadPack(ctx context.Context, id, name string, file io.Reader) (types.MinecraftPackState, error) {
	inspected, err := s.server(ctx, id)
	if err != nil {
		return types.MinecraftPackState{}, err
	}
	if strings.TrimSpace(envMap(inspected.Config.Env)["RESOURCE_PACK"]) != "" {
		return types.MinecraftPackState{}, errPackElsewhere
	}
	if inspected.State != nil && inspected.State.Paused {
		return types.MinecraftPackState{}, errPaused
	}
	info, err := keepPack(inspected.Name, inspected.ID, name, file)
	if err != nil {
		return types.MinecraftPackState{}, err
	}
	if _, err = s.writeSettings(ctx, id, map[string]string{
		"resource-pack":      s.packBase(ctx) + "/" + info.File,
		"resource-pack-sha1": info.SHA1,
	}); err != nil {
		return types.MinecraftPackState{}, err
	}
	return s.Pack(ctx, id)
}

// AdoptPack keeps the pack a server offered from elsewhere and writes it to the server's settings, through a container
// that sees the server's files (stopped or not): Nestor does it when it takes the server over, so the server offers the
// same pack from Nestor at its next start. serverName is the name the server's container keeps.
func (s *MinecraftService) AdoptPack(ctx context.Context, containerID, serverName, name string, file io.Reader, required bool) error {
	info, err := keepPack(serverName, "", name, file)
	if err != nil {
		return err
	}
	_, err = s.writeSettings(ctx, containerID, map[string]string{
		"resource-pack":         s.packBase(ctx) + "/" + info.File,
		"resource-pack-sha1":    info.SHA1,
		"require-resource-pack": strconv.FormatBool(required),
	})
	return err
}

// keepPack checks and stores a resource pack for a server, named after the server's container, in place of its former
// pack.
func keepPack(serverName, legacyID, name string, file io.Reader) (packInfo, error) {
	if err := os.MkdirAll(packsDir, 0o755); err != nil {
		return packInfo{}, fmt.Errorf("prepare the packs folder: %w", err)
	}
	upload, err := os.CreateTemp(packsDir, ".upload-*")
	if err != nil {
		return packInfo{}, fmt.Errorf("receive the pack: %w", err)
	}
	defer func() { _ = os.Remove(upload.Name()) }()
	hash := sha1.New() //nolint:gosec // See the import.
	size, err := io.Copy(io.MultiWriter(upload, hash), io.LimitReader(file, maxPackBytes+1))
	closeErr := upload.Close()
	if err = cmp.Or(err, closeErr); err != nil {
		return packInfo{}, fmt.Errorf("receive the pack: %w", err)
	}
	if size > maxPackBytes {
		return packInfo{}, errPackTooBig
	}
	if !isResourcePack(upload.Name()) {
		return packInfo{}, errNotAPack
	}

	sum := hex.EncodeToString(hash.Sum(nil))
	prefix := packPrefix(serverName)
	info := packInfo{
		Name:       packName(name),
		File:       prefix + "-" + sum[:12] + ".zip",
		SHA1:       sum,
		Size:       size,
		UploadedAt: time.Now().UTC(),
	}
	if err = os.Rename(upload.Name(), filepath.Join(packsDir, info.File)); err != nil {
		return packInfo{}, fmt.Errorf("keep the pack: %w", err)
	}
	_ = os.Chmod(filepath.Join(packsDir, info.File), 0o644)
	raw, _ := json.Marshal(info)
	if err = os.WriteFile(filepath.Join(packsDir, prefix+".json"), raw, 0o644); err != nil {
		return packInfo{}, fmt.Errorf("keep the pack: %w", err)
	}
	removeOldPacks(prefix, info.File)
	if legacyID != "" {
		legacy := strings.ToLower(legacyID[:min(12, len(legacyID))])
		removeOldPacks(legacy, "")
		_ = os.Remove(filepath.Join(packsDir, legacy+".json"))
	}
	return info, nil
}

// RemovePack stops offering the server's pack and deletes it.
func (s *MinecraftService) RemovePack(ctx context.Context, id string) (types.MinecraftPackState, error) {
	inspected, err := s.server(ctx, id)
	if err != nil {
		return types.MinecraftPackState{}, err
	}
	if _, ok := readPackInfo(inspected); !ok {
		return types.MinecraftPackState{}, errNoPackToRemove
	}
	if _, err = s.writeSettings(ctx, id, map[string]string{"resource-pack": "", "resource-pack-sha1": ""}); err != nil {
		return types.MinecraftPackState{}, err
	}
	for _, prefix := range packPrefixes(inspected) {
		removeOldPacks(prefix, "")
		_ = os.Remove(filepath.Join(packsDir, prefix+".json"))
	}
	return s.Pack(ctx, id)
}

// OpenPack opens a pack file for the players' game; only the packs Nestor keeps can be read.
func OpenPack(name string) (*os.File, int64, error) {
	if !packserver.ValidName(name) {
		return nil, 0, errPackNotFound
	}
	file, err := os.Open(filepath.Join(packsDir, name))
	if err != nil {
		return nil, 0, errPackNotFound
	}
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		_ = file.Close()
		return nil, 0, errPackNotFound
	}
	return file, stat.Size(), nil
}

// isResourcePack tells whether a .zip is a resource pack: the game wants its pack.mcmeta at the top.
func isResourcePack(path string) bool {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer func() { _ = archive.Close() }()
	for _, entry := range archive.File {
		if entry.Name == "pack.mcmeta" {
			return true
		}
	}
	return false
}

// packName keeps the name of the uploaded file to show it, without any folder.
func packName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == "/" || name == "" {
		return "pack.zip"
	}
	return string([]rune(name)[:min(120, len([]rune(name)))])
}

// removeOldPacks deletes a server's pack files but the one to keep.
func removeOldPacks(prefix, keep string) {
	matches, _ := filepath.Glob(filepath.Join(packsDir, prefix+"-*.zip"))
	for _, path := range matches {
		if filepath.Base(path) != keep {
			_ = os.Remove(path)
		}
	}
}
