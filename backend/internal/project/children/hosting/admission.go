package hosting

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"time"

	"gorm.io/gorm"

	"getarcane.dev/arcane/v3/internal/common"
	"getarcane.dev/arcane/v3/internal/database"
	"getarcane.dev/types/v3"
)

type (
	capacityValues struct {
		cpu, memory, hostCPU, hostMemory, externalCPU, externalMemory int64
	}

	reservationView struct {
		ReservationID     *string    `gorm:"column:reservation_id"`
		CreatedAt         *time.Time `gorm:"column:reservation_created_at"`
		UpdatedAt         *time.Time `gorm:"column:reservation_updated_at"`
		SpaceID           string     `gorm:"column:space_id"`
		EngineFingerprint string     `gorm:"column:engine_fingerprint"`
		SpaceRevision     int64      `gorm:"column:space_revision"`
		CPUNano           int64      `gorm:"column:cpu_nano"`
		MemoryBytes       int64      `gorm:"column:memory_bytes"`
		PolicyRevision    int64      `gorm:"column:policy_revision"`
	}
)

const (
	hostingCapacityID    = "local"
	nanoCPUsPerCPU       = int64(1_000_000_000)
	reservationSelection = `SELECT s.id AS space_id, s.revision AS space_revision,
r.id AS reservation_id, r.created_at AS reservation_created_at, r.updated_at AS reservation_updated_at,
r.engine_fingerprint, r.cpu_nano, r.memory_bytes, r.policy_revision
FROM hosting_spaces s LEFT JOIN hosting_reservations r ON r.space_id = s.id WHERE s.id = ?`
)

var (
	errCapacityRevision = common.Classify(common.ErrConflict, errors.New("hosting capacity policy changed; refresh its revision and try again"))
	errCapacityLedger   = common.Classify(common.ErrConflict, errors.New("hosting reservation accounting is inconsistent; reconciliation is required"))
	errCapacityExceeded = common.Classify(common.ErrConflict, errors.New("the requested reservation exceeds the remaining hosting capacity"))
)

func (s *Spaces) GetCapacity(ctx context.Context) (types.HostingCapacity, error) {
	policy, err := loadCapacity(s.db.WithContext(ctx))
	if err != nil {
		return types.HostingCapacity{}, err
	}
	observation, _, observationErr := s.observeCapacity(ctx)
	if observationErr != nil {
		return capacityResponse(policy, nil, observationErr)
	}
	return capacityResponse(policy, &observation, nil)
}

func (s *Spaces) ConfigureCapacity(ctx context.Context, request types.ConfigureHostingCapacity) (types.HostingCapacity, error) {
	values, err := normalizeCapacity(request)
	if err != nil {
		return types.HostingCapacity{}, err
	}
	observation, _, err := s.observeCapacity(ctx)
	if err != nil {
		return types.HostingCapacity{}, err
	}
	var result Capacity
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, lockErr := lockCapacity(tx)
		if lockErr != nil {
			return lockErr
		}
		if pendingErr := rejectPreparedApplication(tx); pendingErr != nil {
			return pendingErr
		}
		if current.Revision != request.Revision {
			return errCapacityRevision
		}
		if current.EngineFingerprint != observation.EngineFingerprint && (current.ReservedCPUNano != 0 || current.ReservedMemoryBytes != 0) {
			return common.Classify(common.ErrConflict, errors.New("release all hosting reservations before binding a different engine"))
		}
		desired := Capacity{ //exhaustruct:enforce
			BaseModel:                  current.BaseModel,
			EngineFingerprint:          observation.EngineFingerprint,
			Revision:                   current.Revision,
			CPUCapacityNano:            values.cpu,
			MemoryCapacityBytes:        values.memory,
			HostCPUReserveNano:         values.hostCPU,
			HostMemoryReserveBytes:     values.hostMemory,
			ExternalCPUReserveNano:     values.externalCPU,
			ExternalMemoryReserveBytes: values.externalMemory,
			ReservedCPUNano:            current.ReservedCPUNano,
			ReservedMemoryBytes:        current.ReservedMemoryBytes,
			Configured:                 true,
		}
		if _, _, capacityErr := availableCapacity(desired); capacityErr != nil {
			return errCapacityExceeded
		}
		if reason := capacityObservationReason(desired, observation); reason != nil {
			return common.Classify(common.ErrConflict, errors.New(reason.Message))
		}
		if current.Configured && current.EngineFingerprint == desired.EngineFingerprint && current.CPUCapacityNano == desired.CPUCapacityNano &&
			current.MemoryCapacityBytes == desired.MemoryCapacityBytes && current.HostCPUReserveNano == desired.HostCPUReserveNano &&
			current.HostMemoryReserveBytes == desired.HostMemoryReserveBytes && current.ExternalCPUReserveNano == desired.ExternalCPUReserveNano &&
			current.ExternalMemoryReserveBytes == desired.ExternalMemoryReserveBytes {
			result = current
			return nil
		}
		stored, storeErr := storeCapacity(tx, current, desired)
		result = stored
		return storeErr
	})
	if err != nil {
		return types.HostingCapacity{}, err
	}
	return capacityResponse(result, &observation, nil)
}

