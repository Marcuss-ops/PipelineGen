package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/pkg/atomicwrite"
)

// cmdPayloadUpgradeV3 converts one historical script.generate V2 payload to
// the canonical V3 wire format. It is deliberately offline: conversion never
// submits a job and never overwrites the input file.
func cmdPayloadUpgradeV3(args []string) int {
	fs, err := parseFlags(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox payload upgrade-v3: %v\n", err)
		return exitUsage
	}
	inPath, outPath := strings.TrimSpace(fs.get("in", "")), strings.TrimSpace(fs.get("out", ""))
	if inPath == "" || outPath == "" || len(fs.pos) != 0 {
		fmt.Fprintln(os.Stderr, "velox payload upgrade-v3: --in FILE and --out FILE are required")
		return exitUsage
	}
	inAbs, err := filepath.Abs(inPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox payload upgrade-v3: resolve input path: %v\n", err)
		return exitUsage
	}
	outAbs, err := filepath.Abs(outPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox payload upgrade-v3: resolve output path: %v\n", err)
		return exitUsage
	}
	if inAbs == outAbs {
		fmt.Fprintln(os.Stderr, "velox payload upgrade-v3: input and output must be different files")
		return exitUsage
	}
	if inInfo, statErr := os.Stat(inPath); statErr == nil {
		if outInfo, outStatErr := os.Stat(outPath); outStatErr == nil && os.SameFile(inInfo, outInfo) {
			fmt.Fprintln(os.Stderr, "velox payload upgrade-v3: input and output resolve to the same file")
			return exitUsage
		}
	}
	raw, err := os.ReadFile(inPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox payload upgrade-v3: read input: %v\n", err)
		return exitFailure
	}
	upgraded, err := upgradePayloadV2ToV3(raw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "velox payload upgrade-v3: %v\n", err)
		return exitFailure
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "velox payload upgrade-v3: create output directory: %v\n", err)
		return exitFailure
	}
	if err := atomicwrite.WriteFile(outPath, upgraded, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "velox payload upgrade-v3: write output: %v\n", err)
		return exitFailure
	}
	fmt.Printf("%s\n", outPath)
	return exitOK
}

// upgradePayloadV2ToV3 preserves unrelated JSON fields and rejects every
// ambiguous migration rather than choosing which duplicate value wins.
func upgradePayloadV2ToV3(raw []byte) ([]byte, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("decode V2 envelope: %w", err)
	}
	if envelope == nil {
		return nil, fmt.Errorf("envelope must be a JSON object")
	}
	var version int
	if err := json.Unmarshal(envelope["version"], &version); err != nil {
		return nil, fmt.Errorf("version must be integer 2: %w", err)
	}
	if version != 2 {
		return nil, fmt.Errorf("expected envelope version 2, got %d", version)
	}

	var items []map[string]json.RawMessage
	if err := json.Unmarshal(envelope["items"], &items); err != nil || items == nil {
		if err == nil {
			err = fmt.Errorf("items must be an array")
		}
		return nil, fmt.Errorf("decode items: %w", err)
	}
	var envelopeRefresh json.RawMessage
	if existing, ok := envelope["force_refresh"]; ok {
		envelopeRefresh = existing
	}
	for i, item := range items {
		if item == nil {
			return nil, fmt.Errorf("items[%d] must be an object", i)
		}
		if err := upgradeItemV2ToV3(item, i, &envelopeRefresh); err != nil {
			return nil, err
		}
	}
	if len(envelopeRefresh) > 0 {
		envelope["force_refresh"] = envelopeRefresh
	}
	envelope["version"] = json.RawMessage("3")
	envelope["items"], _ = json.Marshal(items)
	encoded, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode V3 envelope: %w", err)
	}
	return append(encoded, '\n'), nil
}

