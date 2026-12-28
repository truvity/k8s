# Changelog

The first release is v0.1.0 (its heading carries no date until the tag is cut).
Entries are written for someone deciding whether to bump: what changed for
them, and for anything breaking, what to do.

## v0.58.0

- `pkg/talos/schematic`: **several builds of one Talos version from your own installer.** `Installer.TagSuffix` follows the Talos version in the tag of an `Image` (`<image>:v1.14.2-1`), so a board built by your own pipeline can name its build and still move with `TalosVersion`. It is refused without `Image`.
- `pkg/talos/machineconfig`: **the etcd encryption key's name.** `Cluster.EtcdEncryptionKeyName` renames the key the API server encrypts Secrets with, keeping the bundle's secret: for a running cluster whose configs were generated with another name than this release's Talos generates. The API server finds the key of a stored value by that name, so set it to the running cluster's before applying a config.
- `pkg/talos/machineconfig`: **a user volume on a whole disk.** `LocalVolume.VolumeType` `disk` takes a whole device, such as a logical volume or an array declared by a patch; `minSize` and `maxSize` are then refused.
- Unset, all three render byte-identically, so nothing to do on bump. None of them is tried on hardware yet.

## v0.57.0

- `charts/cilium-crds`: **Cilium CRDs 1.20.6.** The chart moves from `1.20.4` to `1.20.6`, the upstream version it mirrors, and the release publishes it as `oci://ghcr.io/truvity/charts/cilium-crds:1.20.6`; `1.20.4` stays in the registry. No schema changes: the same 22 CRDs with the same versions, fields and validation rules; only field descriptions and the `controller-gen.kubebuilder.io/version` annotation differ. Install `cilium-crds` and the `cilium` chart at the same version: bump both to `1.20.6` together.

## v0.56.0

- `guardrails-projects`: **the Pod Identity guard can reserve the platform's role classes.** `podIdentityAdmission.reservedRoleSuffixes` (for example `[.ack-project]`) refuses an association whose `roleARN` or `roleRef.from.name` ends with one of them, and with `checkTarget` also its `targetRoleARN` or `targetRoleRef.from.name`. A vendor-first prefix `<cluster>-<namespace>.` covers the namespace's own ACK builder; with this, no association binds it or hops into it. Each entry is a dot and a class. The default `[]` renders nothing new, so nothing to do on bump.

## v0.55.0

- `pkg/aws/ackfactory`: **a dotted builder can be scoped to its whole installation.** `ProjectRole.Installation` makes a dotted builder (`Vendor` and `Customer` set) scope its policy's name patterns, its `project` tag and its default SSM prefix to `<Vendor>-<Name>-<Customer>[-<Part>]` instead of `Name`. The policy is then the default builder's for a project named after the installation; only the role's name, `<cluster>-<Vendor>-<Name>-<Customer>[-<Part>].ack-project`, differs. Use it for a product installed once per customer, so one customer's builder reaches none of another's installation. Without the field nothing changes; with it but without the dotted shape, `ProjectRoles` refuses the entry.

## v0.54.0

