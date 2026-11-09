// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package cronjob

import (
	"context"
	"time"

	"github.com/onexstack/onexstack/pkg/ptr"
	"github.com/robfig/cron/v3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	{{ .Op.APIVersion }} "{{ .M.ModuleName }}/pkg/apis/{{ .Op.Group }}/{{ .Op.APIVersion }}"
)

const controllerName = "cronjob-controller"

// Reconciler reconciles a CronJob object.
type Reconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// SetupWithManager sets up the controller with the Manager. It watches the CronJob
// resource and the Job resources it owns.
func (r *Reconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&{{ .Op.APIVersion }}.CronJob{}).
		Owns(&{{ .Op.APIVersion }}.Job{}).
		Named(controllerName).
		WithOptions(options).
		Complete(r)
}

// Reconcile implements the reconciliation loop for a CronJob. It parses the
// schedule, creates the owned Job, and re-queues at the next scheduled time.
func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	cronJob := &{{ .Op.APIVersion }}.CronJob{}
	if err := r.Get(ctx, req.NamespacedName, cronJob); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if ptr.From(cronJob.Spec.Suspend) {
		return ctrl.Result{}, nil
	}

	schedule, err := cron.ParseStandard(cronJob.Spec.Schedule)
	if err != nil {
		return ctrl.Result{}, err
	}
	next := schedule.Next(time.Now())
	requeueAfter := time.Until(next)

	if err := r.reconcileJob(ctx, cronJob); err != nil {
		return ctrl.Result{}, err
	}

	cronJob.Status.LastScheduleTime = metav1.Now()
	if err := r.Status().Update(ctx, cronJob); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: requeueAfter}, nil
}

// reconcileJob creates or updates the Job owned by the CronJob. It uses a
// deterministic name so re-reconciliation is idempotent.
func (r *Reconciler) reconcileJob(ctx context.Context, cronJob *{{ .Op.APIVersion }}.CronJob) error {
	job := &{{ .Op.APIVersion }}.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      cronJob.Name + "-job",
			Namespace: cronJob.Namespace,
		},
	}

	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, job, func() error {
		job.Spec = cronJob.Spec.JobTemplate.Spec
		return controllerutil.SetControllerReference(cronJob, job, r.Scheme)
	})
	return err
}