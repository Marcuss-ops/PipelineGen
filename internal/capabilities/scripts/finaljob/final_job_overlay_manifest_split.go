package finaljob

import (
	"bytes"
	"encoding/json"
	"fmt"

	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

func finalJobOverlayManifestToLegacy(manifest *kerneljob.OverlayManifestV1) (map[string]any, error) {
	if manifest == nil {
		return nil, nil
	}
	value, err := finalJobOverlayDTOToLegacy(manifest)
	if err != nil {
		return nil, err
	}
	legacy, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("final_job overlay manifest DTO has an invalid wire shape")
	}
	return legacy, nil
}

func finalJobOverlayDTOToLegacy(value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode final_job overlay compatibility DTO: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var legacy any
	if err := decoder.Decode(&legacy); err != nil {
		return nil, fmt.Errorf("decode final_job overlay compatibility DTO: %w", err)
	}
	normalizeOverlayLegacyNumbers(legacy)
	return legacy, nil
}

func normalizeOverlayLegacyNumbers(value any) {
	switch typed := value.(type) {
	case json.Number:
		return
	case map[string]any:
		for key, item := range typed {
			if number, ok := item.(json.Number); ok {
				if integer, err := number.Int64(); err == nil {
					if key == "track" || key == "z_index" || key == "audio_streams" || key == "width" || key == "height" || key == "fps_num" || key == "fps_den" {
						typed[key] = int(integer)
					} else {
						typed[key] = integer
					}
					continue
				}
				if decimal, err := number.Float64(); err == nil {
					typed[key] = decimal
					continue
				}
			}
			normalizeOverlayLegacyNumbers(item)
		}
	case []any:
		for _, item := range typed {
			normalizeOverlayLegacyNumbers(item)
		}
	}
}
