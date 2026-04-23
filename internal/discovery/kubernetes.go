package discovery

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// KubeDiscoverer discovers gRPC services in Kubernetes.
type KubeDiscoverer struct {
	client    kubernetes.Interface
	namespace string
}

// New creates a KubeDiscoverer using in-cluster config or a kubeconfig file.
func New(kubeconfig, namespace string) (*KubeDiscoverer, error) {
	cfg, err := buildConfig(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("build kubeconfig: %w", err)
	}
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("kubernetes client: %w", err)
	}
	return &KubeDiscoverer{client: client, namespace: namespace}, nil
}

func newWithClient(client kubernetes.Interface, namespace string) *KubeDiscoverer {
	return &KubeDiscoverer{client: client, namespace: namespace}
}

func buildConfig(kubeconfig string) (*rest.Config, error) {
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}
	if kubeconfig == "" {
		kubeconfig = os.Getenv("KUBECONFIG")
	}
	if kubeconfig == "" {
		if home, err := os.UserHomeDir(); err == nil {
			kubeconfig = filepath.Join(home, ".kube", "config")
		}
	}
	return clientcmd.BuildConfigFromFlags("", kubeconfig)
}

// Services returns all Kubernetes services that expose a gRPC port.
// A service is included if it has a port named "grpc" or carries the
// "grpc-health-dashboard/enabled: true" annotation.
func (d *KubeDiscoverer) Services(ctx context.Context) ([]Service, error) {
	list, err := d.client.CoreV1().Services(d.namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	var result []Service
	for _, svc := range list.Items {
		port := grpcPort(svc)
		if port == 0 {
			continue
		}
		result = append(result, Service{
			Name:      svc.Name,
			Namespace: svc.Namespace,
			Address:   fmt.Sprintf("%s.%s.svc.cluster.local:%d", svc.Name, svc.Namespace, port),
		})
	}
	return result, nil
}

func grpcPort(svc corev1.Service) int32 {
	if svc.Annotations["grpc-health-dashboard/enabled"] == "true" {
		for _, p := range svc.Spec.Ports {
			if p.Name == "grpc" {
				return p.Port
			}
		}
		if len(svc.Spec.Ports) > 0 {
			return svc.Spec.Ports[0].Port
		}
	}
	for _, p := range svc.Spec.Ports {
		if p.Name == "grpc" {
			return p.Port
		}
	}
	return 0
}