func upgradeItemV2ToV3(item map[string]json.RawMessage, index int, envelopeRefresh *json.RawMessage) error {
	ref := fmt.Sprintf("items[%d]", index)
	params, err := decodeObjectField(item, "script_params", ref)
	if err != nil {
		return err
	}
	output, err := decodeObjectField(item, "output", ref)
	if err != nil {
		return err
	}
	presentation, err := decodeObjectField(item, "map_presentation", ref)
	if err != nil {
		return err
	}

	if legacy, ok := params["force_refresh"]; ok {
		if len(*envelopeRefresh) != 0 {
			equal, err := equalJSON(*envelopeRefresh, legacy)
			if err != nil {
				return fmt.Errorf("%s.script_params.force_refresh: compare values: %w", ref, err)
			}
			if !equal {
				return fmt.Errorf("%s.script_params.force_refresh conflicts with envelope force_refresh", ref)
			}
		} else {
			*envelopeRefresh = legacy
		}
		delete(params, "force_refresh")
	}
	if legacy, ok := params["voiceover_group"]; ok {
		if err := moveField(output, "voiceover_group", legacy, ref+".script_params.voiceover_group", ref+".output.voiceover_group"); err != nil {
			return err
		}
		delete(params, "voiceover_group")
	}
	if legacy, ok := output["audio"]; ok {
		if err := moveField(item, "audio", legacy, ref+".output.audio", ref+".audio"); err != nil {
			return err
		}
		delete(output, "audio")
	}
	for _, field := range []struct{ legacy, canonical string }{
		{"map_type", "style"},
		{"map_camera_animation", "camera"},
	} {
		if legacy, ok := item[field.legacy]; ok {
			if err := moveField(presentation, field.canonical, legacy, ref+"."+field.legacy, ref+".map_presentation."+field.canonical); err != nil {
				return err
			}
			delete(item, field.legacy)
		}
	}
	// V3 map composition owns label placement and has no caller-controlled
	// label-animation field. Drop the retired spelling.
	delete(item, "map_label_animation")

	paramsRaw, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("%s.script_params: encode migrated object: %w", ref, err)
	}
	outputRaw, err := json.Marshal(output)
	if err != nil {
		return fmt.Errorf("%s.output: encode migrated object: %w", ref, err)
	}
	presentationRaw, err := json.Marshal(presentation)
	if err != nil {
		return fmt.Errorf("%s.map_presentation: encode migrated object: %w", ref, err)
	}
	if len(params) > 0 || hasRawObject(item["script_params"]) {
		item["script_params"] = paramsRaw
	}
	if len(output) > 0 || hasRawObject(item["output"]) {
		item["output"] = outputRaw
	}
	if len(presentation) > 0 || hasRawObject(item["map_presentation"]) {
		item["map_presentation"] = presentationRaw
	}
	return nil
}

func decodeObjectField(parent map[string]json.RawMessage, key, ref string) (map[string]json.RawMessage, error) {
	raw, ok := parent[key]
	if !ok {
		return map[string]json.RawMessage{}, nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		if err == nil {
			err = fmt.Errorf("must be an object")
		}
		return nil, fmt.Errorf("%s.%s: %w", ref, key, err)
	}
	return object, nil
}

func moveField(object map[string]json.RawMessage, key string, legacy json.RawMessage, legacyPath, canonicalPath string) error {
	if canonical, ok := object[key]; ok {
		equal, err := equalJSON(canonical, legacy)
		if err != nil {
			return fmt.Errorf("%s: compare with %s: %w", legacyPath, canonicalPath, err)
		}
		if !equal {
			return fmt.Errorf("%s conflicts with %s", legacyPath, canonicalPath)
		}
		return nil
	}
	object[key] = legacy
	return nil
}

func equalJSON(left, right json.RawMessage) (bool, error) {
	var leftValue, rightValue any
	leftDecoder := json.NewDecoder(bytes.NewReader(left))
	leftDecoder.UseNumber()
	if err := leftDecoder.Decode(&leftValue); err != nil {
		return false, err
	}
	rightDecoder := json.NewDecoder(bytes.NewReader(right))
	rightDecoder.UseNumber()
	if err := rightDecoder.Decode(&rightValue); err != nil {
		return false, err
	}
	return reflect.DeepEqual(leftValue, rightValue), nil
}

func hasRawObject(raw json.RawMessage) bool {
	var object map[string]json.RawMessage
	return json.Unmarshal(raw, &object) == nil && object != nil
}