// storeCapacity writes a policy's envelope and reserves and advances its revision; reservations are left as they are.
func storeCapacity(tx *gorm.DB, current, desired Capacity) (Capacity, error) {
	if current.Revision == math.MaxInt64 {
		return Capacity{}, common.Classify(common.ErrConflict, errors.New("hosting capacity revision limit reached"))
	}
	updated := tx.Model(&Capacity{}).Where("id = ? AND revision = ?", hostingCapacityID, current.Revision).UpdateColumns(map[string]any{
		"configured": true, "engine_fingerprint": desired.EngineFingerprint, "revision": current.Revision + 1, "updated_at": time.Now().UTC(),
		"cpu_capacity_nano": desired.CPUCapacityNano, "memory_capacity_bytes": desired.MemoryCapacityBytes,
		"host_cpu_reserve_nano": desired.HostCPUReserveNano, "host_memory_reserve_bytes": desired.HostMemoryReserveBytes,
		"external_cpu_reserve_nano": desired.ExternalCPUReserveNano, "external_memory_reserve_bytes": desired.ExternalMemoryReserveBytes,
	})
	if updated.Error != nil {
		return Capacity{}, fmt.Errorf("configure hosting capacity: %w", updated.Error)
	}
	if updated.RowsAffected != 1 {
		return Capacity{}, errCapacityRevision
	}
	return loadCapacity(tx)
}

func (s *Spaces) GetReservation(ctx context.Context, id string) (types.HostingSpaceReservation, error) {
	return readSpaceReservation(s.db.WithContext(ctx), id)
}

