package backup

import (
	"slices"
	"time"

	"getarcane.dev/arcane/v3/internal/backup"
	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/types/v3"
)

type (
	ProjectBackup struct {
		database.BaseModel

		CompletedAt       *time.Time                    `gorm:"column:completed_at"`
		ProjectID         string                        `gorm:"column:project_id;index"`
		ProjectName       string                        `gorm:"column:project_name"`
		ComposeName       string                        `gorm:"column:compose_name"`
		Status            string                        `gorm:"column:status"`
		Trigger           string                        `gorm:"column:trigger"`
		Destination       types.VolumeBackupDestination `gorm:"column:destination"`
		LocalSnapshotID   string                        `gorm:"column:local_snapshot_id"`
		RemoteSnapshotID  string                        `gorm:"column:remote_snapshot_id"`
		S3DestinationID   string                        `gorm:"column:s3_destination_id"`
		RemoteInstanceID  string                        `gorm:"column:remote_instance_id"`
		PolicyID          string                        `gorm:"column:policy_id;index"`
		Error             string                        `gorm:"column:error"`
		ErrorCode         types.ProjectBackupErrorCode  `gorm:"column:error_code"`
		ErrorAbout        string                        `gorm:"column:error_about"`
		Unread            string                        `gorm:"column:unread"`
		Volumes           []types.ProjectBackupVolume   `gorm:"column:volumes;serializer:json"`
		Folders           []types.ProjectFolder         `gorm:"column:folders;serializer:json"`
		Images            []types.ProjectImage          `gorm:"column:images;serializer:json"`
		Size              int64                         `gorm:"column:size"`
		StoppedContainers bool                          `gorm:"column:stopped_containers"`
		Files             bool                          `gorm:"column:files"`
	}

	DTOOptions struct {
		ActivityID        *string
		RemoteAvailable   *bool
		S3DestinationName string
		// Restricted leaves out what tells about other projects.
		Restricted bool
	}
)

func (ProjectBackup) TableName() string { return "project_backups" }

func (b *ProjectBackup) DTO(opts DTOOptions) types.ProjectBackup {
	folders := b.Folders
	if opts.Restricted {
		folders = slices.Clone(folders)
		for index := range folders {
			folders[index].SharedWith = nil
		}
	}
	return types.ProjectBackup{ //exhaustruct:enforce
		ActivityID:        opts.ActivityID,
		RemoteAvailable:   opts.RemoteAvailable,
		S3DestinationName: opts.S3DestinationName,
		CreatedAt:         b.CreatedAt,
		CompletedAt:       b.CompletedAt,
		ID:                b.ID,
		ProjectID:         b.ProjectID,
		ProjectName:       b.ProjectName,
		ComposeName:       b.ComposeName,
		Status:            b.Status,
		Trigger:           b.Trigger,
		Destination:       b.Destination,
		LocalSnapshotID:   b.LocalSnapshotID,
		RemoteSnapshotID:  b.RemoteSnapshotID,
		S3DestinationID:   b.S3DestinationID,
		PolicyID:          b.PolicyID,
		Error:             b.Error,
		ErrorCode:         b.ErrorCode,
		ErrorAbout:        b.ErrorAbout,
		Unread:            b.Unread,
		Volumes:           b.Volumes,
		Folders:           folders,
		Images:            b.Images,
		Size:              b.Size,
		StoppedContainers: b.StoppedContainers,
		Files:             b.Files,
	}
}

func (b *ProjectBackup) snapshots() backup.RunSnapshots {
	return backup.RunSnapshots{
		LocalID:          &b.LocalSnapshotID,
		RemoteID:         &b.RemoteSnapshotID,
		S3DestinationID:  &b.S3DestinationID,
		Size:             &b.Size,
		RemoteInstanceID: b.RemoteInstanceID,
	}
}
