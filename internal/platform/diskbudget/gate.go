// Package diskbudget is the shared, process-wide admission gate for disk
// capacity and inodes (ticket #136).
//
// The gate is deliberately independent from SQLite and from any single job
// capability: every heavy producer (longform script.generate, ingest staging,
// maintenance) must reserve bytes/inodes against the same mount ledger before
// it starts. Reservations carry a TTL so a crashed worker cannot pin capacity
// forever, and a mount that crossed the stop threshold stays closed until
// usage falls below stop-hysteresis (no flap between 89% and 91%).
package diskbudget

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

const (
	DefaultWarningPercent    = 80.0
	DefaultStopPercent       = 90.0
	DefaultHysteresisPercent = 5.0
	DefaultReserveBytes      = int64(512 << 20) // 512 MiB headroom for DB/WAL/outbox
	DefaultMinFreeInodes     = uint64(1000)
	DefaultReservationTTL    = 30 * time.Minute
	DefaultRetryAfter        = 30 * time.Second
)

// Config is the mount admission policy. Percentages are percentages of the
// filesystem (0-100). ReserveBytes is an additional floor kept free in
// addition to the caller's estimate.
type Config struct {
	Path              string
	WarningPercent    float64
	StopPercent       float64
	HysteresisPercent float64
	ReserveBytes      int64
	MinFreeInodes     uint64
	ReservationTTL    time.Duration
	RetryAfter        time.Duration
}

// MountUsage is the filesystem snapshot at the gate path. Bytes/inodes are
// unsigned because statfs reports them that way.
type MountUsage struct {
	TotalBytes  uint64 `json:"total_bytes"`
	FreeBytes   uint64 `json:"free_bytes"`
	TotalInodes uint64 `json:"total_inodes"`
	FreeInodes  uint64 `json:"free_inodes"`
}

// Options holds test seams. Production callers pass the zero value.
type Options struct {
	Now      func() time.Time
	Statfs   func(path string) (MountUsage, error)
	MountKey func(path string) (string, error)
}

// Reason classifies a rejected admission.
type Reason string

const (
	ReasonStopThreshold  Reason = "stop_threshold"
	ReasonStopHysteresis Reason = "stop_hysteresis"
	ReasonDiskSpace      Reason = "disk_space"
	ReasonInodes         Reason = "inodes"
	ReasonStatfs         Reason = "statfs_error"
)

// CapacityError is returned when admission is denied. Callers should type
// match it (errors.As) and surface Reason/Remediation; it is never a silent
// success.
type CapacityError struct {
	Reason         Reason        `json:"reason"`
	Path           string        `json:"path"`
	Mount          string        `json:"mount"`
	UsedPercent    float64       `json:"used_percent"`
	FreeBytes      uint64        `json:"free_bytes"`
	EffectiveFree  uint64        `json:"effective_free_bytes"`
	ReservedBytes  int64         `json:"reserved_bytes"`
	EstimateBytes  int64         `json:"estimate_bytes"`
	FreeInodes     uint64        `json:"free_inodes"`
	EstimateInodes uint64        `json:"estimate_inodes"`
	RetryAfter     time.Duration `json:"retry_after"`
	Remediation    string        `json:"remediation"`
	Err            error         `json:"-"`
}

func (e *CapacityError) Error() string {
	if e == nil {
		return "disk admission denied"
	}
	if e.Err != nil {
		return fmt.Sprintf("disk admission denied on %s: %s: %v", e.Path, e.Reason, e.Err)
	}
	return fmt.Sprintf("disk admission denied on %s: %s (used=%.1f%% free=%dB effective=%dB estimate=%dB inodes_free=%d)",
		e.Path, e.Reason, e.UsedPercent, e.FreeBytes, e.EffectiveFree, e.EstimateBytes, e.FreeInodes)
}

func (e *CapacityError) Unwrap() error { return e.Err }

// Snapshot is the observable state of the mount ledger, suitable for /ready
// or maintenance reports.
type Snapshot struct {
	Path               string  `json:"path"`
	Mount              string  `json:"mount"`
	UsedPercent        float64 `json:"used_percent"`
	Warning            bool    `json:"warning"`
	Blocked            bool    `json:"blocked"`
	FreeBytes          uint64  `json:"free_bytes"`
	ReservedBytes      int64   `json:"reserved_bytes"`
	EffectiveFree      uint64  `json:"effective_free_bytes"`
	FreeInodes         uint64  `json:"free_inodes"`
	ActiveReservations int     `json:"active_reservations"`
}

type reservation struct {
	id             uint64
	owner          string
	mount          string
	estimateBytes  int64
	estimateInodes uint64
	expiresAt      time.Time
}

// Gate serialises reservations for the mount backing Config.Path.
type Gate struct {
	cfg  Config
	opts Options

	mu           sync.Mutex
	nextID       uint64
	reservations map[uint64]*reservation
	// blocked is the hysteresis latch per mount: true after the stop threshold
	// was crossed until usage drops below stop-hysteresis.
	blocked map[string]bool
	warning map[string]bool
}

