# Implement HttpRoute Index and Mapping

## Index function
`func IndexHTTPRouteBackendNamespaces`

An indexer that extracts unique backend namespaces from an HTTPRoute.

- Leverage a map to dedup the backend namespaces.
  - Time complexity is O(n).
  - Space complexity is O(n).
  - The order is deterministic.

## Map function
`func MapReferenceGrantToHTTPRoutes`

A mapper that given a ReferenceGrant event returns reconcile requests for HTTPRoutes that might be affected.

1. List all HTTPRoutes whose indexed backend namespaces include the ReferenceGrant's namespace.
2. Include only HTTPRoutes that have at least one cross-namespace backend ref into the ReferenceGrant's namespace.
3. Apply ReferenceGrant checks.
4. Leverage 3rd party `lo.Uniq` to dedup the reconcile requests.
    - Time complexity is O(n).
    - Space complexity is O(n).
    - The order of `lo.Uniq` is determined by the order of element in the input slice. However, the order of reconcile requests is not deterministic as the `HTTPRouteList` in `client` is not deterministic.

## Run Unit Tests
```
route> go test ./...
ok      github.com/YianZong/route/pkg      0.113s
```

## Q&A

> How to prevent webhook downtime from blocking CR creation in production?

- Configuration Choices
    1. Failure Policy and Timeout
        - Set the failurePolicy to Ignore for non-critical webhooks so that CR creation continues even if the webhook is unavailable, while critical validations can use Fail.
        - Adjust the timeoutSeconds to a reasonable value (default 10s) to avoid long blocking periods. Ensure the webhook service can respond within this window.

    2. Scope Limitation
        - Limit webhooks to specific namespaces using namespaceSelector to avoid unnecessary calls for system-critical resources. 
        - Use objectSelector to filter which resources trigger the webhook, reducing load and potential failure impact. 
    
- Rollout Strategy
    1. Staged Deployment
        - Deploy webhooks in stages: start with a test namespace, then gradually expand to production namespaces.
        - Monitor webhook latency and error rates before full rollout.
    
    2. Use a load balancer to ensure webhook availability
        - Admission webhooks should leverage some form of load-balancing to provide high availability and performance benefits. 
        - If a webhook is running within the cluster, run multiple webhook backends behind a Service of type ClusterIP.

    3. Retry and Idempotency
        - Implement retry logic for webhook calls or CR creation attempts, using exponential backoff to handle transient failures. 
        - Ensure webhook handlers are idempotent, so repeated events do not cause inconsistent state. 
    
    4. Observability and Alerts
        - Monitor webhook health and response times using metrics and logging.
        - Set up alerts for timeouts or failures to respond quickly before production impact.
    
    5. Fallback Mechanisms
        - For critical CRs, consider pre-validating resources or using mutating webhooks with defaulting logic that can safely handle missing webhook responses. 
        - Maintain a backup admission path or temporary bypass for emergency CR creation if the webhook service is down.
