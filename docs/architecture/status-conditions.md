# Status and Conditions

This document defines how every custom resource of the operator reports its state: which
conditions exist, what they mean, how `Ready` is derived, and which status fields a
namespace user sees compared to a platform administrator. Extend the vocabulary here and in
[api/v1alpha1/condition_types.go](../../api/v1alpha1/condition_types.go), never inline.

## Prior art

The model follows the [Kubernetes API conventions](https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md#typical-status-properties)
and borrows from the big CNCF operators:

| Source | What we take from it |
|---|---|
| Kubernetes API conventions | `metav1.Condition` with `observedGeneration`; PascalCase types that name an observed state (adjective / past participle); one-word CamelCase `reason`, human `message`; a summary `Ready` condition; *minimize copying values from a referenced object to the referrer*. |
| [Cluster API v1beta2 status](https://github.com/kubernetes-sigs/cluster-api/blob/main/docs/proposals/20240916-improve-status-in-CAPI-resources.md) | `Ready` as an explicit summary whose message names what blocks it; one condition per dependency (`InfrastructureReady` → our `StorageGridReady`, `TenantReady`); a `Deleting` condition that explains what a deletion waits for; keeping `phase` as a convenience for `kubectl get` while tools use conditions. |
| Crossplane (and AWS ACK's `ResourceSynced`) | `Synced` = "the last reconcile applied the desired state to the external system without error", separate from `Ready` = "the external resource is usable". Claim (namespaced) vs. composite (cluster-scoped) split mirrors our `S3Tenant` / `S3TenantAccount`. |
| Flux / kstatus | Top-level `status.observedGeneration` on every kind, and a `Ready` condition from the first reconcile, so `kubectl wait`, Argo CD and Flux health checks work without custom rules. |
| PersistentVolume / PersistentVolumeClaim | `Bound` on both sides of a claim. |

## Rules

1. **Every kind has `Ready`, `Synced` and `status.observedGeneration`.** `Ready` is the one
   condition dashboards, alerts (`S3ResourceNotReady`) and `kubectl wait --for=condition=Ready`
   use.
2. **`Ready` is derived, never set directly by a reconcile step** (policies are the one
   exception, as they have no sub-conditions). `kube.Summarize` makes it `False` when a
   condition it summarizes is `False`, `Unknown` when the controller cannot tell yet (a
   summarized condition is missing, `Unknown`, or from an older generation) and `True`
   otherwise, with reason `Available`. When not `True`, its `reason` is that of the first
   `False` condition (else the first unmet one) and its message lists every blocker as
   `<Type>: <message>`, joined by `; `.
3. **A condition counts only if it was set for the current generation**, unless it records a
   fact (`Created`). A stale one reports reason `Reconciling`.
4. **Waits are not failures.** A deletion blocked on linked buckets, a pending claim or a
   bucket name conflict keep `Synced=True` with a reason that names the wait; only `Ready`
   (and `Deleting` / `Bound`) report it.
5. **Reasons are CamelCase and name the cause** (`StorageGridNotReady`, `QuotaExceeded`,
   `WaitingForBuckets`, `CreateFailed`), not the code path (`...ReconcileFailed`).
   Messages are sentences a user can act on and never say "requeuing".
6. **Conditions that drive behaviour keep their names forever.** `Created`, `Bound`,
   `Retained`, `RetainThenDelete` and `DeletionTimestampReached` are read by the controllers
   (creation, import and the account phase machine depend on them), and the code compares
   the reasons `QuotaExceeded`, `GridClientInitFailed`, `StorageGridNotReady` and (on the
   S3Tenant `Bound`) `AccountNotReady`. Renaming any of them changes behaviour for existing
   objects.
7. **Renamed types are migrated, not dropped.** At the start of a reconcile each controller
   carries every legacy type over to its replacement when that is not set yet (keeping status,
   reason, message, generation and transition time) and removes the legacy types
   (`kube.MigrateConditions` with the controller's `...ConditionRenames` table). The first
   reconcile after an upgrade therefore derives phases and event gates from the same state as
   the previous version did; dropping them instead would, for example, flip a waiting bucket
   from Pending to Failed.
8. **Status is written once per reconcile, and only when it changed**, with
   `kube.PatchStatus`, which also keeps `lastTransitionTime` meaningful: it only moves when a
   condition's status really changed, not when a reconcile set it False and True again.
   See [Controller Patterns](./controller-patterns.md#writing-status).
9. **Messages are bounded.** `kube.SetCondition` cuts messages to
   `kube.MaxConditionMessageLength` (the API server rejects a status whose condition message
   exceeds 32768 characters), and every `conditions` list is capped at 32 entries.
10. **No stale True.** A condition the controller cannot evaluate in a reconcile is set to
    `Unknown` (for example the S3Tenant's `ConfigurationSynced` while its account is not bound),
    or carries an `observedGeneration` that shows it is from an older generation.

## Conditions by kind

| Condition | StorageGrid | S3TenantClass | S3TenantAccount | S3Tenant | S3Bucket | S3Access | (Global)S3Policy |
|---|---|---|---|---|---|---|---|
| `Ready` (summary) | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| `Synced` | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| `Deleting` | | | ✔ | ✔ | ✔ | | |
| `Reachable` | ✔ (in Ready) | | | | | | |
| `S3ObjectLockSupported` | ✔ | | | | | | |
| `StorageGridReady` | | ✔ (in Ready) | ✔ (in Ready) | | | | |
| `QuotaSufficient` | | | ✔ (in Ready) | | | | |
| `Bound` | | | ✔ (phase only) | ✔ (in Ready) | | | |
| `Created` | | | ✔ | | ✔ (in Ready) | | |
| `Retained` / `RetainThenDelete` / `DeletionTimestampReached` | | | ✔ | | | | |
| `ConfigurationSynced` (account applied the spec) | | | | ✔ | | | |
| `TenantReady` | | | | | ✔ (in Ready) | ✔ (in Ready) | |
| `ObjectLockSynced` / `LifecycleSynced` / `ConsistencySynced` / `PolicySynced` | | | | | ✔ | | |
| `Draining` | | | | | ✔ | | |
| `OwnershipConflict` (abnormal-true) | | | | | ✔ | ✔ | |

"in Ready" marks the conditions `Ready` summarizes.

### Replaced condition types

| Old | New | On upgrade |
|---|---|---|
| `ReconcileSucceeded` | `Synced` | carried over |
| `BackingResourceReady` | `StorageGridReady` (S3TenantAccount, S3TenantClass), `TenantReady` (S3Bucket, S3Access) | carried over |
| `BackingResourceReady`, `Pending` (S3Tenant) | `Bound` | dropped, recomputed |
| `AccountReady` (S3Tenant) | `Bound` | carried over |
| `ConfigurationSynced` (S3Bucket) | `ObjectLockSynced` | carried over |
| `Created` with reason `PolicyApplied`/`BucketPolicies*` (S3Bucket) | `PolicySynced` | `Created` reason reset to `BucketCreated` |

## S3Tenant vs. S3TenantAccount

The `S3Tenant` is what a namespace user owns; the `S3TenantAccount` is cluster-scoped and,
like a PersistentVolume, only visible to platform administrators. Following the API
convention to minimize copying from a referenced object, the tenant mirrors only the
`CommonTenantStatus` block from its account:

| Field | S3Tenant | S3TenantAccount |
|---|---|---|
| `phase` | `Pending` / `Bound` / `Deleting` | full life cycle: `Pending` / `Ready` / `Bound` / `Failed` / `RetainThenDelete` / `Deleting` |
| `conditions`, `observedGeneration` | own | own |
| `quota`, `usage`, `regions`, `defaultBucketRegion` | ✔ | ✔ |
| `tenantID`, `tenantManagerURL`, `gridEndpoint` | ✔ | ✔ |
| `adminSecretRef`, `s3AdminKeysSecretRef`, `s3EndpointConfig` | ✔ | ✔ |
| `s3TenantAccountRef`, `linkedBuckets` | ✔ | |
| `s3AdminAccessKeyId` | | ✔ |
| `description`, `observed/desiredTenantBackendName` | | ✔ |
| `tenantDeletionPolicy`, `deletionTimestamp` | | ✔ |
| `rootSecretRef`, `s3TenantRef`, `boundTenant` | | ✔ |

The tenant's conditions do not copy the account's messages either: when the account is not
usable the tenant reports `Bound=False` with reason `AccountNotReady` and the account phase,
and asks the user to involve a platform administrator if it persists.

## kubectl output

Every kind prints `READY` and `REASON` (from the `Ready` condition; `READY` is `True`,
`False` or `Unknown`), its phase where it has one, and `AGE`. Details that matter mostly to administrators (`StorageGrid`, `TenantClass`,
account name, region, access key ID) are `priority=1` and show with `kubectl get -o wide`.

```console
$ kubectl get s3tenants
NAME    READY   REASON            PHASE   CAPACITY   USED   ENDPOINT                 AGE
team-a  True    Available         Bound   100Gi      12Gi   https://s3.example:443   3d
team-b  False   AccountNotReady   Bound   50Gi              https://s3.example:443   1m
```