func (s *Spaces) Reserve(ctx context.Context, id string, request types.ReserveHostingSpace) (types.HostingSpaceReservation, error) {
	if request.Revision < 1 || request.PolicyRevision < 1 {
		return types.HostingSpaceReservation{}, common.Classify(common.ErrValidation, errors.New("space and policy revisions must be positive"))
	}
	cpu, err := hostingCPUNano(request.CPUBudget, "cpuBudget", 0.01, true)
	if err != nil {
		return types.HostingSpaceReservation{}, err
	}
	memory, err := hostingMemoryBytes(request.MemoryBudgetMiB, "memoryBudgetMiB", 6)
	if err != nil {
		return types.HostingSpaceReservation{}, err
	}
	observation, _, err := s.observeCapacity(ctx)
	if err != nil {
		return types.HostingSpaceReservation{}, err
	}
	var result types.HostingSpaceReservation
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		policy, lockErr := lockCapacity(tx)
		if lockErr != nil {
			return lockErr
		}
		space, spaceErr := lockSpace(tx, id, request.Revision)
		if spaceErr != nil {
			return spaceErr
		}
		if pendingErr := rejectPreparedApplication(tx.Where("space_id = ?", id)); pendingErr != nil {
			return pendingErr
		}
		if policy.Revision != request.PolicyRevision {
			return errCapacityRevision
		}
		if !policy.Configured {
			return common.Classify(common.ErrConflict, errors.New("configure hosting capacity before reserving resources"))
		}
		if reason := capacityObservationReason(policy, observation); reason != nil {
			return common.Classify(common.ErrConflict, errors.New(reason.Message))
		}
		if space.ArchivedAt != nil {
			return errSpaceArchived
		}
		if space.ProjectCount != 0 {
			return errSpaceNotEmpty
		}
		old, readErr := loadReservation(tx, id)
		if readErr != nil {
			return readErr
		}
		previousCPU, previousMemory, previousErr := reservedAmounts(policy, old)
		if previousErr != nil {
			return previousErr
		}
		availableCPU, availableMemory, capacityErr := availableCapacity(policy)
		if capacityErr != nil {
			return capacityErr
		}
		if cpu > availableCPU+previousCPU || memory > availableMemory+previousMemory {
			return errCapacityExceeded
		}
		if old != nil && previousCPU == cpu && previousMemory == memory && space.CPUBudget == request.CPUBudget && space.MemoryBudgetMiB == request.MemoryBudgetMiB {
			current, currentErr := readSpaceReservation(tx, id)
			result = current
			return currentErr
		}
		if reserveErr := updateReservedCapacity(tx, policy, policy.ReservedCPUNano-previousCPU+cpu, policy.ReservedMemoryBytes-previousMemory+memory); reserveErr != nil {
			return reserveErr
		}
		if old == nil {
			record := Reservation{ //exhaustruct:enforce
				BaseModel:         database.BaseModel{CreatedAt: time.Now().UTC(), UpdatedAt: nil, ID: ""},
				SpaceID:           id,
				EngineFingerprint: policy.EngineFingerprint,
				CPUNano:           cpu,
				MemoryBytes:       memory,
				PolicyRevision:    policy.Revision,
			}
			if createErr := tx.Create(&record).Error; createErr != nil {
				return fmt.Errorf("create hosting reservation: %w", createErr)
			}
		} else if updateErr := tx.Model(&Reservation{}).Where("id = ?", old.ID).UpdateColumns(map[string]any{
			"cpu_nano": cpu, "memory_bytes": memory, "policy_revision": policy.Revision, "updated_at": time.Now().UTC(),
		}).Error; updateErr != nil {
			return fmt.Errorf("resize hosting reservation: %w", updateErr)
		}
		if budgetErr := tx.Model(&Space{}).Where("id = ?", id).UpdateColumns(map[string]any{
			"cpu_budget": request.CPUBudget, "memory_budget_mib": request.MemoryBudgetMiB,
		}).Error; budgetErr != nil {
			return fmt.Errorf("record reserved hosting budgets: %w", budgetErr)
		}
		if advanceErr := advanceSpaceRevision(tx, id, request.Revision); advanceErr != nil {
			return advanceErr
		}
		current, currentErr := readSpaceReservation(tx, id)
		result = current
		return currentErr
	})
	return result, err
}

func (s *Spaces) Release(ctx context.Context, id string, revision int64) (types.HostingSpaceReservation, error) {
	var result types.HostingSpaceReservation
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		policy, lockErr := lockCapacity(tx)
		if lockErr != nil {
			return lockErr
		}
		space, spaceErr := lockSpace(tx, id, revision)
		if spaceErr != nil {
			return spaceErr
		}
		if pendingErr := rejectPreparedApplication(tx.Where("space_id = ?", id)); pendingErr != nil {
			return pendingErr
		}
		if space.ProjectCount != 0 {
			return errSpaceNotEmpty
		}
		changed, releaseErr := releaseReservation(tx, policy, id)
		if releaseErr != nil {
			return releaseErr
		}
		if changed {
			if advanceErr := advanceSpaceRevision(tx, id, revision); advanceErr != nil {
				return advanceErr
			}
		}
		current, currentErr := readSpaceReservation(tx, id)
		result = current
		return currentErr
	})
	return result, err
}

func lockCapacity(tx *gorm.DB) (Capacity, error) {
	locked := tx.Model(&Capacity{}).Where("id = ?", hostingCapacityID).UpdateColumn("revision", gorm.Expr("revision"))
	if locked.Error != nil {
		return Capacity{}, fmt.Errorf("lock hosting capacity: %w", locked.Error)
	}
	if locked.RowsAffected != 1 {
		return Capacity{}, common.Classify(common.ErrUnavailable, errors.New("hosting capacity policy is missing"))
	}
	return loadCapacity(tx)
}

func loadCapacity(db *gorm.DB) (Capacity, error) {
	var result Capacity
	if err := db.Where("id = ?", hostingCapacityID).First(&result).Error; err != nil {
		return Capacity{}, fmt.Errorf("read hosting capacity: %w", err)
	}
	return result, nil
}

