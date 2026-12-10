package modelcatalog

import (
	"fmt"
	"slices"
	"sync"
)

type LabelCollection struct {
	mu sync.RWMutex

	// originOrder preserves insertion order of origins that currently hold labels.
	originOrder []string

	// byOrigin maps each origin (file path) to the labels it contributed.
	byOrigin map[string][]map[string]*string
}

func NewLabelCollection() *LabelCollection {
	return &LabelCollection{
		originOrder: []string{},
		byOrigin:    map[string][]map[string]*string{},
	}
}

// Merge adds labels from one origin (ordinarily, a file path), completely
// replacing anything that was previously from that origin.
// Returns an error if:
//   - duplicate label names exist within newLabels
//   - a label name conflicts with an existing label from a different origin
func (lc *LabelCollection) Merge(origin string, newLabels []map[string]any) error {
	newLabelNames := make(map[any]bool, len(newLabels))
	for _, newLabel := range newLabels {
		if name, ok := newLabel["name"]; ok {
			_, isStr := name.(string)
			if !isStr && name != nil {
				return fmt.Errorf("unknown name type: %v", name)
			}

			if newLabelNames[name] {
				return fmt.Errorf("duplicate label name '%v' within the same origin", name)
			}
			newLabelNames[name] = true
		}
	}

	lc.mu.Lock()
	defer lc.mu.Unlock()

	// Build a map of existing label names from OTHER origins (excluding this origin)
	// This allows us to validate BEFORE mutating state
	existingNamesFromOtherOrigins := make(map[any]bool)
	for otherOrigin, originLabels := range lc.byOrigin {
		if otherOrigin == origin {
			continue
		}
		for _, label := range originLabels {
			if name, ok := label["name"]; ok {
				if name == nil {
					existingNamesFromOtherOrigins[nil] = true
				} else {
					existingNamesFromOtherOrigins[*name] = true
				}
			}
		}
	}

	// Validate conflicts and prepare labels to add in a single pass
	labelsToAdd := make([]map[string]*string, 0, len(newLabels))
	for _, newLabel := range newLabels {
		// Check for conflicts with other origins
		if name, ok := newLabel["name"]; ok {
			if existingNamesFromOtherOrigins[name] {
				return fmt.Errorf("label with name '%s' already exists from another origin", name)
			}
		}

		// Verify that every key is a string, except for name which can be nil
		newLabelSP := make(map[string]*string, len(newLabel))
		newLabelSP["name"] = nil // default
		for k, v := range newLabel {
			if k == "name" && v == nil {
				continue
			}

			str, ok := v.(string)
			if !ok {
				return fmt.Errorf("label '%v' has invalid property %q, type %T", newLabel["name"], k, v)
			}
			newLabelSP[k] = &str
		}

		labelsToAdd = append(labelsToAdd, newLabelSP)
	}

	// All validation passed, now proceed with mutation
	if len(labelsToAdd) > 0 {
		if _, exists := lc.byOrigin[origin]; !exists {
			lc.originOrder = append(lc.originOrder, origin)
		}
		lc.byOrigin[origin] = labelsToAdd
	} else {
		delete(lc.byOrigin, origin)
		lc.originOrder = slices.DeleteFunc(lc.originOrder, func(o string) bool {
			return o == origin
		})
	}

	return nil
}

func (lc *LabelCollection) All() []map[string]any {
	lc.mu.RLock()
	defer lc.mu.RUnlock()

	total := 0
	for _, origin := range lc.originOrder {
		total += len(lc.byOrigin[origin])
	}

	result := make([]map[string]any, 0, total)
	for _, origin := range lc.originOrder {
		for _, label := range lc.byOrigin[origin] {
			copied := make(map[string]any, len(label))
			for k, v := range label {
				if v == nil {
					copied[k] = nil
				} else {
					copied[k] = *v
				}
			}
			result = append(result, copied)
		}
	}
	return result
}
