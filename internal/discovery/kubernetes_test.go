package discovery

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestKubeDiscoverer_GrpcPortName(t *testing.T) {
	client := fake.NewSimpleClientset(
		&corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: "payment-svc", Namespace: "default"},
			Spec: corev1.ServiceSpec{
				Ports: []corev1.ServicePort{{Name: "grpc", Port: 50051}},
			},
		},
		&corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: "web-svc", Namespace: "default"},
			Spec: corev1.ServiceSpec{
				Ports: []corev1.ServicePort{{Name: "http", Port: 80}},
			},
		},
	)

	d := newWithClient(client, "default")
	svcs, err := d.Services(context.Background())
	if err != nil {
		t.Fatalf("Services: %v", err)
	}
	if len(svcs) != 1 {
		t.Fatalf("expected 1 service, got %d", len(svcs))
	}
	if svcs[0].Name != "payment-svc" {
		t.Errorf("expected payment-svc, got %s", svcs[0].Name)
	}
	want := "payment-svc.default.svc.cluster.local:50051"
	if svcs[0].Address != want {
		t.Errorf("address: want %s, got %s", want, svcs[0].Address)
	}
}

func TestKubeDiscoverer_Annotation(t *testing.T) {
	client := fake.NewSimpleClientset(
		&corev1.Service{
			ObjectMeta: metav1.ObjectMeta{
				Name:        "order-svc",
				Namespace:   "production",
				Annotations: map[string]string{"grpc-health-dashboard/enabled": "true"},
			},
			Spec: corev1.ServiceSpec{
				Ports: []corev1.ServicePort{{Name: "http", Port: 9090}},
			},
		},
	)

	d := newWithClient(client, "production")
	svcs, err := d.Services(context.Background())
	if err != nil {
		t.Fatalf("Services: %v", err)
	}
	if len(svcs) != 1 || svcs[0].Name != "order-svc" {
		t.Errorf("expected order-svc, got %v", svcs)
	}
}

func TestKubeDiscoverer_AllNamespaces(t *testing.T) {
	client := fake.NewSimpleClientset(
		&corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: "svc-a", Namespace: "ns-1"},
			Spec:       corev1.ServiceSpec{Ports: []corev1.ServicePort{{Name: "grpc", Port: 50051}}},
		},
		&corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: "svc-b", Namespace: "ns-2"},
			Spec:       corev1.ServiceSpec{Ports: []corev1.ServicePort{{Name: "grpc", Port: 50051}}},
		},
	)

	d := newWithClient(client, "") // all namespaces
	svcs, err := d.Services(context.Background())
	if err != nil {
		t.Fatalf("Services: %v", err)
	}
	if len(svcs) != 2 {
		t.Errorf("expected 2 services, got %d", len(svcs))
	}
}

func TestStaticDiscoverer(t *testing.T) {
	disc := NewStatic([]Service{
		{Name: "svc1", Namespace: "ns1", Address: "localhost:50051"},
	})
	svcs, err := disc.Services(context.Background())
	if err != nil {
		t.Fatalf("Services: %v", err)
	}
	if len(svcs) != 1 || svcs[0].Name != "svc1" {
		t.Errorf("unexpected services: %v", svcs)
	}
}
