package finaljob

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// CapabilityProfile is the versioned capability contract the Producer
// negotiates with the remote Master before submitting a compiled V2 plan
// (ticket #140). Every list is fail-closed: an empty list in a non-default
// profile means the capability is not offered.
type CapabilityProfile struct {
	SchemaVersion          string   `json:"schema_version"`
	PlanVersions           []int    `json:"plan_versions"`
	VideoCodecs            []string `json:"video_codecs"`
	Containers             []string `json:"containers"`
	PixelFormats           []string `json:"pixel_formats"`
	EnvelopeSchemaVersions []string `json:"envelope_schema_versions"`
	CopyOnlyAssembler      bool     `json:"copy_only_assembler"`
}

// DefaultMasterCapabilities is the v2 contract currently deployed on Master.
func DefaultMasterCapabilities() CapabilityProfile {
	return CapabilityProfile{
		SchemaVersion:          "master.capabilities.v1",
		PlanVersions:           []int{2},
		VideoCodecs:            []string{"h264"},
		Containers:             []string{"mp4"},
		PixelFormats:           []string{"yuv420p"},
		EnvelopeSchemaVersions: []string{EnvelopeSchemaV1},
		CopyOnlyAssembler:      true,
	}
}

// PlanContractError is a deterministic contract refusal (HTTP 422 class). It
// carries the stable code and JSON path where one exists.
type PlanContractError struct {
	Code    string `json:"code"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

func (e *PlanContractError) Error() string {
	if e == nil {
		return ""
	}
	if e.Path != "" {
		return fmt.Sprintf("%s at %s: %s", e.Code, e.Path, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// DecodePlanV2Strict decodes exactly one JSON object with unknown fields
// rejected, validates the plan schema version and checks the negotiated
// capability profile. It performs no I/O and has no side effects: a refused
// document can never create a remote job.
func DecodePlanV2Strict(raw []byte, caps CapabilityProfile) (CompiledPlanV2, error) {
	var plan CompiledPlanV2
	if len(bytes.TrimSpace(raw)) == 0 {
		return plan, &PlanContractError{Code: "plan_json_invalid", Path: "$", Message: "compiled plan JSON is empty"}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		code := "plan_json_invalid"
		path := "$"
		msg := err.Error()
		if strings.Contains(strings.ToLower(msg), "unknown field") {
			code = "unknown_field"
			if idx := strings.Index(msg, "unknown field"); idx >= 0 {
				path = strings.Trim(msg[idx+len("unknown field"):], " \"")
			}
		}
		return CompiledPlanV2{}, &PlanContractError{Code: code, Path: path, Message: msg}
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return CompiledPlanV2{}, &PlanContractError{Code: "plan_json_trailing", Path: "$", Message: "trailing JSON data after compiled plan"}
	}
	if caps.SchemaVersion == "" {
		caps = DefaultMasterCapabilities()
	}
	if err := ValidatePlanCapabilities(plan, caps); err != nil {
		return CompiledPlanV2{}, err
	}
	return plan, nil
}

// ValidatePlanCapabilities returns the first capability/schema refusal for a
// decoded plan. It is deterministic and pure.
func ValidatePlanCapabilities(plan CompiledPlanV2, caps CapabilityProfile) error {
	if !containsInt(caps.PlanVersions, plan.PlanVersion) {
		return &PlanContractError{Code: "schema_version_unsupported", Path: "plan_version",
			Message: fmt.Sprintf("plan_version %d is not in supported versions %v", plan.PlanVersion, caps.PlanVersions)}
	}
	if !containsFold(caps.Containers, plan.Output.Container) {
		return &PlanContractError{Code: "capability_unsupported", Path: "output.container",
			Message: fmt.Sprintf("container %q is not supported by the Master (%v)", plan.Output.Container, caps.Containers)}
	}
	if !containsFold(caps.VideoCodecs, plan.Output.VideoCodec) {
		return &PlanContractError{Code: "capability_unsupported", Path: "output.video_codec",
			Message: fmt.Sprintf("video codec %q is not supported by the Master (%v)", plan.Output.VideoCodec, caps.VideoCodecs)}
	}
	if plan.Output.PixelFormat != "" && !containsFold(caps.PixelFormats, plan.Output.PixelFormat) {
		return &PlanContractError{Code: "capability_unsupported", Path: "output.pixel_format",
			Message: fmt.Sprintf("pixel format %q is not supported by the Master (%v)", plan.Output.PixelFormat, caps.PixelFormats)}
	}
	if caps.CopyOnlyAssembler && !plan.Output.ClosedGOP {
		return &PlanContractError{Code: "capability_unsupported", Path: "output.closed_gop",
			Message: "Master assembler is copy-only but the plan output does not declare closed_gop=true"}
	}
	return nil
}

func containsInt(values []int, want int) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func containsFold(values []string, want string) bool {
	want = strings.TrimSpace(want)
	for _, v := range values {
		if strings.EqualFold(strings.TrimSpace(v), want) {
			return true
		}
	}
	return false
}
