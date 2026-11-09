// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package job

import (
	"context"
	"fmt"
	"time"

	"github.com/onexstack/onexstack/pkg/ptr"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"

	"{{ .M.ModuleName }}/internal/controller/{{ .Op.Set }}/job/providers/registry"
	{{ .Op.APIVersion }} "{{ .M.ModuleName }}/pkg/apis/{{ .Op.Group }}/{{ .Op.APIVersion }}"
)

const (
	controllerName = "job-controller"

	// providerPollInterval is how often a running job re-checks provider status.
	providerPollInterval = 10 * time.Second
)

// Reconciler reconciles a Job object, driving its lifecycle
// (Pending -> Running -> Succeeded/Failed). The actual execution is delegated to
// a registry.Provider resolved by job.spec.type (kubernetes or LLMTrain).
type Reconciler struct {
	client.Client
	Scheme *runtime.Scheme

	provider registry.Provider
}

// SetupWithManager sets up the controller with the manager.
func (r *Reconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	r.provider = newRealProviderControl(mgr.GetClient())

	return ctrl.NewControllerManagedBy(mgr).
		For(&{{ .Op.APIVersion }}.Job{}).
		Named(controllerName).
		WithOptions(options).
		Complete(r)
}

// Reconcile reads the state of a Job and drives it towards its desired state.
func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	job := &{{ .Op.APIVersion }}.Job{}
	if err := r.Get(ctx, req.NamespacedName, job); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	return r.sync(ctx, job)
}

// sync reconciles a single Job lifecycle using the provider backend.
func (r *Reconciler) sync(ctx context.Context, job *{{ .Op.APIVersion }}.Job) (ctrl.Result, error) {
	// A suspended job is not dispatched and any running workload is stopped.
	if job.Spec.Suspend {
		setJobCondition(job, {{ .Op.APIVersion }}.JobSuspended, corev1.ConditionTrue, "JobSuspended", "Job is suspended")
		job.Status.Phase = {{ .Op.APIVersion }}.JobPhasePending
		job.Status.StartedAt = nil
		if err := r.provider.Stop(ctx, job); err != nil {
			return ctrl.Result{}, err
		}
		if err := r.Status().Update(ctx, job); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}
	removeJobCondition(job, {{ .Op.APIVersion }}.JobSuspended)

	// Nothing to do once the job has reached a terminal state.
	if isJobFinished(job) {
		return ctrl.Result{}, nil
	}

	// Enforce the active deadline.
	if job.Spec.ActiveDeadlineSeconds != nil && job.Status.StartedAt != nil {
		deadline := job.Status.StartedAt.Add(time.Duration(*job.Spec.ActiveDeadlineSeconds) * time.Second)
		if time.Now().After(deadline) {
			message := fmt.Sprintf("job exceeded its activeDeadlineSeconds of %d", *job.Spec.ActiveDeadlineSeconds)
			setJobCondition(job, {{ .Op.APIVersion }}.JobFailed, corev1.ConditionTrue, {{ .Op.APIVersion }}.JobReasonDeadlineExceeded, message)
			job.Status.Phase = {{ .Op.APIVersion }}.JobPhaseFailed
			job.Status.ErrorMessage = ptr.To(message)
			now := metav1.Now()
			job.Status.EndedAt = &now
			_ = r.provider.Stop(ctx, job)
			if err := r.Status().Update(ctx, job); err != nil {
				return ctrl.Result{}, err
			}
			return ctrl.Result{}, nil
		}
	}

	// Start the job if it has not started yet.
	if job.Status.StartedAt == nil {
		if err := r.provider.Start(ctx, job); err != nil {
			return ctrl.Result{}, err
		}
		now := metav1.Now()
		job.Status.StartedAt = &now
		job.Status.Phase = {{ .Op.APIVersion }}.JobPhaseRunning
		if err := r.Status().Update(ctx, job); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: providerPollInterval}, nil
	}

	// Running: poll provider completion.
	status, err := r.provider.Status(ctx, job)
	if err != nil {
		return ctrl.Result{}, err
	}
	switch {
	case status.Succeeded:
		job.Status.Phase = {{ .Op.APIVersion }}.JobPhaseSucceeded
		setJobCondition(job, {{ .Op.APIVersion }}.JobComplete, corev1.ConditionTrue, "JobComplete", status.Message)
		now := metav1.Now()
		job.Status.EndedAt = &now
	case status.Finished && !status.Succeeded:
		job.Status.Phase = {{ .Op.APIVersion }}.JobPhaseFailed
		setJobCondition(job, {{ .Op.APIVersion }}.JobFailed, corev1.ConditionTrue, "JobFailed", status.Message)
		job.Status.ErrorMessage = ptr.To(status.Message)
		now := metav1.Now()
		job.Status.EndedAt = &now
	default:
		if err := r.Status().Update(ctx, job); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: providerPollInterval}, nil
	}

	if err := r.Status().Update(ctx, job); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func isJobFinished(job *{{ .Op.APIVersion }}.Job) bool {
	return job.Status.Phase == {{ .Op.APIVersion }}.JobPhaseSucceeded || job.Status.Phase == {{ .Op.APIVersion }}.JobPhaseFailed
}

func findJobCondition(conditions []{{ .Op.APIVersion }}.JobCondition, t {{ .Op.APIVersion }}.JobConditionType) *{{ .Op.APIVersion }}.JobCondition {
	for i := range conditions {
		if conditions[i].Type == t {
			return &conditions[i]
		}
	}
	return nil
}

func setJobCondition(job *{{ .Op.APIVersion }}.Job, conditionType {{ .Op.APIVersion }}.JobConditionType, status corev1.ConditionStatus, reason, message string) {
	now := metav1.Now()
	existing := findJobCondition(job.Status.Conditions, conditionType)
	if existing == nil {
		job.Status.Conditions = append(job.Status.Conditions, {{ .Op.APIVersion }}.JobCondition{
			Type:               conditionType,
			Status:             status,
			Reason:             reason,
			Message:            message,
			LastProbeTime:      now,
			LastTransitionTime: now,
		})
		return
	}
	if existing.Status != status {
		existing.LastTransitionTime = now
	}
	existing.Status = status
	existing.Reason = reason
	existing.Message = message
	existing.LastProbeTime = now
}

func removeJobCondition(job *{{ .Op.APIVersion }}.Job, conditionType {{ .Op.APIVersion }}.JobConditionType) {
	conditions := make([]{{ .Op.APIVersion }}.JobCondition, 0, len(job.Status.Conditions))
	for _, c := range job.Status.Conditions {
		if c.Type != conditionType {
			conditions = append(conditions, c)
		}
	}
	job.Status.Conditions = conditions
}