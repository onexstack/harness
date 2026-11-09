// Copyright 2022 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file. The original repo for
// this file is https://github.com/onexstack/onex.
//

package {{ .Op.APIVersion }}

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// CronJob represents the configuration of a single cron job.
type CronJob struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// Spec defines the desired behavior of the CronJob.
	Spec CronJobSpec `json:"spec,omitempty"`

	// Status is the most recently observed status of the CronJob.
	Status CronJobStatus `json:"status,omitempty"`
}

// CronJobSpec describes how the cron job execution will look like.
type CronJobSpec struct {
	// Schedule is the cron expression that defines the job's schedule.
	Schedule string `json:"schedule,omitempty"`

	// Suspend specifies whether the CronJob controller should create Jobs or not.
	// +optional
	Suspend *bool `json:"suspend,omitempty"`

	// JobTemplate describes the Job that will be created when executing a CronJob.
	JobTemplate JobTemplateSpec `json:"jobTemplate,omitempty"`
}

// JobTemplateSpec describes the template used to build the Job.
type JobTemplateSpec struct {
	Spec JobSpec `json:"spec,omitempty"`
}

// CronJobStatus represents the current state of a cron job.
type CronJobStatus struct {
	// Active holds the number of currently running jobs.
	Active int32 `json:"active,omitempty"`

	// LastScheduleTime provides information about the last time a Job was scheduled.
	LastScheduleTime metav1.Time `json:"lastScheduleTime,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// CronJobList is a collection of cron jobs.
type CronJobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []CronJob `json:"items"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// Job represents the configuration of a single job.
type Job struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// Spec defines the desired behavior of the Job.
	Spec JobSpec `json:"spec,omitempty"`

	// Status is the most recently observed status of the Job.
	Status JobStatus `json:"status,omitempty"`
}

// JobSpec describes how the job execution will look like.
type JobSpec struct {
	// Type determines which provider executes the job, e.g. "kubernetes" or
	// "LLMTrain". Empty defaults to "kubernetes".
	// +optional
	Type JobType `json:"type,omitempty"`

	// Suspend specifies whether the Job controller should start the workload. If
	// true, no child workload is created until the Job is resumed.
	// +optional
	Suspend bool `json:"suspend,omitempty"`

	// ActiveDeadlineSeconds specifies the duration in seconds relative to the
	// startTime that the job may be continuously active before the system tries
	// to terminate it.
	// +optional
	ActiveDeadlineSeconds *int64 `json:"activeDeadlineSeconds,omitempty"`

	// ProviderSpec details provider-specific configuration used to run the job.
	// +optional
	ProviderSpec *runtime.RawExtension `json:"providerSpec,omitempty"`
}

// JobStatus represents the current state of a Job.
type JobStatus struct {
	// Conditions are the latest available observations of the job's current state.
	// +optional
	Conditions []JobCondition `json:"conditions,omitempty"`

	// StartedAt is when the job controller started processing the job.
	// +optional
	StartedAt *metav1.Time `json:"startedAt,omitempty"`

	// EndedAt is when the job completed (success or failure).
	// +optional
	EndedAt *metav1.Time `json:"endedAt,omitempty"`

	// Phase is a label for the condition of the job at the current time.
	// +optional
	Phase JobPhase `json:"phase,omitempty"`

	// ErrorMessage is set when there is a terminal problem reconciling the job.
	// +optional
	ErrorMessage *string `json:"errorMessage,omitempty"`

	// ProviderStatus details a provider-specific status, serialized by the
	// provider backend across reconciles.
	// +optional
	ProviderStatus *runtime.RawExtension `json:"providerStatus,omitempty"`
}

// JobType is the type of a Job, selecting its provider backend.
type JobType string

// JobPhase is a label for the condition of a job at the current time.
type JobPhase string

// These are the valid phases of a Job.
const (
	JobPhasePending   JobPhase = "Pending"
	JobPhaseRunning   JobPhase = "Running"
	JobPhaseSucceeded JobPhase = "Succeeded"
	JobPhaseFailed    JobPhase = "Failed"
	JobPhaseUnknown   JobPhase = "Unknown"
)

// JobConditionType is the type of a Job condition.
type JobConditionType string

// These are the built-in conditions of a Job.
const (
	JobSuspended        JobConditionType = "Suspended"
	JobComplete         JobConditionType = "Complete"
	JobFailed           JobConditionType = "Failed"
	JobFailureTarget    JobConditionType = "FailureTarget"
	JobSuccessCriteriaMet JobConditionType = "SuccessCriteriaMet"
)

const (
	// JobReasonDeadlineExceeded means the job duration is past the active deadline.
	JobReasonDeadlineExceeded string = "DeadlineExceeded"
)

// JobCondition describes the current state of a Job.
type JobCondition struct {
	// Type of job condition, Complete or Failed.
	Type JobConditionType `json:"type"`

	// Status of the condition, one of True, False, Unknown.
	Status corev1.ConditionStatus `json:"status"`

	// LastProbeTime is when the condition was last checked.
	// +optional
	LastProbeTime metav1.Time `json:"lastProbeTime,omitempty"`

	// LastTransitionTime is when the condition last changed status.
	// +optional
	LastTransitionTime metav1.Time `json:"lastTransitionTime,omitempty"`

	// Reason is a brief reason for the condition's last transition.
	// +optional
	Reason string `json:"reason,omitempty"`

	// Message is a human readable message indicating details about the transition.
	// +optional
	Message string `json:"message,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// JobList is a collection of jobs.
type JobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`

	Items []Job `json:"items"`
}