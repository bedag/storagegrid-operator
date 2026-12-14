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
| PersistentVolume / PersistentVolumeClaim | `Bound` on both sides of a claim; a phase that tracks the binding (`Pending` / `Available` / `Bound`), not health. |
| kubectl and cert-manager | Column headers in the built-in style (`DELETION POLICY`, `RETAIN UNTIL`), `CLASS` for a class reference (Ingress, Gateway), `SECRET` for the Secret to mount (cert-manager), one `READY` column with `REASON` / `MESSAGE` (named as in `kubectl get events`) only in `-o wide`, as cert-manager, Crossplane and Flux show readiness, wide-only columns after `AGE`. |

## Rules

1. **Every kind has `Ready`, `Synced` and `status.observedGeneration`.** `Ready` is the one
   condition dashboards, alerts (`S3ResourceNotReady`) and `kubectl wait --for=condition=Ready`
   use.
2. **`Ready` is derived, never set directly by a reconcile step** (policies are the one
   exception, as they have no sub-conditions). `kube.Summarize` makes it `False` when a
   condition it summarizes is `False`, `Unknown` when the controller cannot tell yet (a
   summarized condition is missing, `Unknown`, or from an older generation) and `True`
   otherwise, with reason `Ready`. When not `True`, its `reason` and `message` are those
   of the first `False` condition (else the first unmet one), so `Ready` reads as one short
   sentence; `kubectl describe` lists the others.
3. **A condition counts only if it was set for the current generation**, unless it records a
   fact (`Created`). A stale one reports reason `Reconciling`.
4. **Waits are not failures.** A deletion blocked on linked buckets, a pending claim or a
   bucket name conflict, or an S3Bucket/S3Access waiting for its S3Tenant to be bound keep
   `Synced=True` with a reason that names the wait; only `Ready` (and `Deleting` / `Bound` /
   `TenantReady`) report it. A wait polls on a fixed interval instead of returning an error,
   so it never falls back to the workqueue's backoff.
5. **`Synced` never hides a failure.** A step that fails without stopping the reconcile (a
   bucket policy, a quota update) sets `Synced=False`, and the reconcile does not report
   success over it. Observed data such as usage is not desired state: failing to read it is
   logged and keeps the last value.
6. **Reasons are CamelCase and name the cause, not the code path**: `<Dependency>NotReady` /
   `<Dependency>NotFound` for a dependency, `<Action>Failed` for an error (`CreateFailed`,
   `ConnectionFailed`), `WaitingFor<Thing>` for a wait (`WaitingForAccount`,
   `WaitingForTenant`, `WaitingForBuckets`, `WaitingForBackend`).
7. **Messages are short.** One sentence, no trailing period, that names the object
   (`StorageGrid sg1 is not ready`, `Waiting for S3Tenant team-a to be bound`). Errors read
   `Failed to <action>: <error>`. A hint is added only when the user can act on it
   (`Quota exceeded: raise spec.storageQuota or delete data`); internals (finalizers,
   requeues) never appear. Times are RFC 3339 in UTC, as kubectl prints them.
8. **Conditions that drive behaviour keep their names forever.** `Created`, `Bound`,
   `Retained` and `DeletionTimestampReached` are read by the controllers (creation, import,
   the account phase and its scheduled deletion depend on them), and the code compares the
   reasons `QuotaExceeded` and `ConnectionFailed`. The S3Tenant's
   `Bound` decides whether its S3Buckets and S3Accesses may use it. Renaming any of them
   changes behaviour for existing objects.