func loadReservation(db *gorm.DB, id string) (*Reservation, error) {
	var result Reservation
	err := db.Where("space_id = ?", id).First(&result).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read hosting reservation: %w", err)
	}
	return &result, nil
}

func readSpaceReservation(db *gorm.DB, id string) (types.HostingSpaceReservation, error) {
	var result reservationView
	query := db.Raw(reservationSelection, id).Scan(&result)
	if query.Error != nil {
		return types.HostingSpaceReservation{}, fmt.Errorf("read space and hosting reservation: %w", query.Error)
	}
	if query.RowsAffected == 0 {
		return types.HostingSpaceReservation{}, errSpaceNotFound
	}
	var reservation *types.HostingReservation
	if result.ReservationID != nil {
		if result.CreatedAt == nil {
			return types.HostingSpaceReservation{}, errCapacityLedger
		}
		reservation = &types.HostingReservation{ //exhaustruct:enforce
			CreatedAt:         *result.CreatedAt,
			UpdatedAt:         result.UpdatedAt,
			EngineFingerprint: result.EngineFingerprint,
			CPUNano:           result.CPUNano,
			MemoryBytes:       result.MemoryBytes,
			PolicyRevision:    result.PolicyRevision,
		}
	}
	return types.HostingSpaceReservation{ //exhaustruct:enforce
		Reservation: reservation, SpaceID: result.SpaceID, SpaceRevision: result.SpaceRevision, BudgetsEnforced: false,
	}, nil
}

func releaseReservation(tx *gorm.DB, policy Capacity, id string) (bool, error) {
	reservation, err := loadReservation(tx, id)
	if err != nil || reservation == nil {
		return false, err
	}
	cpu, memory, amountsErr := reservedAmounts(policy, reservation)
	if amountsErr != nil {
		return false, amountsErr
	}
	if updateErr := updateReservedCapacity(tx, policy, policy.ReservedCPUNano-cpu, policy.ReservedMemoryBytes-memory); updateErr != nil {
		return false, updateErr
	}
	deleted := tx.Where("id = ?", reservation.ID).Delete(&Reservation{})
	if deleted.Error != nil {
		return false, fmt.Errorf("release hosting reservation: %w", deleted.Error)
	}
	if deleted.RowsAffected != 1 {
		return false, errCapacityLedger
	}
	return true, nil
}

func reservedAmounts(policy Capacity, reservation *Reservation) (int64, int64, error) {
	if reservation == nil {
		return 0, 0, nil
	}
	if reservation.EngineFingerprint != policy.EngineFingerprint || reservation.CPUNano > policy.ReservedCPUNano || reservation.MemoryBytes > policy.ReservedMemoryBytes {
		return 0, 0, errCapacityLedger
	}
	return reservation.CPUNano, reservation.MemoryBytes, nil
}

func updateReservedCapacity(tx *gorm.DB, policy Capacity, cpu, memory int64) error {
	updated := tx.Model(&Capacity{}).Where("id = ? AND reserved_cpu_nano = ? AND reserved_memory_bytes = ?",
		hostingCapacityID, policy.ReservedCPUNano, policy.ReservedMemoryBytes).UpdateColumns(map[string]any{
		"reserved_cpu_nano": cpu, "reserved_memory_bytes": memory,
	})
	if updated.Error != nil {
		return fmt.Errorf("update hosting reserved capacity: %w", updated.Error)
	}
	if updated.RowsAffected != 1 {
		return errCapacityLedger
	}
	return nil
}

func availableCapacity(policy Capacity) (int64, int64, error) {
	if policy.CPUCapacityNano < 0 || policy.HostCPUReserveNano < 0 || policy.ExternalCPUReserveNano < 0 || policy.ReservedCPUNano < 0 ||
		policy.MemoryCapacityBytes < 0 || policy.HostMemoryReserveBytes < 0 || policy.ExternalMemoryReserveBytes < 0 || policy.ReservedMemoryBytes < 0 ||
		policy.HostCPUReserveNano > policy.CPUCapacityNano || policy.ExternalCPUReserveNano > policy.CPUCapacityNano-policy.HostCPUReserveNano ||
		policy.ReservedCPUNano > policy.CPUCapacityNano-policy.HostCPUReserveNano-policy.ExternalCPUReserveNano ||
		policy.HostMemoryReserveBytes > policy.MemoryCapacityBytes || policy.ExternalMemoryReserveBytes > policy.MemoryCapacityBytes-policy.HostMemoryReserveBytes ||
		policy.ReservedMemoryBytes > policy.MemoryCapacityBytes-policy.HostMemoryReserveBytes-policy.ExternalMemoryReserveBytes {
		return 0, 0, errCapacityLedger
	}
	return policy.CPUCapacityNano - policy.HostCPUReserveNano - policy.ExternalCPUReserveNano - policy.ReservedCPUNano,
		policy.MemoryCapacityBytes - policy.HostMemoryReserveBytes - policy.ExternalMemoryReserveBytes - policy.ReservedMemoryBytes, nil
}