- `pkg/aws/ackfactory`: **a builder role can live in another account (a customer's own account).** `Cluster.ForeignBuilders` lists, by exact ARN, builder roles of the cluster's projects in other accounts; every controller (`IAM` with `withProjectAssume`, `EKSWith` with `ProjectAssume`, and the service controllers) may then assume them, after the two own-account patterns. Each entry must be a role ARN with no path or wildcard, in the cluster's partition, in another account, named as a builder of the cluster (`<cluster>-ack-project-<project>` or `<cluster>-<...>.ack-project`); `Validate` refuses the rest and duplicates. `ProjectRolesOptions.AccountID` creates the builders in that account (pass a provider of it in `ResourceOptions`): their boundary and identity policy name it, their trust still names the cluster account's controllers. It is refused with `PodIdentity`, since an association belongs to the cluster's account. With neither set nothing renders differently: the service controllers' policy document is byte-identical (now rendered from a list), so nothing to do on bump.

## v0.53.0

- `cluster-baseline`: **a create guard.** The new `createGuard` block (off by default) renders a ValidatingAdmissionPolicy and its binding that let only named principals (`allowedUsers`, `allowedUserPrefixes`, `allowedGroups`) create a namespace. The control-plane namespaces are excluded by default (`excludeNamespaces`), and `excludeNamePrefixes` skips more. `[Warn, Audit]` and `failurePolicy: Ignore` by default; add `Deny` (with `Fail`) once the audit log shows only the expected principals. Enabled with no principal, or with a quote in one, the render fails. Nothing renders until it is enabled, so nothing to do on bump.

## v0.52.0

- `guardrails-projects`: **a row can narrow its own baseline, and carry extra NetworkPolicies.** The optional row key `networkPolicy` takes `intraNamespace: false` (drops the same-namespace allow, both ways), `eksEgress.internetHTTPS: false` (drops the internet 443 egress rule; the API server, Pod Identity and DNS rules stay; refused when the EKS egress preset is not enabled) and `tailnetPorts.<tailnet>` (the row's own port list for a tailnet it lists; an empty list admits nothing from that tailnet). A row's `tailnetPorts` must name every tailnet the row lists, or none, so the `shared` compatibility rule cannot keep a port open that the row closed. The optional row key `extraPolicies[]` renders more NetworkPolicies in the row's namespace (each rule with a `description`); a name that is the baseline's, its `-optout`, or a duplicate fails the render. Rows without either key render byte-identically, so nothing to do on bump.

## v0.51.1

- Dependency updates.

## v0.51.0

- `guardrails-projects`: **a row can take pods out of the baseline's ingress.** The optional row key `ingressOptOut: {key, values}` makes the row's `tenant-baseline` select only pods whose label `key` is not in `values`, and adds a policy `tenant-baseline-optout` that selects the excluded pods with no ingress and the baseline's egress. The namespace's own NetworkPolicies then become the only ingress allow for those pods (fail-closed). Rows without the key render byte-identically, so nothing to do on bump.
- Dependency updates: the shared CI workflows are pinned to newer versions, and Auto Release runs on them (no change for consumers).

## v0.50.0

- `pkg/nscatalog`: **several AppProjects may share a namespace of their own company.** `Delivery.AppProjects` lists them, sorted, and is written only when there is more than one; `Delivery.AppProject` holds the primary (the first by name); `Delivery.Projects()` reads both. `AppProject.Owner` (optional; empty means the namespace's owner) refuses another company's AppProject on the namespace, as does the same AppProject listed twice. A namespace with one AppProject renders byte-identically, so nothing to do on bump.

## v0.49.0

- `charts/guardrails-projects`: **check the cross-account hop of a PodIdentityAssociation.** The guard judged `spec.roleARN` and `spec.roleRef` but not `spec.targetRoleARN` or `spec.targetRoleRef`, so an association could name any target role in any account. The new `podIdentityAdmission.checkTarget` (default `false`) turns the check on: a `targetRoleARN` must be a role ARN with no path whose name starts with the role-name part of one of the namespace's `podIdentityRolePrefixes` (a plain `startsWith`, so a dotted prefix such as `<cluster>-<vendor>-<project>-` works with no chart change) and whose account is one of the namespace's target accounts. Those are the row's new `podIdentityTargetAccounts` and the new top-level `podIdentityTargetAccounts` map (a union); a namespace with none uses the new `podIdentityAdmission.targetAccounts` (default `[]`). With no account for a namespace, every `targetRoleARN` is refused. `targetRoleRef` is refused unless the new `podIdentityAdmission.allowTargetRoleRef` is `true` (default `false`); then it is checked like `roleRef`, by the `Role`'s name in the same namespace, since the policy cannot read the `Role`'s account. `validationActions` apply as before, so roll out with `[Warn, Audit]` first. Nothing renders differently with `checkTarget` unset: every existing render is byte-identical, and only the cases `tests/cases/guardrails-projects/pia-admission-target` and `pia-admission-target-roleref` are added, with CEL tests in `tests/admission`.

## v0.48.0

- `pkg/aws/iamkit` and `pkg/aws/podidentity`: **a changed IAM policy description no longer replaces the policy.** IAM cannot edit a policy's description, so the provider replaces the policy when it changes, and the policy is detached from its roles for the window. `Kit.Policy` and the managed policy of `podidentity` (so every `ackfactory` service policy) are now registered with `IgnoreChanges` on `description`: the description is still an input, a new policy gets it, and a later edit of the text (a rename that changes a name quoted in it, say) shows no diff. For a live policy this changes the resource options only (the pinned `podidentity` testdata gains `ignoreChanges: [description]` and nothing else): no input, no URN and no rendered document changes, and the next apply is a no-op. The live description stays the one the policy was created with; to have it match the code, replace the policy on purpose. Roles are unchanged: `iamkit` sets no role description, and a role's description is editable in place. To keep the old behaviour set `Kit.TrackDescription` or `ManagedPolicy.TrackDescription`.

## v0.47.0

- `pkg/aws/ackfactory`: **a second name shape for the per-project builder roles.** `ProjectRole` gains `Vendor`, `Customer` and `Part` (all unset by default), and `ProjectRole.BuilderName(Cluster)` returns the role's name: the default `<cluster>-ack-project-<name>`, or with `Vendor` and `Customer` set `<cluster>-<vendor>-<name>-<customer>[-<part>].ack-project` (`BuilderSuffix` is the `.ack-project` end). Segments must be DNS labels and the name at most 64 characters; `ProjectRoles` refuses the rest before registering anything. A project can be listed more than once with different role names, so both shapes can exist at once: a role is registered under its own name and `<name>-policy`, so the default builder keeps its URNs and inputs (pinned by a test), and two entries with the same role name are refused. With `ProtectTags` a dotted builder's own-role deny names the dotted role. The controllers' assume grants (`IAM` with `withProjectAssume`, `EKSWith` with `ProjectAssume`, and every service controller's managed policy) now list `<cluster>-*.ack-project` next to `<cluster>-ack-project-*`: a live policy updates in place on the next apply (a single `Resource` string becomes a list in the service controllers' policy document), and nothing else renders differently for a caller that uses only the default shape.

- Go toolchain go1.27.4 (was go1.27.3): fixes GO-2026-6859 in `net/http`, an HTTP/1 server crash from a race in `MaxBytesReader` header handling, reported by `govulncheck` on every `vuln` run since 2026-11-11. The `go` directive stays 1.27.0, so consumers need no change; binaries and images built from this module are rebuilt with the fixed standard library.

## v0.46.0

- `charts/guardrails-projects`: **a PodIdentityAssociation ceiling for a namespace with no project row.** The new top-level `podIdentityRolePrefixes` (default `{}`) maps a namespace to its role prefixes, in the same shape and with the same checks as a row's `podIdentityRolePrefixes`. The guard reads it next to the rows' prefixes, so a namespace written by another component (the foundation's arch namespace, say) can have a ceiling without a project row: no Namespace, NetworkPolicy, quota, RBAC or IAMRoleSelector is rendered for it. A namespace named both by a row and at the top level takes the union of the two lists. Nothing renders differently until a value is set: every existing render is byte-identical, and only the new case `tests/cases/guardrails-projects/pia-admission-top-level` is added. Moving a namespace from the top level to a row, or back, changes nothing in the guard.

## v0.45.0

- `charts/guardrails-projects`: **enforce the image allow-list one namespace at a time.** A row's `images.enforce: true` (new, default `false`) makes that namespace refuse what is off its list, whatever `imageAllowList.validationActions` says. The chart renders a second binding of the same policy, `<name>-enforce` with `[Deny, Audit]`, that selects the enforcing rows' namespaces by `kubernetes.io/metadata.name`; the main binding gets the matching `NotIn` selector, so a namespace is judged by exactly one of the two. A row that enforces needs a list: `enforce` with `exempt`, or with neither `sets` nor `allow`, fails the render. Nothing renders differently until a row sets `enforce`: with no enforcing row, or with `validationActions` already holding `Deny`, there is still one binding, unchanged.
- `charts/guardrails-projects`: **IRSA mode for `podIdentities`.** `podIdentities.mode` (new: `pod-identity`, the default, or `irsa`) and an entry's own `mode` choose how a row's identity reaches its pods. In `irsa` mode the chart renders only the `ServiceAccount`, annotated with the entry's `roleARN` under `podIdentities.roleARNAnnotation` (new, default `eks.amazonaws.com/role-arn`, the key the pod identity webhook reads), and no `PodIdentityAssociation`; `clusterName` and `associationNamespace` are not needed there, and an `associationNamespace` on an `irsa` entry is refused. The schema no longer requires `associationNamespace`; the template requires it of a `pod-identity` entry instead (the text of the error for a missing one changes, the render still fails). The annotation is not a ceiling: a tenant that can edit its namespace can write any role ARN, so the role's trust policy is the gate. Nothing renders differently with `mode` unset.

## v0.44.0

- `charts/guardrails-projects`: **image allow-list.** `imageAllowList.enabled` (off by default) renders a ValidatingAdmissionPolicy and binding that refuse a pod unless every image it names is on its namespace's list: containers, init containers, ephemeral containers (`kubectl debug`) and image volumes. A list is `imageAllowList.common` plus the `sets` and `allow` of the row's new `images` key, as `host[:port]/path` entries (a trailing `/` is a path prefix, otherwise exactly that repository, with any tag or digest). A row may carry `images.exempt` with its reason instead. `imageAllowList.kinds` (empty by default) names the row kinds that must carry a list or an exemption: such a row without either fails the render. It starts as `[Warn, Audit]` like `podIdentityAdmission`; `[Deny, Audit]` enforces, and the audit annotation `offending-images` lists every offender. A namespace with no list is not checked. Nothing renders differently until a cluster enables it, and no existing golden changes. `just lint` now also checks a negative fixture's `# expect: <text>` first line against helm's error.
- `pkg/aws/podidentity`: **IRSA mode.** `Args.Mode` (new; `ModePodIdentity`, the empty default, or `ModeIRSA`) makes the role trust the cluster's IAM OIDC provider through `sts:AssumeRoleWithWebIdentity`, scoped to the issuer's audience and to the namespace's service accounts, and registers no `PodIdentityAssociation`; the pod's `ServiceAccount` carries the new `RoleARNAnnotation` (`eks.amazonaws.com/role-arn`) with the role's ARN. `Issuer`, `Partition` (empty: `aws`) and `ProviderARN` (empty: derived from the partition, `AccountID` and the issuer) are new and read only in this mode. `ClusterName`, `ClusterARN`, `Region`, `IgnoreAssociationTags` and `Imports.Associations` are refused in it, as `Issuer`, `ProviderARN` and `Partition` are in the default mode, and a wildcard service account is refused unless the caller passes `TrustPolicy`. Unset, nothing changes: the child names, the inputs and the default trust policy of the Pod Identity mode are pinned by a test that is green before and after.

## v0.43.0

- `charts/cilium-crds`: **Cilium CRDs 1.20.4.** The chart moves from `1.20.1` to `1.20.4`, the upstream version it mirrors, and the release publishes it as `oci://ghcr.io/truvity/charts/cilium-crds:1.20.4`; `1.20.1` stays in the registry. Two CRDs change: `CiliumNodeConfig` now also serves the deprecated `cilium.io/v2alpha1` version (not the storage version), and `CiliumLocalRedirectPolicy` requires at least one entry in `spec.redirectBackend.toPorts` (`minItems: 1`). Install `cilium-crds` and the `cilium` chart at the same version: bump both to `1.20.4` together.
- `github.com/klauspost/compress` v1.20.3, which fixes GO-2026-6865 (a panic decoding two-block frames).

## v0.42.0

- `pkg/aws/vpc`: **custom flow log fields and Parquet delivery.** `FlowLogs.Fields` (new) lists the record's fields by their AWS names (`srcaddr`, `pkt-dstaddr`, `interface-id`, ...) and becomes the flow log's custom format, for either destination. With the S3 destination, `FlowLogsS3Bucket.FileFormat` (new, `FlowLogsPlainText` or `FlowLogsParquet`) picks the object format and `HiveCompatiblePartitions` (new) writes `key=value` prefixes that a query engine can project without a crawler. With it, the bucket policy grants log delivery `s3:PutObject` on `AWSLogs/aws-account-id=<account>/*`, the prefix AWS writes to, instead of `AWSLogs/<account>/*`. `Validate` refuses a field that is not a field name, a field listed twice and an unknown file format. Unset, none of them registers an input, so a flow log on the defaults sees no diff. AWS cannot change any of them in place: setting, changing or clearing one on an existing flow log replaces it.

## v0.41.0

- `charts/guardrails-projects`: **ingress per tailnet.** `networkPolicy.tailnetIngress` (off by default) tells tailnets apart by a namespace label on each subnet router namespace (`routerLabel`, valued with the tailnet's name). A row lists the tailnets it admits in the new `tailnets`, and its baseline NetworkPolicy gets one ingress rule per listed tailnet: that tailnet's router pods (`routerPodSelector`) and its own `peers`, on the ports the tailnet declares (`ports`, or `allPorts: true`; exactly one). A row that lists no tailnet admits none. `shared` (off by default, a `reason` required) admits peers no tailnet owns, such as one label on every router or a masquerade range the routers share, on every port, into every row that lists any tailnet. That is the old behaviour of a single shared rule, kept for compatibility while a cluster still needs it. Nothing renders differently until a cluster enables `tailnetIngress`; to move, label each router namespace, list each row's tailnets, and drop the shared tailnet rule from `networkPolicy.ingress`.

## v0.40.0

- `pkg/aws/vpcpeering`: `RouteTables` (new) builds one side's route table map from the VPC outputs: the public route table under `PublicRouteTableKey` and each private one under its zone name. `pkg/aws/vpclayout`: `SubnetsByZone` (new) lists a logical subnet's IDs, and its zone names, in zone-name order. Both replace copies consumers kept.

## v0.39.0

- `eks-auto-node-pools` chart and `pkg/cluster`: `disruptionNodes` on a pool (`NodePoolSpec.DisruptionNodes`, a count or a percentage as a string) replaces the default budget of one node. For a large stateless spot pool that one node at a time could never pack. Unset keeps `nodes: "1"`, so nothing renders differently until a consumer sets it; `budgets` still only tighten it.

## v0.38.1

- `pkg/aws/vpclayout`: the default-network-ACL sources of a peered fleet, as pure functions over the `Plan` and `Peering` a consumer already holds. `Plan.HTTPSIngressCIDRs` (the supernet, plus for the hub the spokes the supernet does not cover; none for a network with no private subnet), `Plan.HubEgressCIDRs` (the hub's uncovered spokes, for the extra egress ports the caller picks) and `Plan.RouterlessSpokeIngress` (for a routerless spoke, the hub's public-subnet block and node-subnet blocks, as `HubSources`). Nothing existing changes.

## v0.38.0

- `charts/eks-auto-node-pools`, `pkg/cluster`: **a pool can confine its voluntary node replacement to a maintenance window.** The chart takes `nodePools[].budgets`, extra disruption budgets after the pool's default one-node budget (`nodes`, optional `reasons` of `Underutilized`, `Empty`, `Drifted`, optional `schedule` with `duration`; a schedule needs a duration). Karpenter applies the smallest budget active at a moment, so an extra budget only tightens. `pkg/cluster` gains `NodePoolSpec.MaintenanceWindow` (`Days` as `mon`..`sun`, `Start` as `HH:MM` UTC, `Duration` as hours and minutes under 24h), validated by `ValidateNodePool`, and `DeriveNodePools` writes the complement into the new `NodePool.Budgets`: one zero-node budget for `Drifted` and `Underutilized` on each stretch between a window's end and the next window's start, week-periodic. Nothing changes for a pool without a window, and for a chart without `budgets` the render is identical. A window does not hold back what is forceful: a node that reaches `expireAfter`, a spot interruption, a node repair. A node is replaced at the weekday and clock time it was born, so a node created inside the window also expires inside it. Times are UTC and do not follow daylight saving time: pick a window that stays inside the local hours you mean in both seasons.

- **Removed: `cmd/netpol-stuck-pod-repair` and `charts/netpol-stuck-pod-repair`.** The temporary workaround for the EKS network policy agent race ([aws/aws-network-policy-agent#676](https://github.com/aws/aws-network-policy-agent/issues/676)) is dropped. The image `ghcr.io/truvity/k8s/netpol-stuck-pod-repair` and the chart `oci://ghcr.io/truvity/charts/netpol-stuck-pod-repair` are no longer built or published; the last release that carries them is v0.37.1, and the versions already published stay available. A cluster that runs it should uninstall the chart. The conformance step for it is gone too. The module no longer requires `k8s.io/client-go`, `k8s.io/api`, `k8s.io/apimachinery` or `github.com/prometheus/client_golang` directly (go.mod is tidied).
- `pkg/cluster`: `DeriveCompute` (new) builds a cluster's node pools and shared NodeClasses from its preset's pools with the cluster's own on top, the pool defaults and the cluster's default class: what a consumer otherwise stitched together from `DeriveNodePools`, `ApplyDefaultNodeClass` and `DeriveNodeClasses`. `NodeClassSpec.PodSubnets` (new) is carried to `NodeClass.PodSubnets` by `DeriveNodeClasses`; it is false for a caller that does not set it, so nothing changes for one that does not call the new function.
- `pkg/aws/vpclayout`: `AZBlocks` (new) lists the per-zone blocks of the subnets whose name starts with a prefix, in subnet order and zone-name order: the ranges the pods of a pod subnet take their addresses from.
- `pkg/aws/vpc`: `DiscoveryTags` (new) returns the Kubernetes and load balancer controller discovery tags of a subnet (`kubernetes.io/cluster/<cluster>: shared`, `kubernetes.io/role/elb` on a public subnet, `kubernetes.io/role/internal-elb` where asked), for `Subnet.Tags`.
- `pkg/aws/ekscluster`: `StateKeyPolicy` (new) is the key policy of the cluster's secrets key once the account's Pulumi state encrypts with it too: the account-root statement as AWS wrote it, plus Allow statements for the operators (`OperatorRolePath`, an IAM role path pattern), for the state's replication role and for the `awskms` secrets provider. A pure function: the component's key still carries no policy of its own, and the caller attaches the document with a `kms.KeyPolicy`.
- `pkg/aws/vpclayout`: `LogicalCIDRs` (new) lists the logical blocks of the subnets whose name starts with any of the given prefixes, in subnet order (where a network's nodes live).
- `pkg/cluster`: `ValidatePoolZones` (new) refuses a pool pinned to a zone the cluster's network does not have; `ValidatePoolPodSubnets` (new) refuses a pool or shared class that asks for pod subnets on a network with none. Both are pure functions over the specs a consumer already holds.

- `charts/cluster-network-policies`: two presets, `presets.cloudflared` (egress open for the tunnel connector in `cloudflare-system`, ingress not selected) and `presets.tailscaled` (one policy per namespace in `namespaces`: ingress only from `tailnetCIDR`, default the CGNAT range `100.64.0.0/10`, egress open). Both are off by default, so the render is unchanged until a cluster turns one on; rendered after `policies`, held to the same rules (a name listed twice is refused, the chart's `protect`). A cluster that listed the same objects in `policies` can switch to the presets and gets the same NetworkPolicy objects (the listed ones come first in the render, the presets after, in the order metricsServer, cloudflared, tailscaled).

## v0.37.1

- `cmd/netpol-stuck-pod-repair`, `charts/netpol-stuck-pod-repair`: **Behaviour change, the candidate rule is narrowed.** In report mode v0.37.0 flagged an ordinary crash-looping Deployment pod (a failing readiness probe, no network involvement); in `act` mode that would delete such pods every cooldown and could trip the self-stop that disables real repairs. A pod is now a candidate only when BOTH a `PolicyEndpoint` in its namespace lists it (network policy is enforced on it) AND a `timeoutPatterns` hit (default `i/o timeout`, `connect: connection timed out`) is in a container's last termination message or the tail of its log. A triggered pod that fails either is logged once at info as `skipped: not the race` (`skip`: `no-policy-endpoint` or `no-timeout-evidence`), is not counted in `netpol_repair_candidates` and is never deleted; no metric was added and the existing names are unchanged. A cluster without the PolicyEndpoint API, or a controller that cannot list it, therefore reports nothing. **Breaking for values and flags:** `requireTimeoutEvidence` / `-require-timeout-evidence` is removed (the rule is no longer optional; the chart's schema rejects the key, so delete it from your values), and `timeoutPatterns` must have at least one entry. The container logs are now read for every pod that meets a trigger, not only when the flag was on.

## v0.37.0

- Go toolchain go1.27.3 (was go1.27.2): fixes GO-2026-6809 in `crypto/x509`, reported by `govulncheck`. The `go` directive stays 1.27.0, so consumers need no change; binaries and images built from this module are rebuilt with the fixed standard library.
- `cmd/netpol-stuck-pod-repair` and `charts/netpol-stuck-pod-repair` (new, **temporary**): a workaround for the EKS network policy agent race [aws/aws-network-policy-agent#676](https://github.com/aws/aws-network-policy-agent/issues/676) (fix [#705](https://github.com/aws/aws-network-policy-agent/pull/705), not released), which leaves a pod Running with an empty eBPF egress map until it is deleted. One controller per cluster examines the namespaces with a NetworkPolicy every minute and deletes ReplicaSet-owned pods that restarted 3 times in 15 minutes or stayed NotReady 10 minutes, when the owner has another Ready pod (or the pod is the owner's only one and has been stuck 10 minutes). Limits: 30 minutes per owner, one deletion a minute cluster-wide, and a self-stop after 5 deletions in an hour (reporting goes on; `netpol_repair_halted` is 1 until the pod restarts). Each decision records a Warning Event on the owner and a JSON log line with the evidence (node and its age, restarts, last terminations, the PolicyEndpoints that list the pod, any `i/o timeout`); an EKS `NodeDiagnostic` for the node is opt-in. **Report-only by default** (`mode: report`). Metrics: `netpol_repair_actions_total`, `netpol_repair_candidates`, `netpol_repair_halted`; the chart ships a PodMonitor. The release publishes the image `ghcr.io/truvity/k8s/netpol-stuck-pod-repair` and the chart `oci://ghcr.io/truvity/charts/netpol-stuck-pod-repair`. Remove it when the node image ships an agent release with #705 (README, section netpol-stuck-pod-repair). The module now requires `k8s.io/client-go`, `k8s.io/api`, `k8s.io/apimachinery` (v0.37.1) and `github.com/prometheus/client_golang` (v1.25.0) directly; no package outside `cmd/netpol-stuck-pod-repair` imports them.

## v0.36.0

- **Breaking: `LegacyTopLevel` is removed** from `pkg/aws/ekscluster`, `pkg/aws/eksoidc`, `pkg/aws/podidentity`, `pkg/aws/pullthroughcache`, `pkg/aws/vpc` and `pkg/aws/vpcpeering`, and `pkg/aws/ackfactory` no longer sets it on its Pod Identity roles. The option aliased every child from the URN it had directly under the stack, to adopt resources created before the component (ADR 0003). Once a stack has been applied with the component its state holds the component URNs, and the alias matches nothing. Before upgrading: apply every stack that sets it with your current version, then drop the field, and preview: no create or delete. A stack that still needs an alias for some children carries it itself (`ekscluster.Args.ChildOptions`, or a `pulumi.Transforms` on the component's options). Wrapper modules that set the field (truvity/cnpg backupstore, ci-plane runneridentity, cd registryread, artifacts ecrcache, observability credentials) drop it in their own releases first.

## v0.35.1

- `charts/guardrails-projects`: the `podIdentityAdmission` policy accepts an association that names its role by reference. `spec.roleRef.from.name` (an ACK iam `Role` CR) passes when `roleRef.from.namespace` is absent or the association's own namespace, and the name starts with the role-name part of one of the row's `podIdentityRolePrefixes` (what follows the last `/`: `<cluster>-<project>.` or the transition `<cluster>-<slug>-`). A cross-namespace reference, a foreign name, or a reference with no name is refused (warned, in the default mode). The policy cannot read the `Role` to learn its ARN, so this is a check of the `Role`'s name, which these charts keep equal to the IAM role's. Before this, validation 3 required `spec.roleARN`, so an association with only `roleRef` was flagged. Validation 3 is now three: a role must be named (`roleARN` or `roleRef`), a `roleARN` must pass the prefix rule as before, a `roleRef` must pass the rule above; when both are set, both must pass. Validations 1 and 2 are unchanged. The rendered CEL changes, so a cluster's `kubectl diff` shows the policy object only; nothing changes for a cluster with `podIdentityAdmission` off.

## v0.35.0

- `pkg/aws/ackfactory`: `EmployeeRoles` (new), a builder per employee sandbox. It registers `<cluster>-ack-project-<name>` and its policy for each `EmployeeSandbox` (the name must start with `NamePrefix`, default `emp-`), tagged `project=<name>`, `cluster=<cluster>`, trusting the controllers like a project's. Its identity policy mirrors `ProjectRoles` with every tightening on and is keyed on the role's own tags, so one document serves every sandbox: roles and policies `<cluster>-<project>.*`, buckets `<BucketPrefix><cluster>-<project>-*` (bucket-level actions only), KMS aliases `alias/<cluster>-<project>-*`; role creation only under `WorkloadBoundary`; no object access, SSM, DynamoDB, key policy, grants or key retirement; tags and its own role are protected; Pod Identity calls included. `Boundary` and `WorkloadBoundary` are required and must differ. Nothing changes for a caller that does not call it.

- `pkg/aws/ackfactory`: support for running the ACK EKS controller with the IAMRoleSelector feature gate. `EKSWith(ctx, c, o, EKSOptions{...})` is `EKS` with options, and `EKS` is `EKSWith` with none, so nothing changes for a caller that does not use it. `EKSOptions.ProjectAssume` adds `sts:AssumeRole` and `sts:TagSession` on `<cluster>-ack-project-*` to the controller's role (without it the controller cannot act as a namespace's project role); `EKSOptions.RoleNames` narrows `iam:GetRole`, `iam:PassRole` and `iam:ListAttachedRolePolicies` from `<cluster>-*` to role-name patterns. Enabling the gate itself is the controller's Helm values, `featureGates: {IAMRoleSelector: true}` and `enableCARM: false`, which are the caller's; docs/reference.md (`pkg/aws/ackfactory`) gives the order: project roles, then the controller's role, then the gate.

- `charts/guardrails-projects`: `podIdentityAdmission` renders a ValidatingAdmissionPolicy and binding for ACK `PodIdentityAssociation`s (`eks.services.k8s.aws`): `spec.namespace` must equal the association's own namespace and `spec.roleARN` must start with one of the row's new `podIdentityRolePrefixes` followed by a name without a path. A namespace with no ceiling may create none. Exempt by name: `podIdentityAdmission.exemptNamespaces` and every `podIdentities.associations` entry's `associationNamespace`; an update that does not change `spec` is skipped. The binding's `validationActions` default to `[Warn, Audit]` (observe); set `[Deny, Audit]` to enforce (`Deny` with `Warn` is refused). Off by default (`enabled: false`): the render is unchanged until a cluster turns it on. Needs Kubernetes with `admissionregistration.k8s.io/v1` ValidatingAdmissionPolicy (1.30+). The module now requires `github.com/google/cel-go` directly (a test of the rendered expressions; it was already in the build graph).

- `pkg/aws/ackfactory`, project roles (`ProjectRoles`): **the builders can now create a KMS key.** Their identity policy granted `kms:*` only on keys carrying `aws:ResourceTag/project`, a condition `kms:CreateKey` can never satisfy (a key has no tag before it exists), so the first project key requested through a builder was refused. The policy gains `kms:CreateKey` and `kms:TagResource` under `aws:RequestTag/project` equal to the project, and an explicit deny of `kms:TagResource`/`kms:UntagResource` on a key that carries another project's tag, so the tagging grant cannot be used to claim one. This changes the live role policy in place on the next update (statements added, none removed); a key with no `project` tag at all is not protected by the deny, which is why the permissions boundary of the builders should also name the tag. The rest is opt-in on `ProjectRolesOptions`, all off by default (the policy is otherwise what v0.34.1 renders):
  - `WorkloadBoundary` (a policy NAME): an explicit deny of `iam:CreateRole` and `iam:PutRolePermissionsBoundary` with any other boundary or none, so the roles a builder mints carry the workload boundary only.
  - `ProtectTags`: denies setting `project` or `cluster` to anything but the project's own value (`iam:CreateRole`, `CreatePolicy`, `TagRole`, `TagPolicy`, `kms:CreateKey`, `TagResource`, `eks:CreatePodIdentityAssociation`, `TagResource`), removing either from a role, policy, key or association, re-tagging a role or association that carries another project's tag, and changing the builder's own role (tags, inline and attached policies, trust, boundary, deletion). The boundaries and workload roles key on those two tags.
  - `RestrictKMS`: replaces `kms:*` on the project's keys with the management actions a project needs (describe, tag, rotation, description, enable, aliases) and denies `kms:PutKeyPolicy`, `CreateGrant`, `RetireGrant`, `RevokeGrant`, `ScheduleKeyDeletion` and `DisableKey`. A Key CR deleted through a builder then fails with AccessDenied: retiring a key is a platform act.
  - `DropSSM`, `DropDynamoDB`: remove the `ssm:*` grant on the parameter prefix and the DynamoDB grants.
  - `PodIdentity`: adds the Pod Identity association calls on the cluster's associations and `iam:PassRole` of the project's roles to `pods.eks.amazonaws.com` (`StringEqualsIfExists`), so the builder can be the identity of the EKS controller through an IAMRoleSelector. Add `"eks"` to `Controllers` as well.
  - `Tighten`: shorthand for `ProtectTags`, `RestrictKMS`, `DropSSM` and `DropDynamoDB`.

  The builder's own boundary is `ProjectRolesOptions.Boundary`, as before: passing another name moves the live roles to that boundary in place.

- `pkg/aws/ackfactory`: each ACK controller's own role can carry its own permissions boundary. `Service.Boundary` (a policy NAME) sets it for a service controller (s3, kms, dynamodb); empty keeps the `ServicesOptions` boundary, so nothing changes for a caller that does not set it. `IAM` and `EKS` already take the boundary from the `Options` of their own call. Changing a boundary moves the live role to it in place (no replacement).

## v0.34.1

- **Security:** `pkg/aws/ackfactory`: the `{cluster}-ack-iam` and `{cluster}-ack-eks` roles now trust only their controller's service account (`ack-iam/ack-iam-controller`, `ack-eks/ack-eks-controller`). Their trust policy pinned the account and the cluster but not the namespace or service account, so any Pod Identity association in the cluster could name either role; the service controllers' roles already carried both conditions. The trust is now podidentity's default document, derived from the same namespace and service account the association binds. The next update changes the trust policy of the two live roles in place (no replacement, no new names); the calls and their inputs are unchanged. The s3, kms and dynamodb roles are untouched.

## v0.34.0

- `cmd/identity-check`: new flag `-expect-account ID` (12 digits, optional, validated at startup; a malformed value fails the Job at once). The check fails unless the caller's account equals `ID`, and also fails if the STS `Account` field and the account in the caller's ARN disagree. Without the flag nothing changes. An image older than this release rejects the flag as unknown, so pin the release that carries it before passing `-expect-account`. The success log line gains an `account` attribute.

## v0.33.0

- `pkg/aws/vpc`: the flow logs can go to S3. `FlowLogs.Destination: "s3"` (with `FlowLogs.S3{BucketName, AccountID, Partition, ExpireDays}`) creates a private bucket (public access blocked, SSE-S3, TLS only, log-delivery policy, expiry after `ExpireDays`, default 90) and a flow log with the default format; no log group, role or role policy is registered. The flow log keeps its name, so switching an existing VPC replaces the flow log (its destination cannot change in place) and removes the group, role and policy from the program. `FlowLogs.RetainLogGroup` registers the log group with `RetainOnDelete`, so a later `Disable` or switch to S3 forgets the group in the state and leaves it, with its data, in the account. Set it in one update, switch in the next. The default (CloudWatch, no retain) is unchanged.

## v0.32.0

- **Breaking: `pkg/aws/backupbucket` is removed.** It was a forwarder, deprecated since v0.13.0, to `github.com/truvity/cnpg/v2/pkg/aws/backupstore`. To migrate, import `backupstore` and rename `BackupBucket` to `BackupStore`; every other name (`New`, `Args`, `Replica`, `Backstop`, `BackstopArgs`, `Transition`, `TypeToken`, `DefaultPartition`) is the same. Resource URNs do not move: the component's type has been `truvity:cnpg/aws:BackupStore` since the move. No importer is left in the truvity, trust-form or finttech organisations. The module no longer depends on `github.com/truvity/cnpg/v2`.

## v0.31.2

- Dependency updates.

## v0.31.1

- Release images (`ghcr.io/truvity/k8s/identity-check`) are now signed with cosign keyless and carry a GitHub build-provenance attestation, both by digest. Verify a digest, never a tag:

  ```sh
  cosign verify ghcr.io/truvity/k8s/identity-check@<digest> \
    --certificate-identity-regexp '^https://github.com/truvity/ci-workflows/\.github/workflows/sign-images\.yaml@' \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    --certificate-github-workflow-repository truvity/k8s
  gh attestation verify oci://ghcr.io/truvity/k8s/identity-check@<digest> -R truvity/k8s --signer-repo truvity/ci-workflows
  ```

## v0.31.0

- `cmd/identity-check` (new) and its image `ghcr.io/truvity/k8s/identity-check:<version>` (linux/amd64 and linux/arm64, static, distroless, nonroot), published by each release from now on. It proves the pod it runs in was admitted with an EKS Pod Identity or IRSA identity (the injected environment) and that STS accepts it (`GetCallerIdentity`, no IAM permission needed), and it never falls back to the instance metadata service. Flags: `-expect-role NAME`, `-timeout` (default 30s). It runs as a Job whose retries are new pods; charts reach it through truvity/policy's `service-lib.identityCheck`. The module now requires `aws-sdk-go-v2/config`, `feature/ec2/imds` and `service/sts`.

## v0.30.0

- `pkg/aws/vpclayout`: hub-and-spoke peering of a plan's networks. `ValidateIndexes` refuses two networks with one index (the same /16); `Peering.Validate` refuses an unknown hub or spoke, an empty or repeated connection name, a spoke with two connections and the hub peered with itself; `Plan.SpokeCIDRsOutside` lists the spokes' CIDRs a supernet does not cover (what admits "the peered VPCs" by the supernet must admit these too); `Peering.RouterlessSpokes` and `Plan.RouterlessSpokeCIDRs` list the spokes with no router of their own, which the hub's routers reach over the peering. Moved from a consumer; its results are unchanged.
- `pkg/aws/autolb` (new): `FindAutoModeNLB` returns the DNS name of the load balancer EKS Auto Mode provisioned for a Service, found by the tags Auto Mode puts on it (`TagServiceStack` = `<namespace>/<service>` and `TagClusterName`; both must match). None is "not yet" (empty, no error), two are an error, an API error is never "not yet". A read through the AWS SDK (`API` is the narrow ELBv2 surface it needs); the module now requires `aws-sdk-go-v2/service/elasticloadbalancingv2`. Moved from a consumer.
- `pkg/aws/iamkit` (new): `Kit` registers loose IAM objects with one provider, one permissions boundary and one logical-name prefix: `Policy` (a customer-managed policy, `<prefix><name>`), `Role` (a role with one policy attached, `<prefix><name>` and `<prefix><name>/attachment`), `BareRole` (no policy of its own) and `Attach` (a shared managed policy to a role by name, `<prefix><label>`). The names are the prefix and the caller's name, nothing else, so a program that registered the same objects by hand adopts the kit with no change of URN. Nothing imports. `JSON` / `MustJSON` render a document; the policy language's keys, values, condition operators and STS trust actions are constants. Moved from a consumer.
- `pkg/aws/ekscluster`: three optional children. `Args.APIIngressCIDRs` (one cluster security group rule admitting a CIDR on 443, the API endpoint, each; kind `api-ingress`, `Key` its index, default name `<c>-api-ingress-<index>`), `Args.APIRecord` (a Route 53 CNAME to the endpoint's host; kind `api-record`, `<c>-api-record`) and `Args.NodeECR` (the node role's inline policies `cross-account-ecr-pull` for other accounts' registries and `ptc-import` for the pull-through cache, rendered by `aws:iam/getPolicyDocument`; kind `node-inline-policy`). `Args.ChildOptions` adds resource options to one child, for an alias from an older name. With `LegacyTopLevel` the new children carry the no-parent alias like every other, so a stack that registered them loose adopts them with no change. None set: nothing changes.
- `charts/cluster-network-policies`: `presets.metricsServer` renders metrics-server's egress policy from the node and service ranges (kubelets on 10250, the API server on 443, DNS on 53 to `dnsPeers`, the service range and the node ranges), after `policies[]` and held to the same rules. Off by default: the render is unchanged until a cluster turns it on.
- `charts/guardrails-projects`: `networkPolicy.eksEgress` appends, after the shared `egress` rules, the egress every workload of an EKS cluster needs: the API server (443 to the node and service ranges), HTTPS to the internet except the instance metadata service, the EKS Pod Identity Agent and DNS (to `dnsPeers`, the service range and the node ranges). Off by default: the render is unchanged until a cluster turns it on.

## v0.29.0

- `charts/eks-auto-node-pools`: `nodePools[].instanceTypes` pins a pool to exact EC2 instance types (`node.kubernetes.io/instance-type In [...]`, intersected with `categories` and `maxInstanceCpu`), and `nodePools[].consolidateAfter` replaces `poolDefaults.consolidateAfter` for one pool. Both optional; unset renders what earlier releases rendered. The full golden case now sets both on its `ci` pool.
- `pkg/cluster`: `NodePoolSpec.InstanceTypes` and `.ConsolidateAfter` (and the same `NodePool` fields) feed those chart keys; a malformed instance type or duration is refused.

## v0.28.0

- `pkg/aws/vpc`: `Args.DefaultNACLPeerIngress` (new, optional, at most twenty `PeerIngress{CIDR, Port}`), the inbound twin of `DefaultNACLPeerEgress`: TCP allowances from one IPv4 CIDR to one port, as rules 160 to 179 of the default network ACL, appended after every other inbound rule. For low ports (SSH, HTTP) reached from a peered VPC. Empty keeps the rule set as it was; 0.0.0.0/0 and ports outside 1 to 65535 are refused.

## v0.27.0

- `pkg/aws/vpc`: `Args.DefaultNACLPeerEgress` (new, optional, at most twenty `PeerEgress{CIDR, Port}`) adds outbound TCP allowances to one port of one IPv4 CIDR, as rules 160 to 179 of the default network ACL, appended after every other rule. For low ports the ephemeral range does not cover (SSH, HTTP) on a peered VPC. Empty keeps the rule set as it was; 0.0.0.0/0 and ports outside 1 to 65535 are refused.

## v0.26.0

- `charts/cluster-pki` (new, published from the next tag): the cluster's internal CA as cert-manager objects: a self-signed or offline-minted root, an optional intermediate, the ClusterIssuer workloads use; CA keys never rotated on renewal, objects protected. `docs/talos.md` gains the cluster PKI section (the bundle's CAs and their rotation, the workloads' CA).
- Conformance (`hack/conformance.sh`, its own CI workflow): the Talos machine configs validated by the real talosctl, and Cilium with the Talos values on a kind cluster without CNI or kube-proxy, exercising LB-IPAM and L2 announcements, NetworkPolicy enforcement, local volumes, the internal CA and the etcd backup objects under Pod Security restricted.
- `pkg/talos/oidc` (new): the ServiceAccount issuer's discovery document and JWKS generated offline from the signing key, as kube-apiserver serves them.
- `pkg/aws/oidcissuer` (new): `truvity:k8s/aws:OidcIssuer` publishes them to an S3-compatible bucket and optionally registers an IAM OpenID Connect provider; `TrustPolicy` for ServiceAccounts. With `docs/talos.md`'s workload identity section (amazon-eks-pod-identity-webhook on a self-hosted cluster).
- `charts/local-volumes` (new, published from the next tag): no-provisioner StorageClasses and local PersistentVolumes pinned to their node and optionally reserved for one claim; paths must live under the nodes' user volumes (`/var/mnt/`). `docs/talos.md` gains the storage section (local volumes for databases, Longhorn for the rest).
- `charts/talos-etcd-backup` (new, published from the next tag): a talos.dev ServiceAccount with `os:etcd:backup` and a CronJob running siderolabs/talos-backup to an S3-compatible bucket, age-encrypted (environment contract of talos-backup v0.1.0-beta.2), with static credentials or a self-projected web identity token; restricted Pod Security. `docs/talos.md` gains the restore procedure. `just lint` lints a chart with required values against `tests/lint/<chart>.yaml`.
- `pkg/talos/schematic` (new): a Talos Image Factory schematic, its ID computed offline as the factory computes it, and `Installer.Reference` (the pinned installer image of a schematic and a Talos version).
- `pkg/talos/machineconfig` (new): renders a self-hosted Talos 1.14 cluster's machine configs offline from a declared `Cluster` and its secrets bundle, with Talos' own generator and strict client-side validation: pinned installer, no CNI and no kube-proxy for Cilium by default, ServiceAccount issuer and JWKS URI, control plane VIP, node subnets, user volumes, Talos API access; caller patches per cluster, role and node; the talosconfig; and the cluster under the provider-neutral contract.
- `charts/cilium-config` (new, published from the next tag): LoadBalancer IP pools (LB-IPAM), L2 announcements (on by default, one policy that announces every LoadBalancer address) and, as an option, the BGP control plane's cluster configs, peer configs and advertisements. Refuses a pool with no blocks, a block that is both a CIDR and a range, an L2 policy that announces nothing, BGP objects while BGP is off, and a peer config reference to nothing.
- `pkg/talos/cilium` (new): the upstream Cilium chart's values for a Talos cluster (KubePrism, kube-proxy replacement, cgroup and capability settings Talos needs, L2 announcements or BGP, native routing, devices).
- `pkg/cluster/clusterout` (new): `Output`, the Pulumi output of a `cluster.Outputs`, with `Name()`, `Endpoint()`, `CertificateAuthorityPEM()`, `OIDCIssuer()` and `Validated()`. Every provider component reports its contract in a `Contract` field of this type.
- `pkg/aws/ekscluster`: `EksCluster.Contract` reports the cluster under the provider-neutral contract (endpoint, PEM certificate authority, the cluster's token issuer, `Args.Capabilities` or `DefaultCapabilities()`). `Args.UpgradePolicy` (`STANDARD` or `EXTENDED`) and `Args.DeletionProtection` set the cluster's support policy and EKS's own deletion protection. Unset (the default), the cluster's inputs are what earlier releases sent: an adopted cluster previews no change.
- `charts/cluster-foundation`: `priorityClasses.<name>` renders PriorityClasses (`value`, required `description`, at most one `globalDefault`, `preemptionPolicy`); a `system-` name or a value above one billion is refused. Nothing renders without it.
- `pkg/aws/vpc`: a test pins that a public-only VPC (no private subnet, `NATNone`) has empty `PrivateRouteTableIDs`, `NATGatewayIDs` and `NATEIPIDs`. The component already behaves so; a caller that exports a per-zone map by indexing `PrivateRouteTableIDs[az]` for every zone gets the zero `StringOutput`, which Pulumi serialises as its unknown-value sentinel, so range over the map instead.

## v0.25.0

- `pkg/nscatalog`, `pkg/cluster` (BREAKING): the Pod Security input is the cluster's defaults plus EXCEPTIONS, not a list of every namespace. `Build` now labels every row it derives with the defaults unless `PodSecurity.Namespaces` names it (a name with no row is an error); the system namespaces and Kargo's controller and component namespaces are labelled only where an exception names them. Who stamps the labels is derived from the row's writer (system and Kargo rows: the cluster-baseline chart; guardrails-projects rows and the foundation's: the owner); a namespace no other input names, or one a component owns that the cluster-baseline chart must label, comes in through the new `Inputs.Components` (`Component{Name, LabelWriter}`). Removed: `PodSecurity.BaselineOwned` and `IsBaselineOwned` (and its `Validate` rule), `Resolve`, `ResolvedPodSecurity` and `WithOwnedRow`; use `OwnerOf` on a row for what its owner stamps. To migrate: delete every row of your table that takes the defaults, keep the exceptions, pass `Components` for the namespaces nothing else names.

## v0.24.0

- `pkg/aws/ekscluster`: `Args.AccessEntries` (one `STANDARD` access entry and one access policy association per principal, cluster- or namespace-scoped) and `Args.CoreDNS` (the coredns add-on; its Corefile is `StockCorefile` of `DefaultCoreDNSVersion`, or the caller's, with the `Extras` lines inserted above the `kubernetes` stanza). New child kinds `access-entry`, `access-policy`, `coredns`, default names `<c>-access-<name>`, `<c>-access-<name>-policy`, `<c>-coredns`; with `LegacyTopLevel` they carry the no-parent alias like every other child, so a stack that registered them loose adopts them with no change. Neither set: nothing changes.

## v0.23.0

- `pkg/nscatalog`: `Build` derives one cluster's catalog from its facts (`Inputs`: the Pod Security table, the foundation's namespaces, the tenant inventory, the business projects, the listener groups' selectors, the shared broker, the delivery projects, Kargo). Every project, CI and employee namespace is written by `guardrails-projects`, which stamps its Pod Security labels and renders its ACK role selector; the label keys are the caller's (`LabelKeys`, with `Identity`). The tenancy naming (`EmployeeNamespace`, `CIRepoNamespace`, `Tenancy.Namespaces`) comes with it. Moved from a consumer; its catalogs are unchanged.
- `pkg/cluster`: the Pod Security table (`PodSecurity`: `Validate`, `Resolve` to what a Namespace's owner stamps per row, the same labels `cluster-baseline.resolve` renders; `WithDeletableRows`, `ResolvedPodSecurity.WithOwnedRow`) and the label guard (`DeriveLabelGuard`, `LabelGuard.Validate`: who may write the protected namespace labels). Moved from a consumer.
- `charts/cluster-baseline`: the schema refuses a namespace whose `level` departs from `podSecurity.level` without a `reason` (the template already did; a schema error names the namespace before anything renders).

## v0.22.0

- `pkg/aws/ackfactory`: a project's ACK role can list KMS aliases and create, update and delete aliases named `alias/*-<project>-*` (an alias ARN carries no tags, so the tag condition cannot cover it). Using an alias still needs the project-tagged key.

## v0.21.0

- `pkg/aws/vpclayout`: the address plan of a fleet of VPCs as arithmetic over declared facts: `Plan.VPCCIDR`, `DNSIP`, `PublicSubnetCIDR`, `Calculate` (each logical subnet cut into one block per AZ, /24 slots in a /22 or larger per-AZ blocks, overlaps and misalignment refused), `FilterAZs` (a region's AZs by slot index) and the `SubnetName` / `AZSuffix` naming of a subnet's Name tag. Moved from a consumer; the CIDRs and names are unchanged. The output is what `pkg/aws/vpc` takes as `Args`.

## v0.20.0

- `pkg/cluster`: the EKS Auto Mode node pool derivation (`DeriveNodePools`, `DeriveNodeClasses`, `ApplyDefaultNodeClass`: the `eks-auto-node-pools` chart's `nodePools` and `nodeClasses` from declared pools, with the taints, the node role name and gp3's baseline filled in) and the input rules of a declared pool (`ValidateNodePool`, `ValidateNodeClass`, `ValidateEphemeralStorage`). A pool that states no architecture, capacity type or instance category takes the caller's `PoolDefaults`; the library has none of its own.
- `charts/eks-auto-node-pools`: the schema refuses what the NodeClass or Karpenter would refuse later: an instance category outside c, m, r, t; `maxInstanceCpu` of 1 (Auto Mode admits no instance at or below 1 vCPU); `iops` above 16000; `throughput` above 1000. Four refusal fixtures.

## v0.19.0

- `pkg/nscatalog`: the namespace catalog contract (one row per cluster and namespace, one column group per concern), its YAML encoding (`Marshal` takes the provenance header the caller stamps; `Unmarshal`, `MarshalUnder`) and the read-only live check (`Compare`, with `ManagedByDomains`, `CompareACKSelectors`, the kubectl JSON parsers). Moved from a consumer; no behaviour change.

## v0.18.0

- `charts/guardrails-projects`: `projects[].podIdentities` (names under
  `podIdentities.associations`) renders a ServiceAccount in the row's
  namespace and an ACK PodIdentityAssociation `<namespace>-<name>` in the
  association's own namespace. Nothing renders without it.

## v0.17.0

- `pkg/aws/ackfactory`: `ProjectRolesOptions.ForbiddenRoles`, role-name patterns a project role may not touch (an explicit `iam:*` deny, so it wins over the project-prefixed allow): for a role the platform's own identity mints for a project, such as an archive role, whose name contains the project's name. Empty: the policy is unchanged.

## v0.16.0

- `charts/guardrails-projects` (new, published from the next tag): the
  guardrails of every project namespace from a list of project rows, for an
  L3 `-projects` Application: Namespace with labels and Pod Security,
  baseline NetworkPolicy, quota and LimitRange by profile, Roles and
  RoleBindings, an ACK IAMRoleSelector per ceiling, shared ClusterRoles.
  Namespaces and selectors carry `Prune=false,Delete=false`.

## v0.15.0

- `charts/cluster-baseline`: the per-namespace guardrails kit, all opt-in:
  a namespace's own `labels` beside its Pod Security labels; in the
  default-deny NetworkPolicy, `intraNamespace` and `ingress`/`egress` allow
  rules (verbatim, each with a `description`); `rbac` (namespaced Roles and
  RoleBindings, ClusterRoles with `aggregateTo`); `ackRoleSelectors` (one ACK
  IAMRoleSelector per namespace, by name, protected by default). A release
  that sets none of them renders exactly what the previous one did.
- `charts/cluster-baseline`: `podSecurity.namespaces.<ns>.modes.<kind>.enabled:
  false` switches one label kind off for one namespace (a warn-first namespace
  on an enforcing cluster); like any departure from the defaults it needs a
  `reason`.

## v0.14.0

- `charts/cluster-baseline`: `labelGuard`, a ValidatingAdmissionPolicy that
  lets only named principals (`allowedUsers`, `allowedUserPrefixes`,
  `allowedGroups`) set, change or remove protected namespace labels
  (`protectedPrefixes`, default the Pod Security labels; `protectedDomains`,
  a domain and its subdomains). Off by default, `[Warn, Audit]` when on: a
  release that does not set it renders exactly what the previous one did.

## v0.13.0

- **Deprecated:** `pkg/aws/backupbucket` moves to `github.com/truvity/cnpg/v2/pkg/aws/backupstore` (K5: the backup bucket belongs to the CNPG family) and is now a forwarder of type aliases and one function, for one release. Importers keep compiling; to migrate, change the import path and `BackupBucket` to `BackupStore`. The component's Pulumi type is now `truvity:cnpg/aws:BackupStore`, aliased from `truvity:k8s/aws:BackupBucket`, so a stack that deployed it from here previews with no change and no replace. k8s now depends on `truvity/cnpg/v2`. The package is removed in the release after next.

## v0.12.0

- `pkg/aws/ackfactory`: the AWS identity of the ACK controllers, lifted from a
  cluster program: `IAM` and `EKS` (the roles of the controllers that mint IAM
  roles and Pod Identity associations), `Services` (the s3, kms and dynamodb
  controllers' roles, adopting a live policy, role or association through a
  `Lookup` the caller implements, so no cloud SDK is added) and `ProjectRoles`
  (one capability role per project, under a boundary the caller names). Plain
  functions, not a component: the same resources under the same logical names,
  so a stack that registered them itself previews no change. Cluster,
  account, region, partition, boundary names and projects are inputs.

- `charts/cluster-network-policies`: a cluster's own NetworkPolicies as data,
  published to `oci://ghcr.io/truvity/charts/cluster-network-policies` from the
  next tag. One `NetworkPolicy` per entry of `policies`: name, namespace, pod
  selector, policy types and the rules verbatim, with a sync wave and optional
  Argo CD deletion protection. Every entry needs a `reason`; the render refuses
  rules for a direction the policy does not list, a duplicate and an unknown
  key. The chart renders the shape, the caller says what is admitted; it never
  renders a Namespace. `just lint` and `just test` cover it (schema, 13
  refused fixtures, goldens).

- `charts/tenancy` is deprecated (`deprecated: true` in `Chart.yaml`, so Helm
  prints a notice on install and pull). Nothing is removed and what the chart
  renders does not change. Tenancy is moving to guidelines (a contract in
  `truvity/policy`), thin per-tenant values and a per-tenant identity
  ServiceAccount; the generic objects already have homes in `cluster-foundation`,
  `cluster-baseline` and `cluster-network-policies`. The window, which ends on
  conditions and not a date, and what the chart gets until then (fixes only) are
  in `docs/decisions/0004-tenancy-deprecation.md`. If you install this chart: no
  action now; plan the move before the window ends.

## v0.11.0

- `charts/tenancy`: renders each tenant's `Namespace`, with its Pod Security
  labels and deletion protection, where the tenant's profile (or the tenant)
  carries a `namespace` map; a tenant with `namespace: false` is a namespace
  someone else renders. `podSecurity` (`level`, `version`, `modes`) is required
  once one is rendered; a `namespace` may say its own `level` (a different one
  needs a `reason`, carried in the annotation `podSecurity.reasonAnnotation` names) and `modes` (a subset of `warn`, `audit`, `enforce`, no
  repeats, at least one). A list of modes without `enforce` is a warn-first
  rollout and is refused unless `unenforced: true` (on the entry or profile, or
  `podSecurity.unenforced`) says it is on purpose. `protect` has a `namespace`
  feature (profile or entry), and `syncWaves.namespaces` orders them. Nothing
  changes for a values file that does not use it. This supersedes the
  per-namespace `modes` proposed for `cluster-foundation`: the tenant
  namespaces move here, and `cluster-foundation` keeps the cluster's own.
  `just lint` no longer forbids a Namespace in the tenancy goldens; one golden
  case (profiles that enforce, warn-first and opt out) and 16 refused fixtures
  cover it. `Chart.yaml`, `values.yaml` and `docs/reference.md` describe it.

## v0.10.0

- `charts/cluster-foundation`: the objects a cluster needs before any workload,
  as data, published to `oci://ghcr.io/truvity/charts/cluster-foundation` from
  the next tag. `namespaces` renders one whole `Namespace` per entry with its
  Pod Security labels (level, version and every mode are required values; an
  entry that departs from the default level must carry a `reason`; a mode list
  without `enforce` is refused unless `podSecurity.unenforced` says it is on
  purpose) and `argocd.argoproj.io/sync-options: Prune=false,Delete=false`
  (`protect`, on by default, overridable per entry). `clusterRoleBindings` binds
  groups, users or service accounts to a ClusterRole. `storageClasses` renders
  StorageClasses, one of them optionally the default. `eksAuto.networkPolicyController`
  renders the `amazon-vpc-cni` ConfigMap that turns the EKS Auto Mode
  NetworkPolicy controller on. It is for the tool that OWNS a namespace;
  `cluster-baseline` stays the labels-only chart for namespaces someone else
  owns. Nothing is defaulted to an estate: every list is empty.
- `charts/eks-auto-node-pools`: Karpenter `NodePool`s and the EKS Auto Mode
  `NodeClass`es they need, published to
  `oci://ghcr.io/truvity/charts/eks-auto-node-pools` from the next tag. Pools
  take architectures, capacity types, instance categories, taints, limits, zone
  pins and expiry; one disruption budget per pool keeps consolidation to a node
  at a time. Subnet tags, the node role and the cluster name are values; the
  built-in `default` class is never rendered. `protect` (on by default) marks
  every object so Argo CD neither prunes nor deletes it.
  `just lint` and `just test` cover both charts (schema, 18 and 15 refused
  fixtures, goldens).
- `charts/tenancy`: the per-tenant plumbing of a shared cluster, published to
  `oci://ghcr.io/truvity/charts/tenancy` from the next tag. For each listed
  tenant namespace it renders a baseline `NetworkPolicy` (default-deny both
  ways plus ordered rules that may be limited to some profiles), a
  `ResourceQuota` and `LimitRange`, namespaced `Role`s and `RoleBinding`s, a
  NATS account (the NACK `ServiceAccount`, its token `Secret` and the `Account`)
  and `ServiceAccount`s with their EKS `PodIdentityAssociation`s, which live in
  a namespace the tenant cannot edit; and cluster-wide `ClusterRole`s that can
  aggregate into `admin`, `edit` or `view`. Tenants share a profile (tier) that
  carries the policy, quota, labels and per-feature protection. It never
  renders a Namespace: that is `cluster-foundation`'s object. `protect`
  (`true`, `"prune-only"` or `false`, per feature and per entry) controls the
  Argo CD `sync-options`. A tenant that names a missing profile, a binding to a
  Role the tenant does not have, NATS without servers or a pod identity that is
  not declared is refused. Nothing is defaulted to an estate. `just lint` and
  `just test` cover it (schema, 37 refused fixtures, goldens).

## v0.9.0

- `charts/volume-snapshot-crds` (the CSI external-snapshotter CRDs) and `charts/cilium-crds` (the Cilium CRDs) move here from `truvity/ocictl` and are published from here (`oci://ghcr.io/truvity/charts/<name>`) at the UPSTREAM version they mirror, as they were from `truvity/ocictl`: `8.6.0` and `1.20.1` today, both already in the registry, so the first release here publishes nothing for them. A release publishes a chart only when its version is not in the registry yet, and never overwrites one. The rendered CRDs are byte-identical to the ocictl charts. The CRDs are generated from each `crdctl.yaml` by `just crds` (crdctl from a pinned `truvity/ocictl` release) and committed; `just crds-check` fails when they drift from the pinned upstream.

## v0.8.0

- `charts/cluster-baseline`: the Pod Security Admission baseline as a Helm
  chart, published to `oci://ghcr.io/truvity/charts/cluster-baseline` from the
  next tag. It renders one labels-only `Namespace` per entry of
  `podSecurity.namespaces`, to be applied server-side so it owns the PSA labels
  and nothing else. The defaults are warn-first: every listed namespace is
  warned and audited at `restricted`, nothing is enforced. A namespace may
  override its level, or one label kind, only with a `reason`, which the render
  enforces and records as an annotation. Version pinning per mode, an
  enforce canary per namespace, and `protect` (on by default: Helm keeps and
  Argo CD neither prunes nor deletes a namespace that leaves the list). The
  list of namespaces is empty by default: the estate names its own.
  `just lint` and `just test` now cover the chart (schema, ten refused
  fixtures, four golden renders); the devbox pins `kubernetes-helm`.
- `charts/cluster-baseline`: a guard, and three extras, all off until switched
  on. `guard.enabled` renders a `ValidatingAdmissionPolicy` and binding that
  warn and audit (`validationActions`, `Deny` allowed later;
  `failurePolicy: Ignore`) when a namespace is created, or updated to drop its
  labels, with no Pod Security label; the control-plane namespaces are
  excluded, the list is configurable. Per listed namespace, opt-in:
  `networkPolicy` (default-deny ingress and/or egress; a `dnsEgress` decision
  is required when egress is denied; configurable name, to avoid duplicating
  an owner's deny policy), `resourceQuota` (values only; a `reason` or an
  `owner` required) and `limitRange` (container defaults and bounds; a `reason`
  or an `owner` required, as for quotas, enforced by the schema and the
  render). Each has a `protect` switch, per kind and per entry. Only the
  default-deny policy is protected by default (Helm keeps it, Argo CD neither
  prunes nor deletes it): an accidental prune of it is silent, whereas
  removing a quota or a limit range only relaxes a limit. No
  cluster-wide baseline floor is offered; namespaces move to `restricted` one
  at a time. 16 more refused fixtures and three more golden renders.

## v0.7.0

- `pkg/aws/eksoidc`: the external OIDC issuer association of an EKS cluster
  as a component, `truvity:k8s/aws:EksOidc`: one `eks.IdentityProviderConfig`
  with the issuer URL (https), the client id (the audience) and the
  association's name. The username comes from `sub` with no prefix (`-`) and
  the groups from `groups` unless `UsernameClaim`, `UsernamePrefix` or
  `GroupsClaim` say otherwise. EKS admits one such association per cluster, so
  the child always registers with delete-before-replace. It refuses a missing
  provider or cluster name, an empty client id, association name or issuer URL,
  an issuer URL that is not https and a naming hook that returns an empty name,
  all reported at once. The child's name comes from a caller-supplied hook. It
  is protected unless `Protect` points at false: replacing it is a 10 to 15
  minute cluster update with OIDC sign-in down. `LegacyTopLevel` adopts a loose
  association by alias.

## v0.6.0

- `pkg/aws/ekscluster`: an EKS Auto Mode cluster as a component,
  `truvity:k8s/aws:EksCluster`. The cluster, the KMS key its secrets are
  encrypted with (rotation always on, 365 days by default) and its alias, the
  cluster role and the node role with their managed policies (the caller
  passes the ARNs) and the node role's inline policies, and the control-plane
  log group (90 days by default). The shape is fixed: API authentication mode,
  private-only endpoint unless `PublicEndpoint`, no bootstrap creator-admin,
  no self-managed add-ons, EKS-managed compute, load balancing and block
  storage. The cluster comes back as `Cluster` for the access entries, rules
  and add-ons the caller attaches. Trust documents default to the EKS and EC2
  services and `ClusterTrustPolicy` / `NodeTrustPolicy` replace them
  verbatim. It refuses a missing provider, name, version, subnet or service
  CIDR, a service CIDR that is not IPv4, an empty or repeated subnet, policy
  or inline policy, no cluster policy, one name for both roles, an unknown log
  type, a key rotation period outside 90 to 2560 days and a naming hook that
  returns an empty or repeated name, all reported at once. Every child's name
  comes from a caller-supplied hook. The cluster, the key and both roles are
  protected unless `Protect` points at false. `LegacyTopLevel` adopts loose
  resources by alias.

## v0.5.0

- `pkg/aws/podidentity`: an EKS Pod Identity role as a component,
  `truvity:k8s/aws:PodIdentity`. One IAM role, its trust policy and one
  `PodIdentityAssociation` per service account; the permissions are the
  caller's (an inline role policy, a managed policy the component creates and
  attaches, or both). The default trust policy is always scoped to the
  cluster (source account and source ARN) and to the namespace and service
  accounts; `TrustPolicy` replaces it verbatim, for adopting a role whose
  document was rendered another way. It refuses a missing provider or
  cluster, an empty role name or namespace, no service account or a repeated
  one, no way to render the trust, a permission with no name or document, an
  import for an unlisted service account and a naming hook that returns an
  empty or repeated name, all reported at once. Every child's name comes from
  a caller-supplied hook; there is no estate default. Nothing is protected
  unless `Protect` is true. `Imports` adopts an existing role, policy,
  attachment or association by ID, and `IgnoreAssociationTags` leaves the
  tags another tool set. `LegacyTopLevel` adopts loose resources by alias.

## v0.4.0

- `pkg/aws/vpc`: a VPC as a component, `truvity:k8s/aws:Vpc`. The caller
  states the IPv4 CIDR, the availability zones and the logical subnets (one
  CIDR per zone each, a public or private type, an explicit IPv6 /64 index);
  the component adds the internet gateway and public route table, one private
  route table per zone, IPv6 (an Amazon-provided /56, a /64 per subnet, an
  egress-only gateway; `DisableIPv6` turns it off), NAT egress for the private
  route tables (`NAT`: one gateway by default, one per zone, or none), S3 and
  DynamoDB gateway endpoints (`GatewayEndpoints`), an emptied default security
  group, a restrictive default network ACL (with `DefaultNACLHTTPSIngress` for
  peered VPCs; `KeepDefaultSecurityGroup` and `KeepDefaultNACL` opt out) and
  CloudWatch flow logs with a 365-day default retention (`FlowLogs`). It
  refuses a bad CIDR, subnets outside the VPC or overlapping, a subnet that
  does not span exactly the listed zones, colliding or out-of-range IPv6
  indexes, a NAT with no public subnet, a missing provider and a naming hook
  that returns an empty or repeated name, all reported at once. Every child's
  name comes from a caller-supplied hook, and tags can be set per child; there
  is no estate default. The VPC and the subnets are protected unless `Protect`
  points at false. The default network ACL is owned whole by the component:
  a rule added to it elsewhere is deleted by the next apply. `LegacyTopLevel`
  adopts loose resources by alias.

## v0.3.0

- `pkg/aws/vpcpeering`: a VPC peering as a component,
  `truvity:k8s/aws:VpcPeering`. A connection requested from one side and
  accepted from the other (accounts and regions differ: the caller supplies
  one AWS provider per side), a route to the other VPC's CIDR in every route
  table listed on each side (IPv6 too when both IPv6 CIDRs are given),
  optional DNS-resolution options per side and optional private hosted-zone
  associations (cross-account ones authorize first). It refuses overlapping
  IPv4 CIDRs, a missing provider, a side with no route table and a half
  IPv6 pair, all reported at once. Every child's name comes from a
  caller-supplied hook; there is no estate default. It creates no network
  ACL or security group rules. The connection and its accepter are protected
  unless `Protect` points at false. `LegacyTopLevel` adopts loose resources
  by alias.

## v0.2.0

- `pkg/aws/backupbucket`: the cross-account backup bucket as a component,
  `truvity:k8s/aws:BackupBucket`. A versioned bucket in a backup account
  with its own KMS key (rotation on, retained on delete), a bucket policy
  that admits a named writer role, an optional read-only role and list-only
  roles and denies `s3:DeleteObjectVersion` outside the backup account, a
  caller-supplied lifecycle (`Backstop` builds the common rule), optional
  COMPLIANCE Object Lock, and an optional same-account replica in another
  region with its replication role. Names, tags, key descriptions, the
  replication role's permissions boundary and the partition are inputs; none
  has an estate default. The bucket, the replica bucket and both keys are
  protected unless `Protect` points at false. `LegacyTopLevel` adopts loose
  resources by alias, including the SDK's former-type aliases re-expressed
  with no parent, so a state that still holds the pre-v2 type resolves.

## v0.1.0

- The provider-neutral cluster contract (`pkg/cluster`): `Outputs` (name,
  endpoint, certificate authority, OIDC issuer, capabilities), the six
  capabilities (node pools, storage, network policy, workload identity, load
  balancing, API access) and `Outputs.Validate`, which refuses an outputs
  value a consumer could not safely use and reports every problem at once.
- `pkg/aws/pullthroughcache`: the ECR pull-through cache as a component,
  `truvity:k8s/aws:PullThroughCache`. One rule per upstream registry, and for
  an upstream that needs credentials a Secrets Manager secret (under the
  `ecr-pullthroughcache/` name prefix ECR requires) and its version. The
  caller supplies the credentials as Pulumi string inputs and may supply a
  naming hook; `LegacyTopLevel` aliases every child from its URN as a loose
  resource under the stack, so existing resources are adopted in place. It
  reports the prefixes so the caller can grant the pull permissions.