9. **Renamed types are migrated, not dropped.** At the start of a reconcile each controller
   carries every legacy type over to its replacement when that is not set yet (keeping status,
   reason, message, generation and transition time) and removes the legacy types
   (`kube.MigrateConditions` with the controller's `...ConditionRenames` table). The first
   reconcile after an upgrade therefore derives phases and event gates from the same state as
   the previous version did; dropping them instead would, for example, flip a waiting bucket
   from Pending to Failed.
10. **Status is written once per reconcile, and only when it changed**, with
   `kube.PatchStatus`, which also keeps `lastTransitionTime` meaningful: it only moves when a
   condition's status really changed, not when a reconcile set it False and True again.
   See [Controller Patterns](./controller-patterns.md#writing-status).
11. **Messages are bounded.** `kube.SetCondition` cuts messages to
   `kube.MaxConditionMessageLength` (the API server rejects a status whose condition message
   exceeds 32768 characters), and every `conditions` list is capped at 32 entries.
12. **No stale True.** A condition the controller cannot evaluate in a reconcile is set to
    `Unknown` (for example the S3Tenant's `ConfigurationSynced` and `AccountReady` while its
    account is not bound), or carries an `observedGeneration` that shows it is from an older
    generation.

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
| `Bound` | | | ✔ (phase only) | ✔ (in Ready, gates dependents) | | | |
| `AccountReady` | | | | ✔ (in Ready) | | | |
| `Created` | | | ✔ | | ✔ (in Ready) | | |
| `Retained` (reason: the deletion policy) / `DeletionTimestampReached` | | | ✔ | | | | |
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
| `AccountReady` (S3Tenant) | `AccountReady` (unchanged) | kept |
| `ConfigurationSynced` (S3Bucket) | `ObjectLockSynced` | carried over |
| `Created` with reason `PolicyApplied`/`BucketPolicies*` (S3Bucket) | `PolicySynced` | `Created` reason reset to `BucketCreated` |
| `RetainThenDelete` (S3TenantAccount) | `Retained` with reason `RetainThenDelete` | carried over, message rewritten |

## S3Tenant vs. S3TenantAccount

The `S3Tenant` is what a namespace user owns; the `S3TenantAccount` is cluster-scoped and,
like a PersistentVolume, only visible to platform administrators. Following the API
convention to minimize copying from a referenced object, the tenant mirrors only the
`CommonTenantStatus` block from its account:

| Field | S3Tenant | S3TenantAccount |
|---|---|---|
| `phase` | `Pending` / `Bound` / `Deleting` | `Pending` / `Available` / `Bound` / `Deleting` |
| `conditions`, `observedGeneration` | own | own |
| `quota`, `usage`, `regions`, `defaultBucketRegion` | ✔ | ✔ |
| `tenantID`, `tenantManagerURL`, `gridEndpoint` | ✔ | ✔ |
| `adminSecretRef`, `s3AdminKeysSecretRef`, `s3EndpointConfig` | ✔ | ✔ |
| `s3TenantAccountRef`, `linkedBuckets` | ✔ | |
| `s3AdminAccessKeyId` | | ✔ |
| `description`, `observed/desiredTenantBackendName` | | ✔ |
| `tenantDeletionPolicy`, `deletionTimestamp` | | ✔ |
| `rootSecretRef`, `s3TenantRef`, `boundTenant` | | ✔ |

The tenant reports two separate facts about its account, like a PersistentVolumeClaim:

- **`Bound`** is the binding. It turns `True` once the account is bound to the tenant *and*
  has provisioned the backend tenant and its credentials (the account records its S3 admin
  key ID only after both credential Secrets exist). It stays `True` while the account is
  bound, even if the account is not ready for a while. The phase follows it: `Pending`
  until bound, then `Bound`.
- **`AccountReady`** is whether the bound account is usable right now. It carries the
  account's `Ready` status and reason (`StorageGridNotReady`, `QuotaExceeded`, ...) but not
  its message, which can hold backend details meant for platform administrators; for
  `QuotaExceeded` it tells the user to raise `spec.storageQuota` or delete data. The
  `AccountNotReady` warning event fires when it turns `False`, not while a new account is
  being provisioned.

`Ready` summarizes `Synced`, `Bound` and `AccountReady`. A spec change does not touch
either: `ConfigurationSynced` reports it, so `Ready` stays `True` while a quota change is
applied.

### S3Buckets and S3Accesses wait for `Bound`

An S3Bucket or S3Access uses its tenant (`S3Tenant.CanServeBackendOperations`) only when the
tenant's `Bound` is `True`; while the tenant terminates, only dependents that are themselves
being deleted may. Until then they report `TenantReady=False` with reason `TenantNotBound`
(or `TenantDeleting`), `Synced=True` with reason `WaitingForTenant`, phase `Pending`, and
poll every few seconds; S3Buckets are also woken by their tenant watch when `Bound` changes.

This matters when a tenant and its buckets and accesses are applied together: they wait
until the backend tenant and its credentials exist instead of failing on a missing Secret.
The gate does not look at `AccountReady`: a grid outage fails the dependents' own backend
calls (reported on their `Synced`), and a tenant over its quota must still let users delete
buckets. A bucket or access that never passed the gate holds no finalizer, so deleting it
before its tenant is bound completes at once. Tenants reported on by an operator older than
the `Bound` condition are judged by their phase until they are reconciled.

## Phases

`phase` is a summary for `kubectl get`; tools use conditions.

- **S3TenantAccount and S3Tenant** follow the PersistentVolume and PersistentVolumeClaim:
  the phase tracks the binding (`Pending` → `Available` → `Bound` → `Deleting` for the
  account, `Pending` → `Bound` → `Deleting` for the tenant), never health. A bound account
  whose grid is down stays `Bound` with `READY=False`. Retention is not a phase either: a
  retained account is `Available` with a `Retained` condition, and `RETAIN UNTIL` (`-o wide`)
  shows when a `RetainThenDelete` account is deleted.
- **S3Bucket and S3Access** have no binding, so their phase summarizes their state:
  `Pending`, `Ready`, `Failed`, plus `Draining` and `Deleting` for buckets. `READY` already
  says this, so `kubectl get` does not print it; it stays in the status for scripts and metrics.

## kubectl output

Every kind prints `READY` (`True`, `False` or `Unknown`, from the `Ready` condition), `PHASE`
where it says something `READY` does not (the binding of tenants and accounts), and `AGE`.
Headers follow kubectl's built-in style. Why a resource is not ready, and details that matter
mostly to administrators (`StorageGrid`, `Class`, account name, region,
`RETAIN UNTIL`), are `priority=1`: `kubectl get -o wide` shows them after `AGE`, as kubectl
does for its built-in kinds, with the `REASON` and `MESSAGE` of `Ready` last.

```console
$ kubectl get s3tenants
NAME     READY   PHASE     CAPACITY   USED   ENDPOINT                 AGE
team-a   True    Bound     100Gi      12Gi   https://s3.example:443   3d
team-b   False   Bound     50Gi       3Gi    https://s3.example:443   2d
team-c   False   Pending   10Gi                                       5s

$ kubectl get s3buckets -o wide
NAME   READY   TENANT   BUCKET NAME     OBJECTS   AGE   SIZE   REGION      ENDPOINT                 REASON           MESSAGE
logs   True    team-a   logs-1a2b3c4d   1200      3d    3Gi    us-east-1   https://s3.example:443   Ready            Bucket is ready
tmp    False   team-c                   0         5s                                                TenantNotBound   Waiting for S3Tenant team-c to be bound
```
