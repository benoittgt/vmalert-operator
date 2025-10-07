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

package controller

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	vmv1beta1 "github.com/VictoriaMetrics/operator/api/operator/v1beta1"
	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	webappv1 "lifen.fr/vmalertoperator/api/v1"
)

// AlertRules represents the structure from test-alerts.yaml
type AlertRules struct {
	Groups []AlertGroup `yaml:"groups"`
}

type AlertGroup struct {
	Name     string      `yaml:"name"`
	Interval string      `yaml:"interval"`
	Rules    []AlertRule `yaml:"rules"`
}

type AlertRule struct {
	Alert       string            `yaml:"alert"`
	Expr        string            `yaml:"expr"`
	For         string            `yaml:"for"`
	Labels      map[string]string `yaml:"labels"`
	Annotations map[string]string `yaml:"annotations"`
}

// VmAlertOperatorReconciler reconciles a VmAlertOperator object
type VmAlertOperatorReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=webapp.lifen.fr,resources=vmalertoperators,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=webapp.lifen.fr,resources=vmalertoperators/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=webapp.lifen.fr,resources=vmalertoperators/finalizers,verbs=update
// +kubebuilder:rbac:groups=operator.victoriametrics.com,resources=vmalerts,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=operator.victoriametrics.com,resources=vmrules,verbs=get;list;watch;create;update;patch;delete

// Reconcile fetches alerts from Grafana and creates VMAlert CRs
func (r *VmAlertOperatorReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	// Fetch the VmAlertOperator instance
	vmAlertOp := &webappv1.VmAlertOperator{}
	err := r.Get(ctx, req.NamespacedName, vmAlertOp)
	if err != nil {
		if errors.IsNotFound(err) {
			log.Info("VmAlertOperator resource not found. Ignoring since object must be deleted")
			return ctrl.Result{}, nil
		}
		log.Error(err, "Failed to get VmAlertOperator")
		return ctrl.Result{}, err
	}

	// Fetch alerts from external source (Grafana API or test server)
	rules, err := r.fetchGrafanaAlerts(vmAlertOp)
	if err != nil {
		log.Error(err, "Failed to fetch alerts from Grafana")
		return ctrl.Result{RequeueAfter: 30 * time.Second}, err
	}

	// Create or update VMRule with rules
	vmRule := r.vmRuleForRules(vmAlertOp, rules)
	if err := controllerutil.SetControllerReference(vmAlertOp, vmRule, r.Scheme); err != nil {
		return ctrl.Result{}, err
	}

	foundVMRule := &vmv1beta1.VMRule{}
	err = r.Get(ctx, types.NamespacedName{Name: vmRule.Name, Namespace: vmRule.Namespace}, foundVMRule)
	if err != nil && errors.IsNotFound(err) {
		log.Info("Creating VMRule with rules", "VMRule.Name", vmRule.Name)
		if err = r.Create(ctx, vmRule); err != nil {
			log.Error(err, "Failed to create VMRule")
			return ctrl.Result{}, err
		}
	} else if err != nil {
		log.Error(err, "Failed to get VMRule")
		return ctrl.Result{}, err
	} else {
		// Compare and update if different
		needsUpdate := false
		if len(vmRule.Spec.Groups) != len(foundVMRule.Spec.Groups) {
			needsUpdate = true
		} else {
			// Simple comparison - check first rule's expr as a proxy
			if len(vmRule.Spec.Groups) > 0 && len(vmRule.Spec.Groups[0].Rules) > 0 &&
				len(foundVMRule.Spec.Groups) > 0 && len(foundVMRule.Spec.Groups[0].Rules) > 0 {
				newExpr := vmRule.Spec.Groups[0].Rules[0].Expr
				oldExpr := foundVMRule.Spec.Groups[0].Rules[0].Expr
				if newExpr != oldExpr {
					needsUpdate = true
				}
			}
		}

		if needsUpdate {
			log.Info("Updating VMRule with new rules", "VMRule.Name", vmRule.Name)
			foundVMRule.Spec = vmRule.Spec
			if err = r.Update(ctx, foundVMRule); err != nil {
				log.Error(err, "Failed to update VMRule")
				return ctrl.Result{}, err
			}
		}
	}

	// Create or update VMAlert CR
	vmAlert := r.vmAlertForOperator(vmAlertOp)
	if err := controllerutil.SetControllerReference(vmAlertOp, vmAlert, r.Scheme); err != nil {
		return ctrl.Result{}, err
	}

	foundVMAlert := &vmv1beta1.VMAlert{}
	err = r.Get(ctx, types.NamespacedName{Name: vmAlert.Name, Namespace: vmAlert.Namespace}, foundVMAlert)
	if err != nil && errors.IsNotFound(err) {
		log.Info("Creating VMAlert CR", "VMAlert.Name", vmAlert.Name)
		err = r.Create(ctx, vmAlert)
		if err != nil {
			log.Error(err, "Failed to create VMAlert CR")
			return ctrl.Result{}, err
		}
	} else if err != nil {
		log.Error(err, "Failed to get VMAlert CR")
		return ctrl.Result{}, err
	} else {
		log.V(1).Info("VMAlert CR already exists", "VMAlert.Name", foundVMAlert.Name)
	}

	// Parse sync interval or default to 5 seconds
	syncInterval := 5 * time.Second
	if vmAlertOp.Spec.SyncInterval != "" {
		if duration, err := time.ParseDuration(vmAlertOp.Spec.SyncInterval); err == nil {
			syncInterval = duration
		}
	}

	log.Info("Reconciliation complete, requeuing", "syncInterval", syncInterval)
	return ctrl.Result{RequeueAfter: syncInterval}, nil
}

