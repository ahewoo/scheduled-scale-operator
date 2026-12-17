// Package validation holds semantic checks for ScheduledScale resources that
// run before the controller mutates any target workload.
package validation

import (
	"fmt"
	"strings"

	platformv1alpha1 "github.com/ahewoo/scheduled-scale-operator/api/v1alpha1"
	"github.com/ahewoo/scheduled-scale-operator/internal/scheduler"
)

// ValidateSpec returns an error when spec cannot be reconciled safely.
func ValidateSpec(spec *platformv1alpha1.ScheduledScaleSpec) error {
	if strings.TrimSpace(spec.TargetRef.Name) == "" {
		return fmt.Errorf("targetRef.name must be set")
	}
	if spec.TargetRef.Kind != "Deployment" {
		return fmt.Errorf("targetRef.kind %q is not supported, only Deployment", spec.TargetRef.Kind)
	}
	if spec.MinReplicas < 0 {
		return fmt.Errorf("minReplicas must be >= 0, got %d", spec.MinReplicas)
	}
	if spec.MaxReplicas < spec.MinReplicas {
		return fmt.Errorf("maxReplicas (%d) must be >= minReplicas (%d)", spec.MaxReplicas, spec.MinReplicas)
	}
	if len(spec.Schedules) == 0 {
		return fmt.Errorf("at least one schedule is required")
	}

	seen := make(map[string]struct{}, len(spec.Schedules))
	for i, entry := range spec.Schedules {
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			return fmt.Errorf("schedules[%d].name must be set", i)
		}
		if _, duplicate := seen[name]; duplicate {
			return fmt.Errorf("duplicate schedule name %q", name)
		}
		seen[name] = struct{}{}

		if _, err := scheduler.Compile(entry.Cron); err != nil {
			return fmt.Errorf("schedules[%d] (%s) has invalid cron %q: %w", i, name, entry.Cron, err)
		}
		if entry.Replicas < 0 {
			return fmt.Errorf("schedules[%d] (%s) replicas must be >= 0, got %d", i, name, entry.Replicas)
		}
	}

	return nil
}
