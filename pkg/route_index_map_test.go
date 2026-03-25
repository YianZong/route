package pkg

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
)

func Test_MapReferenceGrantToHTTPRoutes(t *testing.T) {
	scheme := runtime.NewScheme()
	scheme.AddKnownTypes(
		schema.GroupVersion{Group: gatewayv1.GroupVersion.Group, Version: gatewayv1.GroupVersion.Version},
		&gatewayv1.HTTPRoute{}, &gatewayv1.ReferenceGrant{},
	)
	_ = gatewayv1.Install(scheme)

	// HTTPRoute in source-ns that references a service in target-ns.
	httpRouteWithCrossNsRef := &gatewayv1.HTTPRoute{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "source-ns",
			Name:      "route-1",
		},
		Spec: gatewayv1.HTTPRouteSpec{
			Rules: []gatewayv1.HTTPRouteRule{{
				BackendRefs: []gatewayv1.HTTPBackendRef{{
					BackendRef: gatewayv1.BackendRef{
						BackendObjectReference: gatewayv1.BackendObjectReference{
							Name:      gatewayv1.ObjectName("test-svc"),
							Namespace: new(gatewayv1.Namespace("target-ns")),
						},
					},
				}},
			}},
		},
	}

	// HTTPRoute in target-ns that only references same-namespace services.
	httpRouteSameNs := &gatewayv1.HTTPRoute{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "target-ns",
			Name:      "route-2",
		},
		Spec: gatewayv1.HTTPRouteSpec{
			Rules: []gatewayv1.HTTPRouteRule{{
				BackendRefs: []gatewayv1.HTTPBackendRef{{
					BackendRef: gatewayv1.BackendRef{
						BackendObjectReference: gatewayv1.BackendObjectReference{
							Name:      gatewayv1.ObjectName("local-svc"),
							Namespace: new(gatewayv1.Namespace("target-ns")),
						},
					},
				}},
			}},
		},
	}

	// HTTPRoute in source-ns that references no namespace.
	httpRouteNoRefNamespace := &gatewayv1.HTTPRoute{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "source-ns",
			Name:      "route-3",
		},
		Spec: gatewayv1.HTTPRouteSpec{
			Rules: []gatewayv1.HTTPRouteRule{{
				BackendRefs: []gatewayv1.HTTPBackendRef{{
					BackendRef: gatewayv1.BackendRef{
						BackendObjectReference: gatewayv1.BackendObjectReference{
							Name: gatewayv1.ObjectName("test-svc"),
						},
					},
				}},
			}},
		},
	}

	// ReferenceGrant that allows HTTPRoutes from source-ns to reference resources in target-ns
	// with To.Name is not set.
	referenceGrant := &gatewayv1.ReferenceGrant{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "target-ns",
			Name:      "test-grant-1",
		},
		Spec: gatewayv1.ReferenceGrantSpec{
			From: []gatewayv1.ReferenceGrantFrom{{
				Group:     gatewayv1.GroupName,
				Kind:      "HTTPRoute",
				Namespace: "source-ns",
			}},
			To: []gatewayv1.ReferenceGrantTo{{
				Group: "",
				Kind:  "Service",
			}},
		},
	}

	// ReferenceGrant that allows HTTPRoutes from source-ns to reference resources in target-ns
	// with To.Name is set.
	referenceGrantFull := &gatewayv1.ReferenceGrant{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "target-ns",
			Name:      "test-grant-2",
		},
		Spec: gatewayv1.ReferenceGrantSpec{
			From: []gatewayv1.ReferenceGrantFrom{{
				Group:     gatewayv1.GroupName,
				Kind:      "HTTPRoute",
				Namespace: "source-ns",
			}},
			To: []gatewayv1.ReferenceGrantTo{{
				Group: "",
				Kind:  "Service",
				Name:  new(gatewayv1.ObjectName("test-svc")),
			}},
		},
	}

	// ReferenceGrant that allows HTTPRoutes from source-ns to reference resources in target-ns
	// but From.Namespace doens't match.
	referenceGrantFrom := &gatewayv1.ReferenceGrant{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "target-ns",
			Name:      "test-grant-3",
		},
		Spec: gatewayv1.ReferenceGrantSpec{
			From: []gatewayv1.ReferenceGrantFrom{{
				Group:     gatewayv1.GroupName,
				Kind:      "HTTPRoute",
				Namespace: "source-ns-x",
			}},
			To: []gatewayv1.ReferenceGrantTo{{
				Group: "",
				Kind:  "Service",
			}},
		},
	}

	// ReferenceGrant that allows HTTPRoutes from source-ns to reference resources in target-ns
	// but To.Name doens't match.
	referenceGrantToName := &gatewayv1.ReferenceGrant{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "target-ns",
			Name:      "test-grant-4",
		},
		Spec: gatewayv1.ReferenceGrantSpec{
			From: []gatewayv1.ReferenceGrantFrom{{
				Group:     gatewayv1.GroupName,
				Kind:      "HTTPRoute",
				Namespace: "source-ns",
			}},
			To: []gatewayv1.ReferenceGrantTo{{
				Group: "",
				Kind:  "Service",
				Name:  new(gatewayv1.ObjectName("test-svc-x")),
			}},
		},
	}

	// Case #1
	t.Run("success - finds HTTPRoute: ReferenceGrant To.Name is not set", func(t *testing.T) {
		cl := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(referenceGrant, httpRouteWithCrossNsRef, httpRouteSameNs).
			WithIndex(&gatewayv1.HTTPRoute{}, BackendNamespacesOnHTTPRouteIndex, IndexHTTPRouteBackendNamespaces).
			Build()

		mapFunc := MapReferenceGrantToHTTPRoutes(cl)
		ctx := context.Background()
		requests := mapFunc(ctx, referenceGrant)

		require.Len(t, requests, 1)
		require.Equal(t, "route-1", requests[0].Name)
		require.Equal(t, "source-ns", requests[0].Namespace)
	})

	// Case #2
	t.Run("success - finds HTTPRoute: ReferenceGrant To.Name is set", func(t *testing.T) {
		cl := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(referenceGrantFull, httpRouteWithCrossNsRef, httpRouteSameNs).
			WithIndex(&gatewayv1.HTTPRoute{}, BackendNamespacesOnHTTPRouteIndex, IndexHTTPRouteBackendNamespaces).
			Build()

		mapFunc := MapReferenceGrantToHTTPRoutes(cl)
		ctx := context.Background()
		requests := mapFunc(ctx, referenceGrantFull)

		require.Len(t, requests, 1)
		require.Equal(t, "route-1", requests[0].Name)
		require.Equal(t, "source-ns", requests[0].Namespace)
	})

	// Case #3
	t.Run("failure - HTTPRoute with no cross-namespace ref", func(t *testing.T) {
		cl := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(referenceGrant, httpRouteSameNs).
			WithIndex(&gatewayv1.HTTPRoute{}, BackendNamespacesOnHTTPRouteIndex, IndexHTTPRouteBackendNamespaces).
			Build()

		mapFunc := MapReferenceGrantToHTTPRoutes(cl)
		ctx := context.Background()
		requests := mapFunc(ctx, referenceGrant)
		require.Len(t, requests, 0)
	})

	// Case #4
	t.Run("failure - ReferenceGrant From mismatch", func(t *testing.T) {
		cl := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(referenceGrantFrom, httpRouteWithCrossNsRef).
			WithIndex(&gatewayv1.HTTPRoute{}, BackendNamespacesOnHTTPRouteIndex, IndexHTTPRouteBackendNamespaces).
			Build()

		mapFunc := MapReferenceGrantToHTTPRoutes(cl)
		ctx := context.Background()
		requests := mapFunc(ctx, referenceGrantFrom)
		require.Len(t, requests, 0)
	})

	// Case #5
	t.Run("failure - ReferenceGrant To.Name mismatch", func(t *testing.T) {
		cl := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(referenceGrantToName, httpRouteWithCrossNsRef).
			WithIndex(&gatewayv1.HTTPRoute{}, BackendNamespacesOnHTTPRouteIndex, IndexHTTPRouteBackendNamespaces).
			Build()

		mapFunc := MapReferenceGrantToHTTPRoutes(cl)
		ctx := context.Background()
		requests := mapFunc(ctx, referenceGrantToName)
		require.Len(t, requests, 0)
	})

	// Case #6
	t.Run("failure - HttpRoute has no backend namespace", func(t *testing.T) {
		cl := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(referenceGrant, httpRouteNoRefNamespace).
			WithIndex(&gatewayv1.HTTPRoute{}, BackendNamespacesOnHTTPRouteIndex, IndexHTTPRouteBackendNamespaces).
			Build()

		mapFunc := MapReferenceGrantToHTTPRoutes(cl)
		ctx := context.Background()
		requests := mapFunc(ctx, referenceGrant)
		require.Len(t, requests, 0)
	})
}