func (r *VmAlertOperatorReconciler) fetchGrafanaAlerts(vmAlertOp *webappv1.VmAlertOperator) (string, error) {
	// Fetch alerts from Grafana API endpoint
	url := vmAlertOp.Spec.GrafanaURL + "/alerts.yaml"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	// Add auth token if provided
	if vmAlertOp.Spec.GrafanaToken != "" {
		req.Header.Set("Authorization", "Bearer "+vmAlertOp.Spec.GrafanaToken)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch alerts: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	return string(body), nil
}

func (r *VmAlertOperatorReconciler) configMapForRules(vmAlertOp *webappv1.VmAlertOperator, rules string) *corev1.ConfigMap {
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      vmAlertOp.Name + "-rules",
			Namespace: vmAlertOp.Namespace,
		},
		Data: map[string]string{
			"alerts.yaml": rules,
		},
	}
}

func (r *VmAlertOperatorReconciler) vmRuleForRules(vmAlertOp *webappv1.VmAlertOperator, rulesYAML string) *vmv1beta1.VMRule {
	// Parse YAML from Grafana/test server
	var alertRules AlertRules
	if err := yaml.Unmarshal([]byte(rulesYAML), &alertRules); err != nil {
		// Fallback to example if parsing fails
		return &vmv1beta1.VMRule{
			ObjectMeta: metav1.ObjectMeta{
				Name:      vmAlertOp.Name + "-rules",
				Namespace: vmAlertOp.Namespace,
				Labels: map[string]string{
					"managed-by": "vmalertoperator",
					"vmalert":    vmAlertOp.Name,
				},
			},
			Spec: vmv1beta1.VMRuleSpec{
				Groups: []vmv1beta1.RuleGroup{
					{
						Name:     "parse-error",
						Interval: "30s",
						Rules: []vmv1beta1.Rule{
							{
								Alert: "ParseError",
								Expr:  "up == 0",
								For:   "5m",
								Annotations: map[string]string{
									"error": err.Error(),
								},
							},
						},
					},
				},
			},
		}
	}

	// Convert AlertRules to VMRule groups
	vmGroups := make([]vmv1beta1.RuleGroup, len(alertRules.Groups))
	for i, group := range alertRules.Groups {
		vmRules := make([]vmv1beta1.Rule, len(group.Rules))
		for j, rule := range group.Rules {
			vmRules[j] = vmv1beta1.Rule{
				Alert:       rule.Alert,
				Expr:        rule.Expr,
				For:         rule.For,
				Labels:      rule.Labels,
				Annotations: rule.Annotations,
			}
		}
		vmGroups[i] = vmv1beta1.RuleGroup{
			Name:     group.Name,
			Interval: group.Interval,
			Rules:    vmRules,
		}
	}

	return &vmv1beta1.VMRule{
		ObjectMeta: metav1.ObjectMeta{
			Name:      vmAlertOp.Name + "-rules",
			Namespace: vmAlertOp.Namespace,
			Labels: map[string]string{
				"managed-by": "vmalertoperator",
				"vmalert":    vmAlertOp.Name,
			},
		},
		Spec: vmv1beta1.VMRuleSpec{
			Groups: vmGroups,
		},
	}
}

func (r *VmAlertOperatorReconciler) vmAlertForOperator(vmAlertOp *webappv1.VmAlertOperator) *vmv1beta1.VMAlert {
	return &vmv1beta1.VMAlert{
		ObjectMeta: metav1.ObjectMeta{
			Name:      vmAlertOp.Name + "-vmalert",
			Namespace: vmAlertOp.Namespace,
		},
		Spec: vmv1beta1.VMAlertSpec{
			Datasource: vmv1beta1.VMAlertDatasourceSpec{
				URL: vmAlertOp.Spec.DatasourceURL,
			},
			Notifier: &vmv1beta1.VMAlertNotifierSpec{
				URL: vmAlertOp.Spec.NotifierURL,
			},
			// Select VMRule resources with our label
			RuleNamespaceSelector: &metav1.LabelSelector{},
			RuleSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"managed-by": "vmalertoperator",
					"vmalert":    vmAlertOp.Name,
				},
			},
		},
	}
}

// SetupWithManager sets up the controller with the Manager.
func (r *VmAlertOperatorReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// Register VMAlert scheme
	if err := vmv1beta1.AddToScheme(mgr.GetScheme()); err != nil {
		return fmt.Errorf("failed to add VMAlert scheme: %w", err)
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&webappv1.VmAlertOperator{}).
		Owns(&vmv1beta1.VMAlert{}).
		Owns(&vmv1beta1.VMRule{}).
		Named("vmalertoperator").
		Complete(r)
}
