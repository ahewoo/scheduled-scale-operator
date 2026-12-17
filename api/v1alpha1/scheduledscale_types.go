// Package v1alpha1 contains the ScheduledScale API types.
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/scheme"
)

var (
	// GroupVersion is the group and version for ScheduledScale resources.
	GroupVersion = schema.GroupVersion{Group: "platform.ahewoo.dev", Version: "v1alpha1"}

	// SchemeBuilder registers the API types with a runtime scheme.
	SchemeBuilder = &scheme.Builder{GroupVersion: GroupVersion}

	// AddToScheme adds the ScheduledScale types to a scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)

func init() {
	SchemeBuilder.Register(&ScheduledScale{}, &ScheduledScaleList{})
}

// TargetReference points at the scalable resource managed by a ScheduledScale.
type TargetReference struct {
	// APIVersion of the target resource, for example apps/v1.
	APIVersion string `json:"apiVersion"`
	// Kind of the target resource. Deployment is the supported target.
	Kind string `json:"kind"`
	// Name of the target resource in the same namespace as the ScheduledScale.
	Name string `json:"name"`
}

// Schedule maps a cron expression to a desired replica count.
type Schedule struct {
	// Name identifies the schedule in status and events.
	Name string `json:"name"`
	// Cron is a five-field expression: minute hour day-of-month month day-of-week.
	Cron string `json:"cron"`
	// Replicas is the desired replica count while the schedule is active.
	Replicas int32 `json:"replicas"`
}

// ScheduledScaleSpec defines the desired state of a ScheduledScale.
type ScheduledScaleSpec struct {
	// TargetRef identifies the Deployment to scale.
	TargetRef TargetReference `json:"targetRef"`
	// MinReplicas is the lower bound applied to every scheduled replica count.
	// +kubebuilder:validation:Minimum=0
	MinReplicas int32 `json:"minReplicas"`
	// MaxReplicas is the upper bound applied to every scheduled replica count.
	// +kubebuilder:validation:Minimum=0
	MaxReplicas int32 `json:"maxReplicas"`
	// TimeZone is an IANA time zone name used to evaluate schedules.
	// +kubebuilder:default="UTC"
	TimeZone string `json:"timeZone,omitempty"`
	// Schedules are evaluated in order; the first matching entry wins.
	Schedules []Schedule `json:"schedules"`
	// Suspend pauses reconciliation while keeping the current replica count.
	Suspend bool `json:"suspend,omitempty"`
}

// ScheduledScaleStatus reports the last observed scheduling decision.
type ScheduledScaleStatus struct {
	// ObservedGeneration is the metadata.generation last reconciled.
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
	// CurrentReplicas is the replica count observed before this reconcile.
	CurrentReplicas int32 `json:"currentReplicas,omitempty"`
	// DesiredReplicas is the clamped count requested by the active schedule.
	DesiredReplicas int32 `json:"desiredReplicas,omitempty"`
	// ActiveSchedule is the name of the schedule that matched, if any.
	ActiveSchedule string `json:"activeSchedule,omitempty"`
	// LastScheduleTime is when an active schedule was last applied.
	LastScheduleTime *metav1.Time `json:"lastScheduleTime,omitempty"`
	// Conditions report reconciliation state using the Ready condition.
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced

// ScheduledScale is the Schema for the scheduledscales API.
type ScheduledScale struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ScheduledScaleSpec   `json:"spec,omitempty"`
	Status ScheduledScaleStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ScheduledScaleList contains a list of ScheduledScale resources.
type ScheduledScaleList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ScheduledScale `json:"items"`
}
