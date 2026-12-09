package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Marcuss-ops/PipelineGen/pkg/atomicwrite"
)

// deliverablesFile is the durable answer to "how many videos are still
// missing?". The 2026-12-09 session lost the count in chat and delivered three
// 5:30 videos against a 30-minute request; a ledger with slots makes "2 of 3"
// and "3 of 3" different facts that a command can prove.
type deliverablesFile struct {
	Version        int           `json:"version"`
	Batch          string        `json:"batch"`
	Project        string        `json:"project"`
	RequestedCount int           `json:"requested_count"`
	CreatedAt      string        `json:"created_at"`
	Delivered      []deliverable `json:"delivered"`
}

type deliverable struct {
	Slot         int    `json:"slot"`
	Title        string `json:"title,omitempty"`
	JobID        string `json:"job_id"`
	Payload      string `json:"payload,omitempty"`
	DriveFileID  string `json:"drive_file_id"`
	DriveWebLink string `json:"drive_web_link,omitempty"`
	DurationS    int    `json:"duration_s"`
	SHA256       string `json:"sha256"`
	DeliveredAt  string `json:"delivered_at"`
}

const deliverablesVersion = 1

var errDeliverablesIncomplete = errors.New("deliverables incomplete")

// repoRoot walks up from the working directory until it finds go.mod. The
// ledger lives beside the job payloads, not in the operator's cwd.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found above %s", dir)
		}
		dir = parent
	}
}

func defaultDeliverablesPath(batch string) (string, error) {
	root, err := repoRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "ops", "jobs", batch, "deliverables.json"), nil
}

func loadDeliverables(path string) (*deliverablesFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc deliverablesFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return &doc, nil
}

func validateDeliverables(doc *deliverablesFile) error {
	if doc == nil {
		return errors.New("deliverables document is nil")
	}
	if strings.TrimSpace(doc.Batch) == "" {
		return errors.New("batch is required")
	}
	if doc.RequestedCount < 1 {
		return errors.New("requested_count must be positive")
	}
	seen := make(map[int]bool, len(doc.Delivered))
	for _, d := range doc.Delivered {
		if d.Slot < 1 || d.Slot > doc.RequestedCount {
			return fmt.Errorf("slot %d is outside 1..%d", d.Slot, doc.RequestedCount)
		}
		if seen[d.Slot] {
			return fmt.Errorf("slot %d is recorded twice", d.Slot)
		}
		seen[d.Slot] = true
		if strings.TrimSpace(d.JobID) == "" {
			return fmt.Errorf("slot %d has no job_id", d.Slot)
		}
		if strings.TrimSpace(d.DriveFileID) == "" || len(strings.TrimSpace(d.SHA256)) != 64 {
			return fmt.Errorf("slot %d is not delivered: drive_file_id and a 64-char sha256 are required", d.Slot)
		}
		if d.DurationS <= 0 {
			return fmt.Errorf("slot %d has no positive duration_s", d.Slot)
		}
	}
	return nil
}

func saveDeliverables(path string, doc *deliverablesFile) error {
	if err := validateDeliverables(doc); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	return atomicwrite.WriteFile(path, encoded, 0o644)
}

func cmdBatch(args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(os.Stderr, "velox batch: usage: init|record|status")
		return exitUsage
	}
	switch args[0] {
	case "init":
		return cmdBatchInit(args[1:])
	case "record":
		return cmdBatchRecord(args[1:])
	case "status":
		return cmdBatchStatus(args[1:])
	case "verify":
		return cmdBatchVerify(args[1:])
	default:
		_, _ = fmt.Fprintf(os.Stderr, "velox batch: unknown subcommand %q\n", args[0])
		return exitUsage
	}
}

func cmdBatchInit(args []string) int {
	fs := flag.NewFlagSet("batch init", flag.ContinueOnError)
	batch := fs.String("batch", "", "batch name (also the ops/jobs/<name> directory)")
	project := fs.String("project", "", "project name")
	count := fs.Int("count", 0, "number of requested deliverables")
	path := fs.String("path", "", "explicit deliverables.json path")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *batch == "" || *project == "" || *count < 1 {
		_, _ = fmt.Fprintln(os.Stderr, "batch init: --batch, --project and --count >= 1 are required")
		return exitUsage
	}
	target := *path
	if target == "" {
		var err error
		target, err = defaultDeliverablesPath(*batch)
		if err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			return exitUsage
		}
	}
	if existing, err := loadDeliverables(target); err == nil && len(existing.Delivered) > 0 {
		_, _ = fmt.Fprintf(os.Stderr, "batch init: %s already records %d deliverable(s)\n", target, len(existing.Delivered))
		return exitFailure
	}
	doc := &deliverablesFile{
		Version: deliverablesVersion, Batch: *batch, Project: *project,
		RequestedCount: *count, CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Delivered: []deliverable{},
	}
	if err := saveDeliverables(target, doc); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return exitFailure
	}
	fmt.Printf("batch %s initialised: 0/%d delivered (%s)\n", *batch, *count, target)
	return exitOK
}

