# StorageGrid Operator Architecture Documentation

This directory contains comprehensive architecture documentation for the StorageGrid Operator, explaining the design decisions, patterns, and internal structure of the project.

## 📚 Documentation Index

### Core Architecture

#### [Controller Patterns](./controller-patterns.md)
Explains the fundamental architectural patterns used across all controllers in the StorageGrid Operator:

- **doReconcile Pattern**: Separation of Kubernetes controller mechanics from business logic
- **Reconciliation Context (rctx)**: Structured state management during reconciliation
- **Modular Functions**: Single-responsibility reconciliation steps
- **Condition Management**: Standardized status reporting across all resources
- **Error Handling**: Structured error management and recovery strategies

*Essential reading for developers working on controller logic.*

#### [Status and Conditions](./status-conditions.md)
Defines the condition vocabulary every resource uses, how `Ready` is derived, and which status
fields the namespaced S3Tenant shows compared to the cluster-scoped S3TenantAccount:

- **Ready / Synced / Deleting** on every kind, one `<Dependency>Ready` condition per dependency
- **Prior art**: Kubernetes API conventions, Cluster API v1beta2, Crossplane, kstatus
- **Migration table** from the old condition types

*Read before adding a condition or a status field.*

#### [Separation of Concerns](./separation-of-concerns.md)
Details the clear architectural boundaries between different layers of the system:

- **Controller Layer** (`internal/controller/`): Kubernetes-native operations and orchestration
- **Grid Package** (`pkg/grid/`): StorageGrid backend interactions and business logic  
- **Utility Package** (`pkg/kube/`): Reusable Kubernetes operations
- **Testing Strategy**: How to test each layer independently
- **Guidelines**: Where to add new functionality

*Critical for understanding where to place new code and maintaining clean architecture.*

#### [Tenant Relationship](./tenant-relationship.md)
Explains the relationship between `S3Tenant` and `S3TenantAccount` resources:

- **S3Tenant**: Namespace-scoped resource representing a tenant within a specific Kubernetes namespace. Provides the user-facing interface for managing tenant-related configurations and policies.
- **S3TenantAccount**: Cluster-scoped resource managing the actual StorageGrid tenant. Handles backend operations such as creation, updates, and deletion of the tenant in StorageGrid.

*Necessary for understanding how tenants are modeled and managed.*

#### [Event Architecture](./events.md)
Describes the event recording implementation and design decisions:

- **Pattern Selection**: PV/PVC approach without cross-resource propagation
- **Emission Timing**: Immediate emission for real-time visibility
- **Event Frequency**: State-change only emission to prevent spam
- **Critical Events**: S3 endpoint access, backend connection, health monitoring
- **Implementation**: 64 unique event reasons across 5 controllers

*Important for understanding observability and troubleshooting workflows.*

#### [Policy System](./policy-system.md)
Explains the S3 policy architecture covering both identity-based (group) and resource-based (bucket) policies:

- **Policy Definitions**: S3Policy and GlobalS3Policy as reusable, consumer-agnostic rule sets
- **Group Policies via S3Access**: Identity-based binding applied to StorageGrid tenant groups
- **Bucket Policies via S3Bucket**: Resource-based binding with Principal, applied via PutBucketPolicy
- **Policy Evaluation**: How StorageGrid evaluates both mechanisms together
- **Deprecation**: Migration from raw `bucketPolicyJson` to structured `bucketPolicies`
- **Render Pipeline**: How policies are rendered, resolved, and applied by each consumer

*Essential for understanding the access control model and how policies flow from definition to enforcement.*

#### [Drain Operations](./drain-operations.md)
Explains the bucket drain functionality and why tenant-level drain was not implemented:

- **Bucket Drain State Machine**: Phase transitions and reconciliation logic
- **Configuration Precedence**: Bucket > StorageGrid > Defaults
- **Polling Strategy**: Two-tier approach (fast initially, slower for large buckets)
- **Status Tracking**: Full observability into drain progress
- **YAGNI Decision**: Why tenant drain orchestration was deliberately not built

*Essential for understanding bucket deletion workflows and lifecycle management.*

#### [Bucket Import](./bucket-import.md)
Documents how existing S3 buckets can be imported into Kubernetes management:

- **S3 Tagging Approach**: Why we use S3 bucket tags for ownership tracking
- **Ownership Tags**: The four tags used to track bucket ownership
- **Import Flow**: Step-by-step import process with validation
- **Conflict Resolution**: Handling buckets managed by other CRs
- **Force Ownership**: Disaster recovery override mechanism
- **Security Considerations**: Tag tampering and cross-cluster scenarios

*Essential for brownfield deployments and migrating existing buckets.*

## 🏗️ Architectural Principles

The StorageGrid Operator is built on several key architectural principles:

### 1. **Clean Separation of Concerns**
- Clear boundaries between Kubernetes operations and StorageGrid backend logic
- Each package has well-defined responsibilities
- Minimal cross-layer dependencies

### 2. **Consistent Controller Patterns**
- All five controllers follow the same `doReconcile` pattern
- Standardized reconciliation context structure
- Uniform error handling and condition management

### 3. **Modularity and Reusability**
- Individual reconciliation functions with single responsibilities
- Reusable utility functions across controllers
- Grid package functions shared between controllers

### 4. **Operational Excellence**
- Comprehensive status reporting with conditions
- Structured logging throughout the system
- Idempotent operations for reliability

### 5. **Developer Experience**
- Clear guidelines for adding new functionality
- Consistent patterns reduce cognitive load
- Comprehensive documentation and examples

## 🎯 Quick Reference

### For New Developers

1. **Start with**: [Controller Patterns](./controller-patterns.md) to understand the basic structure
2. **Then read**: [Separation of Concerns](./separation-of-concerns.md) to understand where to add code
3. **Follow**: The guidelines in each document for adding new functionality

### Understanding the Flow

1. **User creates** an `S3Tenant` resource
2. **S3Tenant controller** creates an `S3TenantAccount` 
3. **S3TenantAccount controller** interacts with StorageGrid backend
4. **Status propagates** back through the resource hierarchy
5. **User creates** `S3Bucket` resources within the tenant

---

This architecture documentation is designed to help developers understand and contribute to the StorageGrid Operator effectively. Each document builds upon the others to provide a comprehensive view of the system's design and implementation.