// Package controller reconciles ScheduledScale resources into Deployment scale
// changes.
package controller

import (
	"context"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	platformv1alpha1 "github.com/ahewoo/scheduled-scale-operator/api/v1alpha1"
	"github.com/ahewoo/scheduled-scale-operator/internal/scheduler"
	"github.com/ahewoo/scheduled-scale-operator/internal/validation"
)

// ScheduledScaleReconciler translates ScheduledScale schedules into scale
// changes on the referenced Deployment.
type ScheduledScaleReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// Clock is injectable for tests; nil means time.Now.
	Clock func() time.Time
}

// Reconcile evaluates the active schedule and applies the clamped replica count
// to the target Deployment. It requeues at the next minute boundary so cron
// entries take effect without waiting for an external event.
func (r *ScheduledScaleReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var ss platformv1alpha1.ScheduledScale
	if err := r.Get(ctx, req.NamespacedName, &ss); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if ss.Spec.Suspend {
		logger.V(1).Info("reconciliation suspended", "name", ss.Name)
		return ctrl.Result{}, nil
	}

	if err := validation.ValidateSpec(&ss.Spec); err != nil {
		return r.fail(ctx, &ss, "InvalidSpec", err.Error())
	}

	loc := time.UTC
	if ss.Spec.TimeZone != "" {
		loaded, err := time.LoadLocation(ss.Spec.TimeZone)
		if err != nil {
			return r.fail(ctx, &ss, "InvalidTimeZone", fmt.Sprintf("load time zone %q: %v", ss.Spec.TimeZone, err))
		}
		loc = loaded
	}

	now := time.Now()
	if r.Clock != nil {
		now = r.Clock()
	}
	now = now.In(loc)

	schedules := make([]scheduler.Schedule, 0, len(ss.Spec.Schedules))
	for _, entry := range ss.Spec.Schedules {
		schedules = append(schedules, scheduler.Schedule{
			Name:     entry.Name,
			Cron:     entry.Cron,
			Replicas: entry.Replicas,
		})
	}

	desired, active, matched, err := scheduler.DesiredReplicas(
		schedules, now, ss.Spec.MinReplicas, ss.Spec.MaxReplicas,
	)
	if err != nil {
		return r.fail(ctx, &ss, "InvalidSchedule", err.Error())
	}

	var deployment appsv1.Deployment
	targetKey := types.NamespacedName{Namespace: ss.Namespace, Name: ss.Spec.TargetRef.Name}
	if err := r.Get(ctx, targetKey, &deployment); err != nil {
		return r.fail(ctx, &ss, "TargetNotFound", err.Error())
	}

	current := int32(1)
	if deployment.Spec.Replicas != nil {
		current = *deployment.Spec.Replicas
	}

	if matched && current != desired {
		deployment.Spec.Replicas = &desired
		if err := r.Update(ctx, &deployment); err != nil {
			return ctrl.Result{}, err
		}
		logger.Info("scaled target deployment",
			"deployment", targetKey,
			"schedule", active,
			"from", current,
			"to", desired,
		)
	}

	ss.Status.ObservedGeneration = ss.Generation
	ss.Status.CurrentReplicas = current
	ss.Status.ActiveSchedule = active
	if matched {
		ss.Status.DesiredReplicas = desired
		ss.Status.LastScheduleTime = &metav1.Time{Time: now}
	}
	setCondition(&ss, metav1.ConditionTrue, "Reconciled", "schedule evaluated successfully")

	if err := r.Status().Update(ctx, &ss); err != nil {
		return ctrl.Result{}, err
	}

	next := now.Truncate(time.Minute).Add(time.Minute)
	return ctrl.Result{RequeueAfter: next.Sub(now)}, nil
}

// fail records a Ready=False condition and surfaces the reason in status.
func (r *ScheduledScaleReconciler) fail(ctx context.Context, ss *platformv1alpha1.ScheduledScale, reason, message string) (ctrl.Result, error) {
	setCondition(ss, metav1.ConditionFalse, reason, message)
	if err := r.Status().Update(ctx, ss); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func setCondition(ss *platformv1alpha1.ScheduledScale, status metav1.ConditionStatus, reason, message string) {
	meta.SetStatusCondition(&ss.Status.Conditions, metav1.Condition{
		Type:               "Ready",
		Status:             status,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: ss.Generation,
	})
}

// SetupWithManager registers the reconciler with the manager.
func (r *ScheduledScaleReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&platformv1alpha1.ScheduledScale{}).
		Complete(r)
}
