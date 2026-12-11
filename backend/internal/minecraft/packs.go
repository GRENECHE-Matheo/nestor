package minecraft

import (
	"archive/zip"
	"cmp"
	"context"
	"crypto/sha1" //nolint:gosec // Minecraft identifies resource packs by their SHA-1; it is not used for security.
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"getarcane.dev/arcane/v3/internal/common"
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
	packFile = regexp.MustCompile(`^[a-z0-9]{12}-[0-9a-f]{12}\.zip$`)

	errPackTooBig     = common.Classify(common.ErrValidation, errors.New("a resource pack is at most 250 MB"))
	errNotAPack       = common.Classify(common.ErrValidation, errors.New("not a resource pack: its .zip has no pack.mcmeta at the top"))
	errPackElsewhere  = common.Classify(common.ErrConflict, errors.New("the pack of this server is set in its configuration (RESOURCE_PACK)"))
	errPackNotFound   = common.Classify(common.ErrNotFound, errors.New("resource pack not found"))
	errNoPackToRemove = common.Classify(common.ErrNotFound, errors.New("this server has no pack from Nestor"))
)

// packPrefix names a server's pack files: the start of its container identifier.
func packPrefix(id string) string {
	return strings.ToLower(id[:min(12, len(id))])
}

// packBase is the address of Nestor the players' game downloads the packs from.
func (s *MinecraftService) packBase() string {
	if s.appURL == nil {
		return ""
	}
	return strings.TrimRight(s.appURL(), "/")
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

func readPackInfo(id string) (packInfo, bool) {
	raw, err := os.ReadFile(filepath.Join(packsDir, packPrefix(id)+".json"))
	if err != nil {
		return packInfo{}, false
	}
	var info packInfo
	if json.Unmarshal(raw, &info) != nil || !packFile.MatchString(info.File) {
		return packInfo{}, false
	}
	return info, true
}

// Pack tells what pack a server offers, who sets it, and from where players download it.
func (s *MinecraftService) Pack(ctx context.Context, id string) (types.MinecraftPackState, error) {
	inspected, err := s.server(ctx, id)
	if err != nil {
		return types.MinecraftPackState{}, err
	}
	state := types.MinecraftPackState{Address: s.packBase()}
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
	if info, ok := readPackInfo(id); ok && strings.HasSuffix(state.URL, PackRoute+info.File) {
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
	if err = os.MkdirAll(packsDir, 0o755); err != nil {
		return types.MinecraftPackState{}, fmt.Errorf("prepare the packs folder: %w", err)
	}
	upload, err := os.CreateTemp(packsDir, ".upload-*")
	if err != nil {
		return types.MinecraftPackState{}, fmt.Errorf("receive the pack: %w", err)
	}
	defer func() { _ = os.Remove(upload.Name()) }()
	hash := sha1.New() //nolint:gosec // See the import.
	size, err := io.Copy(io.MultiWriter(upload, hash), io.LimitReader(file, maxPackBytes+1))
	closeErr := upload.Close()
	if err = cmp.Or(err, closeErr); err != nil {
		return types.MinecraftPackState{}, fmt.Errorf("receive the pack: %w", err)
	}
	if size > maxPackBytes {
		return types.MinecraftPackState{}, errPackTooBig
	}
	if !isResourcePack(upload.Name()) {
		return types.MinecraftPackState{}, errNotAPack
	}

	sum := hex.EncodeToString(hash.Sum(nil))
	prefix := packPrefix(id)
	info := packInfo{
		Name:       packName(name),
		File:       prefix + "-" + sum[:12] + ".zip",
		SHA1:       sum,
		Size:       size,
		UploadedAt: time.Now().UTC(),
	}
	if err = os.Rename(upload.Name(), filepath.Join(packsDir, info.File)); err != nil {
		return types.MinecraftPackState{}, fmt.Errorf("keep the pack: %w", err)
	}
	_ = os.Chmod(filepath.Join(packsDir, info.File), 0o644)
	raw, _ := json.Marshal(info)
	if err = os.WriteFile(filepath.Join(packsDir, prefix+".json"), raw, 0o644); err != nil {
		return types.MinecraftPackState{}, fmt.Errorf("keep the pack: %w", err)
	}
	removeOldPacks(prefix, info.File)

	if _, err = s.writeSettings(ctx, id, map[string]string{
		"resource-pack":      s.packBase() + PackRoute + info.File,
		"resource-pack-sha1": sum,
	}); err != nil {
		return types.MinecraftPackState{}, err
	}
	return s.Pack(ctx, id)
}

// RemovePack stops offering the server's pack and deletes it.
func (s *MinecraftService) RemovePack(ctx context.Context, id string) (types.MinecraftPackState, error) {
	if _, err := s.server(ctx, id); err != nil {
		return types.MinecraftPackState{}, err
	}
	if _, ok := readPackInfo(id); !ok {
		return types.MinecraftPackState{}, errNoPackToRemove
	}
	if _, err := s.writeSettings(ctx, id, map[string]string{"resource-pack": "", "resource-pack-sha1": ""}); err != nil {
		return types.MinecraftPackState{}, err
	}
	removeOldPacks(packPrefix(id), "")
	_ = os.Remove(filepath.Join(packsDir, packPrefix(id)+".json"))
	return s.Pack(ctx, id)
}

// OpenPack opens a pack file for the players' game; only the packs Nestor keeps can be read.
func OpenPack(name string) (*os.File, int64, error) {
	if !packFile.MatchString(name) {
		return nil, 0, errPackNotFound
	}
	file, err := os.Open(filepath.Join(packsDir, name))
	if err != nil {
		return nil, 0, errPackNotFound
	}
	stat, err := file.Stat()
	if err != nil {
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