func capacityResponse(policy Capacity, observation *types.HostingCapacityObservation, observationErr error) (types.HostingCapacity, error) {
	availableCPU, availableMemory, err := availableCapacity(policy)
	if err != nil {
		return types.HostingCapacity{}, err
	}
	reasons := []types.HostingCapabilityReason{
		{ //exhaustruct:enforce
			Code: "limits_unverified", Resource: "limits", Message: "A ledger reservation does not apply or verify runtime CPU and memory limits.",
		},
		{ //exhaustruct:enforce
			Code: "snapshot_only", Resource: "engine", Message: "Engine observations are point-in-time evidence; external changes are not serialized by the reservation ledger.",
		},
	}
	ready := false
	if !policy.Configured {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "policy_unconfigured", Resource: "admission", Message: "Configure an explicit hosting envelope and reserves before admitting spaces.",
		})
	}
	if observation != nil {
		reasons = append(reasons, estimateReasons(*observation)...)
	}
	if observationErr != nil {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "observation_unavailable", Resource: "engine", Message: observationErr.Error(),
		})
	} else if observation != nil && policy.Configured {
		if reason := capacityObservationReason(policy, *observation); reason != nil {
			reasons = append(reasons, *reason)
		} else {
			ready = true
		}
	}
	return types.HostingCapacity{ //exhaustruct:enforce
		UpdatedAt:                  policy.UpdatedAt,
		Observation:                observation,
		Reasons:                    reasons,
		EngineFingerprint:          policy.EngineFingerprint,
		Revision:                   policy.Revision,
		CPUCapacityNano:            policy.CPUCapacityNano,
		MemoryCapacityBytes:        policy.MemoryCapacityBytes,
		HostCPUReserveNano:         policy.HostCPUReserveNano,
		HostMemoryReserveBytes:     policy.HostMemoryReserveBytes,
		ExternalCPUReserveNano:     policy.ExternalCPUReserveNano,
		ExternalMemoryReserveBytes: policy.ExternalMemoryReserveBytes,
		ReservedCPUNano:            policy.ReservedCPUNano,
		ReservedMemoryBytes:        policy.ReservedMemoryBytes,
		AvailableCPUNano:           availableCPU,
		AvailableMemoryBytes:       availableMemory,
		Configured:                 policy.Configured,
		AdmissionReady:             ready,
		BudgetsEnforced:            false,
	}, nil
}

func capacityObservationReason(policy Capacity, observation types.HostingCapacityObservation) *types.HostingCapabilityReason {
	age := time.Since(observation.ObservedAt)
	switch {
	case age < 0 || age > hostingObservationMaxAge:
		return &types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "observation_expired", Resource: "engine", Message: "The hosting engine observation expired; retry the operation.",
		}
	case observation.EngineFingerprint != policy.EngineFingerprint:
		return &types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "engine_changed", Resource: "engine", Message: "The observed engine does not match the hosting capacity policy.",
		}
	case policy.CPUCapacityNano > observation.CPUCount*nanoCPUsPerCPU || policy.MemoryCapacityBytes > observation.MemoryTotalBytes:
		return &types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "capacity_reduced", Resource: "admission", Message: "The configured hosting envelope exceeds the observed engine totals.",
		}
	case policy.ExternalCPUReserveNano < observation.ExternalCPUNano || policy.ExternalMemoryReserveBytes < observation.ExternalMemoryBytes:
		return &types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "external_reserve_insufficient", Resource: "admission", Message: "The external reserve does not cover the limits and measured use of existing containers.",
		}
	}
	return nil
}

