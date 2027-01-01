// Package share keeps backups in a shared folder of the home network (SMB), such as one of a NAS.
package share

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"path"
	"strings"
	"time"
	"uuid"

	"github.com/cloudsoda/go-smb2"

	"getarcane.dev/types/v3"
)

// connection is a share opened with its user and password.
type connection struct {
	*smb2.Share
	session *smb2.Session
}

const (
	// ReasonNoCopies tells that the share answers but holds no backup where they should be.
	ReasonNoCopies = "share_without_copies"

	defaultPort = "445"
	// Long enough for a device to wake its disks up.
	connectionPatience = 20 * time.Second
	testPatience       = 45 * time.Second
	goodbyePatience    = 2 * time.Second
	testPayload        = "nestor-share-connection-test"
)

// What the interface explains in plain words.
var (
	ErrUnknownName = errors.New("the network share has a name that this server does not know")
	ErrUnreachable = errors.New("the network share does not answer")
	ErrProtocol    = errors.New("the network share does not speak SMB 2 or 3")
	ErrLogin       = errors.New("the network share refuses this user name or password")
	ErrNoShare     = errors.New("the device has no network share with this name")
	ErrRights      = errors.New("this user may not write where the backups go in the network share")
	ErrFull        = errors.New("the network share is full")
)

func connect(ctx context.Context, place types.BackupShare) (*connection, error) {
	ctx, cancel := context.WithTimeout(ctx, connectionPatience)
	defer cancel()
	host, port, err := net.SplitHostPort(place.Host)
	if err != nil {
		host, port = strings.Trim(place.Host, "[]"), defaultPort
	}
	transport, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		var unknown *net.DNSError
		if errors.As(err, &unknown) && unknown.IsNotFound {
			return nil, fmt.Errorf("%w: %w", ErrUnknownName, err)
		}
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	domain, user, found := strings.Cut(place.User, `\`)
	if !found {
		domain, user = "", place.User
	}
	dialer := smb2.Dialer{Initiator: &smb2.NTLMInitiator{User: user, Password: place.Password, Domain: domain}}
	session, err := dialer.DialConn(ctx, transport, host)
	if err != nil {
		_ = transport.Close()
		var refused *smb2.ResponseError
		switch {
		case errors.As(err, &refused), errors.Is(err, fs.ErrPermission):
			return nil, fmt.Errorf("%w: %w", ErrLogin, err)
		case ctx.Err() != nil:
			return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
		default:
			return nil, fmt.Errorf("%w: %w", ErrProtocol, err)
		}
	}
	opened := &connection{session: session}
	opened.Share, err = session.WithContext(ctx).Mount(place.Name)
	if err != nil {
		opened.close(ctx)
		return nil, explain(err)
	}
	return opened, nil
}

func (c *connection) close(ctx context.Context) {
	goodbye, cancel := context.WithTimeout(context.WithoutCancel(ctx), goodbyePatience)
	defer cancel()
	_ = c.session.WithContext(goodbye).Logoff()
}

// explain tells the usual reasons apart.
func explain(err error) error {
	var (
		known   error
		refused *smb2.ResponseError
		lost    *smb2.TransportError
	)
	switch {
	case errors.As(err, &refused):
		switch refused.Code {
		case 0xC00000CC, 0xC00000BE: // STATUS_BAD_NETWORK_NAME, STATUS_BAD_NETWORK_PATH
			known = ErrNoShare
		case 0xC000007F, 0xC0000044: // STATUS_DISK_FULL, STATUS_QUOTA_EXCEEDED
			known = ErrFull
		case 0xC00000A2: // STATUS_MEDIA_WRITE_PROTECTED
			known = ErrRights
		}
	case errors.Is(err, fs.ErrPermission):
		known = ErrRights
	case errors.As(err, &lost), errors.Is(err, context.DeadlineExceeded):
		known = ErrUnreachable
	}
	if known == nil {
		return err
	}
	return fmt.Errorf("%w: %w", known, err)
}

// TestConnection writes, reads and removes a file where the backups go.
func TestConnection(ctx context.Context, place types.BackupShare) error {
	ctx, cancel := context.WithTimeout(ctx, testPatience)
	defer cancel()
	opened, err := connect(ctx, place)
	if err != nil {
		return err
	}
	defer opened.close(ctx)
	shared := opened.WithContext(ctx)
	// A folder yet to be made is left to the first backup: the one that it goes in tells as much.
	folder := place.Folder
	for folder != "" {
		_, statErr := shared.Stat(folder)
		if statErr == nil {
			break
		}
		if !errors.Is(statErr, fs.ErrNotExist) {
			return explain(statErr)
		}
		folder = strings.TrimPrefix(path.Dir(folder), ".")
	}
	name := path.Join(folder, "nestor-connection-test-"+uuid.New().String()+".txt")
	if writeErr := shared.WriteFile(name, []byte(testPayload), 0o600); writeErr != nil {
		return fmt.Errorf("write a test file to the network share: %w", explain(writeErr))
	}
	read, err := shared.ReadFile(name)
	if removeErr := shared.Remove(name); err == nil {
		err = removeErr
	}
	if err != nil {
		return fmt.Errorf("read and remove a test file on the network share: %w", explain(err))
	}
	if !bytes.Equal(read, []byte(testPayload)) {
		return errors.New("the test file came back different from the network share")
	}
	return nil
}

// CheckRepository tells whether the share holds a repository in this folder, and the snapshot in it when one is given.
func CheckRepository(ctx context.Context, place types.BackupShare, snapshotID string) (types.BackupRepositoryObservation, error) {
	opened, err := connect(ctx, place)
	if err != nil {
		return types.BackupRepositoryObservation{}, err
	}
	defer opened.close(ctx)
	shared := opened.WithContext(ctx)
	_, err = shared.Stat(path.Join(place.Folder, configFile))
	if errors.Is(err, fs.ErrNotExist) {
		return types.BackupRepositoryObservation{Reason: ReasonNoCopies}, nil
	}
	if err != nil {
		return types.BackupRepositoryObservation{}, explain(err)
	}
	if snapshotID == "" {
		return types.BackupRepositoryObservation{Available: true}, nil
	}
	_, err = shared.Stat(path.Join(place.Folder, "snapshots", snapshotID))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return types.BackupRepositoryObservation{}, explain(err)
	}
	return types.BackupRepositoryObservation{Available: true, SnapshotAvailable: err == nil}, nil
}

// ListFolders returns the names of the folders in the one of place, which may not be there yet.
func ListFolders(ctx context.Context, place types.BackupShare) ([]string, error) {
	opened, err := connect(ctx, place)
	if err != nil {
		return nil, err
	}
	defer opened.close(ctx)
	entries, err := opened.WithContext(ctx).ReadDir(place.Folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, explain(err)
	}
	var folders []string
	for _, entry := range entries {
		if entry.IsDir() {
			folders = append(folders, entry.Name())
		}
	}
	return folders, nil
}