func cmdBatchRecord(args []string) int {
	fs := flag.NewFlagSet("batch record", flag.ContinueOnError)
	batch := fs.String("batch", "", "batch name")
	path := fs.String("path", "", "explicit deliverables.json path")
	slot := fs.Int("slot", 0, "1-based deliverable slot")
	title := fs.String("title", "", "deliverable title")
	jobID := fs.String("job", "", "job id")
	payload := fs.String("payload", "", "payload path")
	driveFile := fs.String("drive-file", "", "Drive file id")
	driveLink := fs.String("drive-link", "", "Drive web link")
	duration := fs.Int("duration-s", 0, "video duration in seconds")
	sha := fs.String("sha256", "", "artifact SHA-256")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *batch == "" || *slot < 1 || *jobID == "" || *driveFile == "" || *duration <= 0 || len(*sha) != 64 {
		_, _ = fmt.Fprintln(os.Stderr, "batch record: --batch, --slot, --job, --drive-file, --duration-s and a 64-char --sha256 are required")
		return exitUsage
	}
	target := *path
	if target == "" {
		var err error
		target, err = defaultDeliverablesPath(*batch)
		if err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			return exitUsage
		}
	}
	doc, err := loadDeliverables(target)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "batch record: %v\n", err)
		return exitFailure
	}
	if doc.Batch != *batch {
		_, _ = fmt.Fprintf(os.Stderr, "batch record: %s belongs to batch %q\n", target, doc.Batch)
		return exitFailure
	}
	for _, d := range doc.Delivered {
		if d.Slot == *slot {
			_, _ = fmt.Fprintf(os.Stderr, "batch record: slot %d is already recorded (job %s)\n", *slot, d.JobID)
			return exitFailure
		}
	}
	doc.Delivered = append(doc.Delivered, deliverable{
		Slot: *slot, Title: *title, JobID: *jobID, Payload: *payload,
		DriveFileID: *driveFile, DriveWebLink: *driveLink, DurationS: *duration,
		SHA256:      strings.ToLower(strings.TrimSpace(*sha)),
		DeliveredAt: time.Now().UTC().Format(time.RFC3339),
	})
	sort.Slice(doc.Delivered, func(i, j int) bool { return doc.Delivered[i].Slot < doc.Delivered[j].Slot })
	if err := saveDeliverables(target, doc); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return exitFailure
	}
	fmt.Printf("batch %s: slot %d recorded (%d/%d)\n", *batch, *slot, len(doc.Delivered), doc.RequestedCount)
	return exitOK
}

// verifyDeliverablesTree checks every ledger under root and returns one
// sentence per invalid file. The ledger is the only durable answer to "how
// many are missing?"; a malformed one is worse than an absent one because it
// looks authoritative.
func verifyDeliverablesTree(root string) (checked int, problems []string, err error) {
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || entry.Name() != "deliverables.json" {
			return nil
		}
		checked++
		doc, loadErr := loadDeliverables(path)
		if loadErr != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", path, loadErr))
			return nil
		}
		if validateErr := validateDeliverables(doc); validateErr != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", path, validateErr))
		}
		return nil
	})
	return checked, problems, err
}

// cmdBatchVerify is the CI/operator gate: every committed ledger must be
// schema-valid and slot-unique. Incomplete is not invalid — an in-flight
// batch is allowed to have empty slots.
func cmdBatchVerify(args []string) int {
	fs := flag.NewFlagSet("batch verify", flag.ContinueOnError)
	root := fs.String("root", filepath.Join("ops", "jobs"), "directory tree to scan for deliverables.json")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	checked, problems, err := verifyDeliverablesTree(*root)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "batch verify: %v\n", err)
		return exitFailure
	}
	if len(problems) > 0 {
		for _, problem := range problems {
			_, _ = fmt.Fprintln(os.Stderr, problem)
		}
		_, _ = fmt.Fprintf(os.Stderr, "batch verify: %d ledger(s) checked, %d invalid\n", checked, len(problems))
		return exitFailure
	}
	fmt.Printf("batch verify: %d ledger(s) OK\n", checked)
	return exitOK
}

func cmdBatchStatus(args []string) int {
	fs := flag.NewFlagSet("batch status", flag.ContinueOnError)
	batch := fs.String("batch", "", "batch name")
	path := fs.String("path", "", "explicit deliverables.json path")
	asJSON := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *batch == "" && *path == "" {
		_, _ = fmt.Fprintln(os.Stderr, "batch status: --batch or --path is required")
		return exitUsage
	}
	target := *path
	if target == "" {
		var err error
		target, err = defaultDeliverablesPath(*batch)
		if err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			return exitUsage
		}
	}
	doc, err := loadDeliverables(target)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "batch status: %v\n", err)
		return exitFailure
	}
	if err := validateDeliverables(doc); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "batch status: %s: %v\n", target, err)
		return exitFailure
	}
	if *asJSON {
		encoded, err := json.Marshal(doc)
		if err != nil {
			return exitFailure
		}
		fmt.Println(string(encoded))
	} else {
		fmt.Printf("batch %s  %d/%d consegnati\n", doc.Batch, len(doc.Delivered), doc.RequestedCount)
		bySlot := make(map[int]deliverable, len(doc.Delivered))
		for _, d := range doc.Delivered {
			bySlot[d.Slot] = d
		}
		for slot := 1; slot <= doc.RequestedCount; slot++ {
			if d, ok := bySlot[slot]; ok {
				fmt.Printf("  [x] %d  %-32s %02d:%02d  drive=%s job=%s\n",
					slot, d.Title, d.DurationS/60, d.DurationS%60, d.DriveFileID, d.JobID)
			} else {
				fmt.Printf("  [ ] %d  MANCANTE\n", slot)
			}
		}
	}
	if len(doc.Delivered) < doc.RequestedCount {
		return exitFailure
	}
	return exitOK
}
