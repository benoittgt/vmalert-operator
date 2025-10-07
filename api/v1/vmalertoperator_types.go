/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// VmAlertOperatorSpec defines the desired state of VmAlertOperator
type VmAlertOperatorSpec struct {
	// GrafanaURL is the base URL of the Grafana instance
	// +kubebuilder:validation:Required
	GrafanaURL string `json:"grafanaUrl"`

	// GrafanaToken is the API token for Grafana (use a secret in production)
	// +kubebuilder:validation:Required
	GrafanaToken string `json:"grafanaToken"`

	// DatasourceURL is the URL of the datasource (VictoriaMetrics or Prometheus)
	// +kubebuilder:validation:Required
	DatasourceURL string `json:"datasourceUrl"`

	// NotifierURL is the URL of the alertmanager to send alerts to
	// +optional
	NotifierURL string `json:"notifierUrl,omitempty"`

	// SyncInterval is how often to sync alerts from Grafana (e.g., "5m")
	// +optional
	// +kubebuilder:default="5m"
	SyncInterval string `json:"syncInterval,omitempty"`
}

// VmAlertOperatorStatus defines the observed state of VmAlertOperator.
type VmAlertOperatorStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	// For Kubernetes API conventions, see:
	// https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md#typical-status-properties

	// conditions represent the current state of the VmAlertOperator resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state
	//
	// The status of each condition is one of True, False, or Unknown.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// VmAlertOperator is the Schema for the vmalertoperators API
type VmAlertOperator struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitempty,omitzero"`

	// spec defines the desired state of VmAlertOperator
	// +required
	Spec VmAlertOperatorSpec `json:"spec"`

	// status defines the observed state of VmAlertOperator
	// +optional
	Status VmAlertOperatorStatus `json:"status,omitempty,omitzero"`
}

// +kubebuilder:object:root=true

// VmAlertOperatorList contains a list of VmAlertOperator
type VmAlertOperatorList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VmAlertOperator `json:"items"`
}

func init() {
	SchemeBuilder.Register(&VmAlertOperator{}, &VmAlertOperatorList{})
}