// New validates Config and constructs the gate.
func New(cfg Config, opts Options) (*Gate, error) {
	if filepath.Clean(cfg.Path) == "" || cfg.Path == "" {
		return nil, fmt.Errorf("diskbudget: path is required")
	}
	if cfg.WarningPercent <= 0 {
		cfg.WarningPercent = DefaultWarningPercent
	}
	if cfg.StopPercent <= 0 {
		cfg.StopPercent = DefaultStopPercent
	}
	if cfg.HysteresisPercent < 0 {
		return nil, fmt.Errorf("diskbudget: hysteresis_percent must not be negative")
	}
	if cfg.HysteresisPercent == 0 {
		cfg.HysteresisPercent = DefaultHysteresisPercent
	}
	if cfg.WarningPercent >= cfg.StopPercent {
		return nil, fmt.Errorf("diskbudget: warning_percent (%.1f) must be below stop_percent (%.1f)", cfg.WarningPercent, cfg.StopPercent)
	}
	if cfg.HysteresisPercent >= cfg.StopPercent {
		return nil, fmt.Errorf("diskbudget: hysteresis_percent (%.1f) must be below stop_percent (%.1f)", cfg.HysteresisPercent, cfg.StopPercent)
	}
	if cfg.ReserveBytes < 0 {
		return nil, fmt.Errorf("diskbudget: reserve_bytes must not be negative")
	}
	if cfg.ReserveBytes == 0 {
		cfg.ReserveBytes = DefaultReserveBytes
	}
	if cfg.MinFreeInodes == 0 {
		cfg.MinFreeInodes = DefaultMinFreeInodes
	}
	if cfg.ReservationTTL <= 0 {
		cfg.ReservationTTL = DefaultReservationTTL
	}
	if cfg.RetryAfter <= 0 {
		cfg.RetryAfter = DefaultRetryAfter
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Statfs == nil {
		opts.Statfs = syscallStatfs
	}
	if opts.MountKey == nil {
		opts.MountKey = syscallMountKey
	}
	return &Gate{
		cfg:          cfg,
		opts:         opts,
		reservations: make(map[uint64]*reservation),
		blocked:      make(map[string]bool),
		warning:      make(map[string]bool),
	}, nil
}

// Lease is one held reservation. Release is idempotent and safe to defer.
type Lease struct {
	gate  *Gate
	id    uint64
	mount string
	owner string
	once  sync.Once
}

// Release frees the reservation. It does not fail: an already expired or
// released lease is a no-op.
func (l *Lease) Release() {
	if l == nil || l.gate == nil {
		return
	}
	l.once.Do(func() { l.gate.release(l.id) })
}

// Owner returns the job/owner identifier the lease was reserved for.
func (l *Lease) Owner() string {
	if l == nil {
		return ""
	}
	return l.owner
}

func (g *Gate) release(id uint64) {
	g.mu.Lock()
	delete(g.reservations, id)
	g.mu.Unlock()
}

// Acquire reserves estimateBytes/estimateInodes on the mount or returns a
// typed *CapacityError. owner must be non-empty so duplicate holders are
// distinguishable in the ledger.
func (g *Gate) Acquire(owner string, estimateBytes int64, estimateInodes uint64) (*Lease, error) {
	if g == nil {
		return nil, fmt.Errorf("diskbudget: nil gate")
	}
	if owner == "" {
		return nil, fmt.Errorf("diskbudget: owner is required")
	}
	if estimateBytes < 0 {
		return nil, fmt.Errorf("diskbudget: estimate_bytes must not be negative")
	}
	usage, err := g.opts.Statfs(g.cfg.Path)
	if err != nil {
		return nil, &CapacityError{
			Reason:      ReasonStatfs,
			Path:        g.cfg.Path,
			RetryAfter:  g.cfg.RetryAfter,
			Remediation: "verify the data mount is mounted and readable before admitting work",
			Err:         err,
		}
	}
	mount, err := g.opts.MountKey(g.cfg.Path)
	if err != nil {
		return nil, &CapacityError{
			Reason:      ReasonStatfs,
			Path:        g.cfg.Path,
			RetryAfter:  g.cfg.RetryAfter,
			Remediation: "verify the data mount identity and permissions",
			Err:         err,
		}
	}
	if usage.TotalBytes == 0 {
		return nil, &CapacityError{
			Reason:      ReasonStatfs,
			Path:        g.cfg.Path,
			Mount:       mount,
			RetryAfter:  g.cfg.RetryAfter,
			Remediation: "filesystem reports zero total bytes",
			Err:         errors.New("zero total bytes"),
		}
	}
	now := g.opts.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pruneExpiredLocked(now)

	usedPercent := 100 * (1 - float64(usage.FreeBytes)/float64(usage.TotalBytes))
	var reservedBytes int64
	var reservedInodes uint64
	for _, r := range g.reservations {
		if r.mount != mount {
			continue
		}
		reservedBytes += r.estimateBytes
		reservedInodes += r.estimateInodes
	}
	effectiveFree := uint64(0)
	if usage.FreeBytes > uint64(maxInt64(reservedBytes, 0)) {
		effectiveFree = usage.FreeBytes - uint64(maxInt64(reservedBytes, 0))
	}
	effectiveFreeInodes := uint64(0)
	if usage.FreeInodes > reservedInodes {
		effectiveFreeInodes = usage.FreeInodes - reservedInodes
	}

	wasBlocked := g.blocked[mount]
	latched := wasBlocked
	if usedPercent >= g.cfg.StopPercent {
		latched = true
	} else if wasBlocked && usedPercent <= g.cfg.StopPercent-g.cfg.HysteresisPercent {
		latched = false
	}
	g.blocked[mount] = latched
	g.warning[mount] = usedPercent >= g.cfg.WarningPercent

	deny := func(reason Reason, remediation string) (*Lease, error) {
		return nil, &CapacityError{
			Reason:         reason,
			Path:           g.cfg.Path,
			Mount:          mount,
			UsedPercent:    usedPercent,
			FreeBytes:      usage.FreeBytes,
			EffectiveFree:  effectiveFree,
			ReservedBytes:  reservedBytes,
			EstimateBytes:  estimateBytes,
			FreeInodes:     usage.FreeInodes,
			EstimateInodes: estimateInodes,
			RetryAfter:     g.cfg.RetryAfter,
			Remediation:    remediation,
		}
	}
	if latched {
		reason := ReasonStopThreshold
		if usedPercent < g.cfg.StopPercent {
			reason = ReasonStopHysteresis
		}
		return deny(reason, fmt.Sprintf("free disk space or raise capacity; resume only below %.1f%% used", g.cfg.StopPercent-g.cfg.HysteresisPercent))
	}
	neededBytes := uint64(maxInt64(estimateBytes, 0)) + uint64(g.cfg.ReserveBytes)
	if effectiveFree < neededBytes {
		return deny(ReasonDiskSpace, "free rebuildable cache/logs or move artifacts; wait for in-flight reservations to release")
	}
	if effectiveFreeInodes < estimateInodes+g.cfg.MinFreeInodes {
		return deny(ReasonInodes, "free inodes by pruning old artifacts/temp files")
	}

	g.nextID++
	lease := &Lease{gate: g, id: g.nextID, mount: mount, owner: owner}
	g.reservations[g.nextID] = &reservation{
		id:             g.nextID,
		owner:          owner,
		mount:          mount,
		estimateBytes:  estimateBytes,
		estimateInodes: estimateInodes,
		expiresAt:      now.Add(g.cfg.ReservationTTL),
	}
	return lease, nil
}

// Snapshot returns the current ledger state for the configured mount. It
// refreshes statfs so callers can alert on WAL/capacity trends.
func (g *Gate) Snapshot() Snapshot {
	if g == nil {
		return Snapshot{}
	}
	usage, err := g.opts.Statfs(g.cfg.Path)
	if err != nil {
		return Snapshot{Path: g.cfg.Path}
	}
	mount, _ := g.opts.MountKey(g.cfg.Path)
	now := g.opts.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pruneExpiredLocked(now)
	var reservedBytes int64
	active := 0
	for _, r := range g.reservations {
		if r.mount != mount {
			continue
		}
		reservedBytes += r.estimateBytes
		active++
	}
	usedPercent := 0.0
	if usage.TotalBytes > 0 {
		usedPercent = 100 * (1 - float64(usage.FreeBytes)/float64(usage.TotalBytes))
	}
	effective := uint64(0)
	if usage.FreeBytes > uint64(maxInt64(reservedBytes, 0)) {
		effective = usage.FreeBytes - uint64(maxInt64(reservedBytes, 0))
	}
	if usedPercent >= g.cfg.StopPercent {
		g.blocked[mount] = true
	}
	if usedPercent >= g.cfg.WarningPercent {
		g.warning[mount] = true
	} else if usedPercent < g.cfg.WarningPercent {
		g.warning[mount] = false
	}
	return Snapshot{
		Path:               g.cfg.Path,
		Mount:              mount,
		UsedPercent:        usedPercent,
		Warning:            g.warning[mount],
		Blocked:            g.blocked[mount],
		FreeBytes:          usage.FreeBytes,
		ReservedBytes:      reservedBytes,
		EffectiveFree:      effective,
		FreeInodes:         usage.FreeInodes,
		ActiveReservations: active,
	}
}

func (g *Gate) pruneExpiredLocked(now time.Time) {
	for id, r := range g.reservations {
		if !r.expiresAt.After(now) {
			delete(g.reservations, id)
		}
	}
}

func maxInt64(v, floor int64) int64 {
	if v < floor {
		return floor
	}
	return v
}

func syscallStatfs(path string) (MountUsage, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return MountUsage{}, err
	}
	bsize := uint64(st.Bsize)
	if bsize == 0 {
		return MountUsage{}, errors.New("statfs returned zero block size")
	}
	return MountUsage{
		TotalBytes:  st.Blocks * bsize,
		FreeBytes:   st.Bavail * bsize,
		TotalInodes: st.Files,
		FreeInodes:  st.Ffree,
	}, nil
}

func syscallMountKey(path string) (string, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return "", err
	}
	return fmt.Sprintf("dev:%d", uint64(st.Dev)), nil
}