// estimateReasons says which existing containers are counted from what they use rather than from a limit.
func estimateReasons(observation types.HostingCapacityObservation) []types.HostingCapabilityReason {
	var reasons []types.HostingCapabilityReason
	if observation.MeasuredCount > 0 {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "external_estimated", Resource: "admission",
			Message: fmt.Sprintf("%d running containers have no limit: each counts as what it uses now plus a margin, which Docker does not enforce.", observation.MeasuredCount),
		})
	}
	if observation.UncountedCount > 0 {
		reasons = append(reasons, types.HostingCapabilityReason{ //exhaustruct:enforce
			Code: "external_uncounted", Resource: "admission",
			Message: fmt.Sprintf("%d stopped containers have no limit: they use nothing now and are not counted until they run.", observation.UncountedCount),
		})
	}
	return reasons
}

func normalizeCapacity(request types.ConfigureHostingCapacity) (capacityValues, error) {
	if request.Revision < 1 {
		return capacityValues{}, common.Classify(common.ErrValidation, errors.New("policy revision must be positive"))
	}
	if request.ExternalCPUReserve == nil || request.ExternalMemoryReserveMiB == nil {
		return capacityValues{}, common.Classify(common.ErrValidation, errors.New("external CPU and memory reserves must be provided explicitly"))
	}
	cpu, err := hostingCPUNano(request.CPUCapacity, "cpuCapacity", 0.01, false)
	if err != nil {
		return capacityValues{}, err
	}
	memory, err := hostingMemoryBytes(request.MemoryCapacityMiB, "memoryCapacityMiB", 6)
	if err != nil {
		return capacityValues{}, err
	}
	hostCPU, err := hostingCPUNano(request.HostCPUReserve, "hostCpuReserve", 0.01, true)
	if err != nil {
		return capacityValues{}, err
	}
	hostMemory, err := hostingMemoryBytes(request.HostMemoryReserveMiB, "hostMemoryReserveMiB", 6)
	if err != nil {
		return capacityValues{}, err
	}
	externalCPU, err := hostingCPUNano(*request.ExternalCPUReserve, "externalCpuReserve", 0, true)
	if err != nil {
		return capacityValues{}, err
	}
	externalMemory, err := hostingMemoryBytes(*request.ExternalMemoryReserveMiB, "externalMemoryReserveMiB", 0)
	if err != nil {
		return capacityValues{}, err
	}
	if hostCPU > cpu || externalCPU > cpu-hostCPU || hostMemory > memory || externalMemory > memory-hostMemory {
		return capacityValues{}, common.Classify(common.ErrValidation, errors.New("host and external reserves must fit inside the configured capacity"))
	}
	return capacityValues{ //exhaustruct:enforce
		cpu: cpu, memory: memory, hostCPU: hostCPU, hostMemory: hostMemory, externalCPU: externalCPU, externalMemory: externalMemory,
	}, nil
}

func hostingCPUNano(value float64, field string, minimum float64, roundUp bool) (int64, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < minimum || value > maxCPUs {
		return 0, common.Classify(common.ErrValidation, &types.FieldError{Field: field, Err: errors.New("CPU value is outside the supported finite range")})
	}
	decimal, ok := new(big.Rat).SetString(strconv.FormatFloat(value, 'f', -1, 64))
	if !ok {
		return 0, common.Classify(common.ErrValidation, &types.FieldError{Field: field, Err: errors.New("CPU value cannot be represented")})
	}
	decimal.Mul(decimal, new(big.Rat).SetInt64(nanoCPUsPerCPU))
	whole, remainder := new(big.Int), new(big.Int)
	whole.QuoRem(decimal.Num(), decimal.Denom(), remainder)
	if roundUp && remainder.Sign() > 0 {
		whole.Add(whole, big.NewInt(1))
	}
	if !whole.IsInt64() {
		return 0, common.Classify(common.ErrValidation, &types.FieldError{Field: field, Err: errors.New("CPU value exceeds the accounting range")})
	}
	return whole.Int64(), nil
}

func hostingMemoryBytes(value int64, field string, minimum int64) (int64, error) {
	if value < minimum || value > maxResourceMiB {
		return 0, common.Classify(common.ErrValidation, &types.FieldError{Field: field, Err: errors.New("memory value is outside the supported MiB range")})
	}
	return value * bytesPerMiB, nil
}
