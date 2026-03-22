package pkg

import (
	"context"

	"github.com/samber/lo"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
)

const (
	// BackendNamespacesOnHTTPRouteIndex is the name of the index that maps Namespaces to HTTPRoutes
	// referencing them in their backendRefs.
	BackendNamespacesOnHTTPRouteIndex = "BackendNamespacesOnHTTPRoute"
)

// An indexer that extracts unique backend namespaces from an HTTPRoute.
func IndexHTTPRouteBackendNamespaces(o client.Object) []string {
	route, ok := o.(*gatewayv1.HTTPRoute)
	if !ok {
		return nil
	}

	dedup := make(map[string]struct{})
	backendNSs := []string{}
	for _, rule := range route.Spec.Rules {
		for _, ref := range rule.BackendRefs {
			ns := route.Namespace
			if ref.Namespace != nil {
				ns = string(*ref.Namespace)
			}
			if _, ok := dedup[ns]; !ok {
				dedup[ns] = struct{}{}
				backendNSs = append(backendNSs, ns)
			}
		}
	}
	return backendNSs
}

// A mapper that given a ReferenceGrant event returns reconcile requests for HTTPRoutes that might be affected.
func MapReferenceGrantToHTTPRoutes(c client.Client) handler.MapFunc {
	return func(ctx context.Context, obj client.Object) []reconcile.Request {
		refGrant, ok := obj.(*gatewayv1.ReferenceGrant)
		if !ok {
			return nil
		}

		// List all HTTPRoutes whose indexed backend namespaces include the ReferenceGrant's namespace.
		httpRoutes := &gatewayv1.HTTPRouteList{}
		err := c.List(ctx, httpRoutes, client.MatchingFields{
			BackendNamespacesOnHTTPRouteIndex: refGrant.Namespace,
		})
		if err != nil {
			return nil
		}

		// Include only HTTPRoutes that have at least one cross-namespace backend ref into the ReferenceGrant's namespace.
		var crossNSHttpRoutes []gatewayv1.HTTPRoute
		for _, httpRoute := range httpRoutes.Items {
			if httpRoute.Namespace != refGrant.Namespace {
				crossNSHttpRoutes = append(crossNSHttpRoutes, httpRoute)
				break
			}
		}

		// Apply minimal ReferenceGrant checks
		var requests []reconcile.Request
		for _, crossNSHttpRoute := range crossNSHttpRoutes {

			// Check ReferenceGrant.Spec.From
			fromMatch := false
			for _, from := range refGrant.Spec.From {
				// Check that the from kind is HTTPRoute, group is gateway.networking.k8s.io and
				// Namespace is HttpRoute Namespace
				if from.Kind == "HTTPRoute" && from.Group == gatewayv1.GroupName &&
					string(from.Namespace) == crossNSHttpRoute.Namespace {
					fromMatch = true
					break
				}
			}
			if !fromMatch {
				continue
			}

			// Check ReferenceGrant.Spec.To
			toMatch := false
			for _, to := range refGrant.Spec.To {
				// Check that the to kind is "Service" and group is empty
				if to.Kind != "Service" || to.Group != "" {
					continue
				}
				// Check that the to name is nil
				if to.Name == nil {
					toMatch = true
					break
				}
				// Check that the to name is the svc name
				svcName := string(*to.Name)
				toMatch = checkReferenceGrantSvc(&crossNSHttpRoute, svcName, refGrant.Namespace)
				if toMatch {
					break
				}
			}

			if toMatch {
				requests = append(requests, reconcile.Request{
					NamespacedName: client.ObjectKey{
						Namespace: crossNSHttpRoute.Namespace,
						Name:      crossNSHttpRoute.Name,
					},
				})
			}

		}
		// return deduped requests
		return lo.Uniq(requests)
	}
}

// Check that the ReferenceGrant to name is the svc name
func checkReferenceGrantSvc(crossNSHttpRoute *gatewayv1.HTTPRoute, svcName, refGrantNS string) bool {
	if crossNSHttpRoute == nil || svcName == "" || refGrantNS == "" {
		return false
	}
	toMatch := false
	for _, rule := range crossNSHttpRoute.Spec.Rules {
		for _, ref := range rule.BackendRefs {
			// Check if the svc name is backend ref name and
			// backend ref namespace is ReferenceGrant namespace
			if ref.Namespace != nil &&
				string(*ref.Namespace) == refGrantNS &&
				string(ref.Name) == svcName {
				toMatch = true
				break
			}
		}
		if toMatch {
			break
		}
	}
	return toMatch
}
