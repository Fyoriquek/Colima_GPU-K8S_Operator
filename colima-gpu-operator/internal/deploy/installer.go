package deploy

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
        "k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"
)

const (
	OperatorName = "colima-gpu-operator"
	Namespace    = "default"
)

// Install creates or updates the ServiceAccount, ClusterRole, ClusterRoleBinding, and Deployment.
func Install(ctx context.Context, clientset kubernetes.Interface, image string) error {
	labels := map[string]string{"app": OperatorName}

	// 1. ServiceAccount
	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{Name: OperatorName, Namespace: Namespace, Labels: labels},
	}
	if _, err := clientset.CoreV1().ServiceAccounts(Namespace).Create(ctx, sa, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("failed to create ServiceAccount: %w", err)
	}
	fmt.Println("ServiceAccount ensured")

	// 2. ClusterRole (least-privilege RBAC for CRD registration, Node capacity patching, and OllamaModels)
	cr := &rbacv1.ClusterRole{
		ObjectMeta: metav1.ObjectMeta{Name: OperatorName, Labels: labels},
		Rules: []rbacv1.PolicyRule{
			{
				APIGroups: []string{"apiextensions.k8s.io"},
				Resources: []string{"customresourcedefinitions"},
				Verbs:     []string{"get", "list", "watch", "create", "update", "patch"},
			},
			{
				APIGroups: []string{""},
				Resources: []string{"nodes", "nodes/status"},
				Verbs:     []string{"get", "list", "watch", "patch", "update"},
			},
			{
				APIGroups: []string{"ai.apple.local"},
				Resources: []string{"ollamamodels", "ollamamodels/status"},
				Verbs:     []string{"get", "list", "watch", "create", "update", "patch", "delete"},
			},
			{
				APIGroups: []string{""},
				Resources: []string{"pods"},
				Verbs:     []string{"get", "list", "watch"},
			},
			{
				APIGroups: []string{""},
				Resources: []string{"events"},
				Verbs:     []string{"create", "patch"},
			},
		},
	}
	if _, err := clientset.RbacV1().ClusterRoles().Create(ctx, cr, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("failed to create ClusterRole: %w", err)
		}
		if _, err := clientset.RbacV1().ClusterRoles().Update(ctx, cr, metav1.UpdateOptions{}); err != nil {
			return fmt.Errorf("failed to update ClusterRole: %w", err)
		}
	}
	fmt.Println("ClusterRole ensured")

	// 3. ClusterRoleBinding
	crb := &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: OperatorName, Labels: labels},
		RoleRef: rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind:     "ClusterRole",
			Name:     OperatorName,
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      OperatorName,
				Namespace: Namespace,
			},
		},
	}
	if _, err := clientset.RbacV1().ClusterRoleBindings().Create(ctx, crb, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("failed to create ClusterRoleBinding: %w", err)
	}
	fmt.Println("ClusterRoleBinding ensured")

	// 4. Deployment
	replicas := int32(1)
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: OperatorName, Namespace: Namespace, Labels: labels},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: labels},
         		Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: labels,
					Annotations: map[string]string{
						"prometheus.io/scrape": "true",
						"prometheus.io/port":   "8080",
						"prometheus.io/path":   "/metrics",
					},
				},
				Spec: corev1.PodSpec{
					ServiceAccountName: OperatorName,
					Containers: []corev1.Container{
						{
							Name:            "operator",
							Image:           image,
							ImagePullPolicy: corev1.PullIfNotPresent,
							//ImagePullPolicy:  corev1.PullAlways,
							Ports: []corev1.ContainerPort{
								{Name: "metrics", ContainerPort: 8080, Protocol: corev1.ProtocolTCP},
							},
							//
 				                       LivenessProbe: &corev1.Probe{
                               			 		ProbeHandler: corev1.ProbeHandler{
                                        				HTTPGet: &corev1.HTTPGetAction{
                                                				Path: "/healthz",
                                                				Port: intstr.FromInt(8080),
                                        				},
                                				},
                                			InitialDelaySeconds: 5,
                                			PeriodSeconds:       15,
                        				},
                        				ReadinessProbe: &corev1.Probe{
                                				ProbeHandler: corev1.ProbeHandler{
                                        				HTTPGet: &corev1.HTTPGetAction{
                                                				Path: "/healthz",
                                                				Port: intstr.FromInt(8080),
                                        				},
                                				},
                                			InitialDelaySeconds: 2,
                                			PeriodSeconds:       10,
                        				}, 
							//
							Env: []corev1.EnvVar{
								{Name: "OLLAMA_URL", Value: "http://host" + 
													"." + 
													"lima" + 	
													"." + 
													"internal" + 
													":" + 
													"11434"},
								{Name: "GPU_CORES", Value: "32"},
							},
						},
					},
				},
			},

		},
	}
	if _, err := clientset.AppsV1().Deployments(Namespace).Create(ctx, dep, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("failed to create Deployment: %w", err)
		}
		if _, err := clientset.AppsV1().Deployments(Namespace).Update(ctx, dep, metav1.UpdateOptions{}); err != nil {
			return fmt.Errorf("failed to update Deployment: %w", err)
		}
	}
	fmt.Printf("Deployment %q ensured with image %s\n", OperatorName, image)

	// 5. Service to skip the port-forward command and make /metrics and /healtz available on localhost:30080
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: OperatorName, Namespace: Namespace, Labels: labels},
		Spec: corev1.ServiceSpec{
			Type:	  corev1.ServiceTypeNodePort,
			Selector: labels, 
			Ports: []corev1.ServicePort{
				{
					Name:       "metrics",
					Protocol:   corev1.ProtocolTCP,
					Port:       8080,
					TargetPort: intstr.FromInt(8080),
					NodePort:   30080,
				},
			},
/*
			LivenessProbe: &corev1.Probe{
				ProbeHandler: corev1.ProbeHandler{
					HTTPGet: &corev1.HTTPGetAction{
						Path: "/healtz",	
						Port: intstr.FromInt(8080),
					},
				},
				InitialDelaySeconds: 5,
				PeriodSeconds:	     15,
			},
			ReadinessProbe: &corev1.Probe{
				ProbeHandler: corev1.ProbeHandler{
					HTTPGet: &corev1.HTTPGetAction{
						Path: "/healtz",
						Port: intstr.FromInt(8080),
					},
				},
				InitialDelaySeconds: 2,
				PeriodSeconds:       10,
			},
*/



		},
	}

	if _, err := clientset.CoreV1().Services(Namespace).Create(ctx, svc, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("failed to create Service: %w", err)
		}
		// Preserve ClusterIP when updating an existing Service
		existing, getErr := clientset.CoreV1().Services(Namespace).Get(ctx, OperatorName, metav1.GetOptions{})

		if getErr == nil {
			svc.Spec.ClusterIP = existing.Spec.ClusterIP
			svc.ResourceVersion = existing.ResourceVersion
			if _, err := clientset.CoreV1().Services(Namespace).Update(ctx, svc, metav1.UpdateOptions{}); err != nil{
				return fmt.Errorf("failed to update Service %w", err)
			}
		}
	}

	fmt.Printf("Service  %q ensured on NodePort 30080 \n", OperatorName)

	return nil
}

// Uninstall removes the Deployment, ClusterRoleBinding, ClusterRole, and ServiceAccount.
func Uninstall(ctx context.Context, clientset kubernetes.Interface) error {

	_ = clientset.AppsV1().Deployments(Namespace).Delete(ctx, OperatorName, metav1.DeleteOptions{})
	_ = clientset.RbacV1().ClusterRoleBindings().Delete(ctx, OperatorName, metav1.DeleteOptions{})
	_ = clientset.RbacV1().ClusterRoles().Delete(ctx, OperatorName, metav1.DeleteOptions{})
	_ = clientset.CoreV1().ServiceAccounts(Namespace).Delete(ctx, OperatorName, metav1.DeleteOptions{})
	_ = clientset.CoreV1().Services(Namespace).Delete(ctx, OperatorName, metav1.DeleteOptions{})

	fmt.Println("Uninstalled operator Deployment and RBAC resources")
	return nil
}


