# Reference

## `pkg/cluster`

### `Outputs`

| Field | Type | Meaning |
| --- | --- | --- |
| `Provider` | `Provider` | The kind of component that made the cluster (`eks`, `talos`). Informational. |
| `Name` | `string` | The cluster's name, as the caller supplied it; a DNS-1123 label. |
| `Endpoint` | `string` | The API server address, an `https` URL. |
| `CertificateAuthorityPEM` | `string` | The PEM bundle to trust the API server against; PEM text, not base64. |
| `OIDCIssuer` | `string` | The `https` URL that signs ServiceAccount tokens. Required with `WorkloadIdentity`, empty otherwise. |
| `Capabilities` | `Capabilities` | The set of optional abilities the cluster offers. |

`Outputs.Validate()` returns nil, or one error that joins every problem.

### `pkg/cluster/clusterout`

Every provider component reports its contract as a `clusterout.Output`, a
Pulumi output whose element is a `cluster.Outputs`, in its `Contract` field.
`Name()`, `Endpoint()`, `CertificateAuthorityPEM()` and `OIDCIssuer()` are
string outputs of the fields; `Validated()` is the same output with
`Validate` applied, so a bad report fails every resource that depends on it.
The package is separate so `pkg/cluster` stays free of the Pulumi SDK.

```go
kubeconfigInputs := c.Contract.Validated() // any provider's component
endpoint := c.Contract.Endpoint()
```

### Capabilities

| Capability | Constant | A cluster that offers it guarantees |
| --- | --- | --- |
| `node-pools` | `NodePools` | Capacity can be declared in groups with their own shape, and scales on demand. |
| `storage` | `Storage` | A default StorageClass provisions persistent volumes dynamically. |
| `network-policy` | `NetworkPolicy` | NetworkPolicy objects are enforced, not merely accepted. |
| `workload-identity` | `WorkloadIdentity` | A pod's ServiceAccount can be exchanged for credentials outside the cluster. |
| `load-balancing` | `LoadBalancing` | A LoadBalancer Service or a Gateway gets an externally reachable address. |
| `api-access` | `APIAccess` | The API server is reachable from the places the caller named, at `Endpoint`. |

`All()` lists them in a stable order. `NewCapabilities`, `Has` and `List`
build, query and enumerate a set. A capability this version does not define
is refused by `Validate`.

### `cluster.DeriveCompute`

`cluster.DeriveCompute(ComputeInputs{...})` builds a cluster's compute model for
the `eks-auto-node-pools` chart: the preset's pools with the cluster's own on
top (same name replaces), the defaults, the cluster's default class, and the
shared NodeClasses (sorted, `PodSubnets` carried). A cluster with no pool gets
the zero `Compute` and no error; whether that is acceptable is the caller's.

## `pkg/aws/pullthroughcache`

`truvity:k8s/aws:PullThroughCache` deploys Amazon ECR pull-through cache
rules. It needs an AWS provider: pass it with `pulumi.Providers(p)`.

```go
cache, err := pullthroughcache.NewPullThroughCache(ctx, "cache", &pullthroughcache.Args{
	Upstreams: []pullthroughcache.Upstream{
		{Prefix: "hub", RegistryURL: "registry-1.docker.io", NeedsCredentials: true},
		{Prefix: "quay", RegistryURL: "quay.io"},
	},
	Credentials: map[string]pullthroughcache.Credentials{
		"hub": {Username: hubUser, Token: hubToken}, // pulumi.StringInput
	},
}, pulumi.Providers(awsProvider))
// cache.PrefixList() / cache.Prefixes: grant the pullers
// ecr:BatchImportUpstreamImage and ecr:CreateRepository on these prefixes.
```

### `Args`

| Field | Type | Meaning |
| --- | --- | --- |
| `Upstreams` | `[]Upstream` | The registries to cache; at least one. `Prefix` (2 to 30 characters ECR accepts, unique), `RegistryURL` (host, no scheme), `NeedsCredentials`. |
| `Credentials` | `map[string]Credentials` | By `Prefix`: `Username` and `Token` (`pulumi.StringInput`). Required for every upstream with `NeedsCredentials`, refused for any other prefix. The component reads no parameter store. |
| `Names` | `NameFunc` | Optional hook returning the logical name of a child for a `Kind` (`rule`, `secret`, `secret-version`) and prefix. Nil uses `DefaultName`. Names must be non-empty and unique. |

`Args.Validate()` (called by the constructor before anything is registered)
returns one error joining every problem: no upstreams, an empty, malformed
or duplicate prefix, an empty registry URL, a credentialed upstream without
both credentials, credentials for an upstream that takes none, an empty or
repeated child name.

### Children

For each upstream, with the default names:

| Child | Type | Name | Present when |
| --- | --- | --- | --- |
| rule | `aws:ecr/pullThroughCacheRule:PullThroughCacheRule` | `ptc-rule-<prefix>` | always |
| secret | `aws:secretsmanager/secret:Secret` | `ptc-secret-<prefix>` | `NeedsCredentials` |
| secret version | `aws:secretsmanager/secretVersion:SecretVersion` | `ptc-secret-version-<prefix>` | `NeedsCredentials` |

The Secrets Manager secret is named `ecr-pullthroughcache/<prefix>`, a prefix
ECR requires, in the default `aws/secretsmanager` key (ECR accepts no
customer key); its payload is `{"username": ..., "accessToken": ...}` and is
marked secret. The rule carries the secret's ARN and depends on the secret
and its version, because ECR treats a secret with no version as not found.

The component declares no aliases of its own. A caller adopting resources registered elsewhere adds them itself, for example with a `pulumi.Transforms` on the component's options. The AWS provider resource is not a child.

### Outputs

`Prefixes` (`pulumi.StringArrayOutput`) and `PrefixList()` (`[]string`): the
local repository prefixes, in the order of `Upstreams`.

## `pkg/aws/vpcpeering`

`truvity:k8s/aws:VpcPeering` deploys one VPC peering between two VPCs that
may be in different accounts and regions: the connection, its acceptance, the
routes, and optionally DNS-resolution options and private hosted-zone
associations. It takes one AWS provider per side in `Args`
(`RequesterProvider`, `AccepterProvider`), never from `pulumi.Providers`: a
default provider would put the accepter's resources in the requester's
account.

```go
p, err := vpcpeering.New(ctx, "hub-spoke", &vpcpeering.Args{
	RequesterVPCID:       hubVPC,
	AccepterVPCID:        spokeVPC,
	AccepterAccountID:    spokeAccountID,
	RequesterCIDR:        "10.64.0.0/16",
	AccepterCIDR:         "10.65.0.0/16",
	RequesterRouteTables: map[string]pulumi.StringInput{"a": hubRTA, "public": hubRTPublic},
	AccepterRouteTables:  map[string]pulumi.StringInput{"a": spokeRTA, "public": spokeRTPublic},
	RequesterProvider:    hubProvider,
	AccepterProvider:     spokeProvider,
	Names: func(c vpcpeering.Child) string { /* the names your stack already uses */ },
})
// p.ConnectionID: export it under the name you choose.
```

### `Args`

| Field | Meaning |
| --- | --- |
| `RequesterVPCID`, `AccepterVPCID` | The two VPCs. Required. |
| `AccepterAccountID` | Owner of the accepter VPC (`PeerOwnerId`). Required. |
| `AccepterRegion` | Accepter VPC region, for a cross-region peering. Empty: the requester's. |
| `RequesterCIDR`, `AccepterCIDR` | Primary IPv4 CIDRs. Required, must not overlap. |
| `RequesterIPv6CIDR`, `AccepterIPv6CIDR` | Both for IPv6 routes, or neither. |
| `RequesterRouteTables`, `AccepterRouteTables` | Route tables by caller-chosen key (an AZ name, `"public"`). At least one per side. |
| `RequesterProvider`, `AccepterProvider` | AWS providers of the two accounts and regions. Required. |
| `RequesterDNSResolution`, `AccepterDNSResolution` | `*bool`: `AllowRemoteVpcDnsResolution` for that side. Nil: no options child for it. |
| `ZoneAssociations` | Private hosted zones to associate with a VPC (`Name`, `ZoneID`, `VPCID`, `Region`, `CrossAccount`, `ZoneProvider`, `VPCProvider`). Cross-account ones need both providers and register an authorization first. |
| `Tags` | Set on the connection and the accepter. |
| `Names` | Naming hook, `func(Child) string`. Nil: `DefaultName`. |
| `Protect` | `*bool`; nil means true. |

`Args.Validate()` (called by the constructor before anything is registered)
returns one error joining every problem: overlapping or non-IPv4 CIDRs, a
missing provider, VPC or account, a side with no route table (or a nil one),
a half-specified IPv6 pair, a zone association with no name, zone, VPC,
region or provider, and a naming hook that returns an empty or repeated
name.

The component creates no network ACL rules and no security group rules. A
caller that owns a VPC's default network ACL owns its whole rule list; admit
cross-VPC traffic where the ACL and the groups are defined.

### IRSA mode

`Mode: podidentity.ModeIRSA` is for a cluster that runs the pod identity
webhook against its own OIDC issuer instead of EKS Pod Identity (see
[Talos](talos.md) and `pkg/aws/oidcissuer`). The role trusts the cluster's IAM
OIDC provider through `sts:AssumeRoleWithWebIdentity`, scoped by the issuer's
audience (`sts.amazonaws.com`) and by `system:serviceaccount:<namespace>:<sa>`
for each service account, a list in the order given (rendered by
`oidcissuer.TrustPolicy`). No association is registered: the pod's
`ServiceAccount` carries the annotation `podidentity.RoleARNAnnotation`
(`eks.amazonaws.com/role-arn`) with `RoleARN`. The children, their names and
the role's inputs are the default mode's, minus the associations.

```go
id, err := podidentity.New(ctx, "reports", &podidentity.Args{
	Provider:        provider,
	Mode:            podidentity.ModeIRSA,
	Issuer:          "https://issuer.example/cluster", // the cluster's service account issuer
	AccountID:       accountID,                       // of the OIDC provider (or set ProviderARN)
	Namespace:       "reports",
	ServiceAccounts: []string{"reports-api"},
	RoleName:        "reports",
}, pulumi.DependsOn([]pulumi.Resource{issuer})) // the provider must exist before the role is used
```

The provider ARN is `ProviderARN`, or `arn:<Partition>:iam::<AccountID>:oidc-provider/<issuer host and path>`,
which is the ARN `oidcissuer` registers. In this mode the component refuses,
all at once with the other problems: an `Issuer` that is not an `https` URL,
or has a query, a fragment or a trailing slash; no `AccountID` and no
`ProviderARN`; a wildcard service account (write the trust policy and pass it
as `TrustPolicy`, which is used verbatim in both modes); and the fields that
would be ignored, `ClusterName`, `ClusterARN`, `Region`, `IgnoreAssociationTags`
and `Imports.Associations`. In the Pod Identity mode `Issuer`, `ProviderARN`
and `Partition` are refused for the same reason, and an unknown `Mode` is
refused. The zero value of every new field leaves the default mode exactly as
it was.

### Children

`Names` receives a `Child` (`Component`, `Kind`, `Side`, `Family`, `Key`) and
returns the logical name; the defaults below use the component name `<c>`.
Names are API.

| Child | Type | Default name | Present when |
| --- | --- | --- | --- |
| connection | `aws:ec2/vpcPeeringConnection:VpcPeeringConnection` | `<c>-connection` | always (protected; requester provider) |
| accepter | `aws:ec2/vpcPeeringConnectionAccepter:VpcPeeringConnectionAccepter` | `<c>-accepter` | always (protected; accepter provider) |
| route | `aws:ec2/route:Route` | `<c>-route-<side>-<family>-<key>` | one per route table per side and family (`ipv4`; `ipv6` when both IPv6 CIDRs are set); a requester route sends the accepter CIDR to the connection and the reverse; depends on the accepter |
| DNS options | `aws:ec2/peeringConnectionOptions:PeeringConnectionOptions` | `<c>-dns-<side>` | that side's `*DNSResolution` is set |
| zone authorization | `aws:route53/vpcAssociationAuthorization:VpcAssociationAuthorization` | `<c>-zone-<name>-auth` | `ZoneAssociations[].CrossAccount` (`ZoneProvider`) |
| zone association | `aws:route53/zoneAssociation:ZoneAssociation` | `<c>-zone-<name>-assoc` | one per `ZoneAssociations` entry (`VPCProvider`) |

Requester-side children use `RequesterProvider`, accepter-side children
`AccepterProvider`. A same-account zone association uses `VPCProvider`, else
`ZoneProvider`, else the requester provider.

### Aliases

The component declares no aliases of its own. A caller adopting resources registered elsewhere adds them itself, for example with a `pulumi.Transforms` on the component's options.

### Protection

The connection and its accepter are protected unless `Protect` points at
false: deleting the connection cuts all traffic between the VPCs, so a
preview that would delete or replace it fails instead. Point `Protect` at
false only for a peering that is meant to be torn down.

### Outputs

`ConnectionID` (`pulumi.StringOutput`). The component exports no stack output
of its own: the caller names those.

## `pkg/aws/vpc`

`truvity:k8s/aws:Vpc` deploys one VPC: the VPC, its subnets and route tables,
the gateways, NAT, IPv6, hardened defaults, gateway endpoints and flow logs.
The caller states the layout; the component adds what every such VPC needs.
It takes one AWS provider in `Args.Provider`, never from `pulumi.Providers`.

```go
v, err := vpc.New(ctx, "net", &vpc.Args{
	Provider:          provider,
	Region:            "us-east-1",
	CIDR:              "10.0.0.0/16",
	AvailabilityZones: []string{"us-east-1a", "us-east-1b"},
	Subnets: []vpc.Subnet{
		{Name: "public", Type: vpc.Public, IPv6Index: 0, CIDRs: map[string]string{
			"us-east-1a": "10.0.0.0/24", "us-east-1b": "10.0.1.0/24"}},
		{Name: "app", Type: vpc.Private, IPv6Index: 4, CIDRs: map[string]string{
			"us-east-1a": "10.0.4.0/24", "us-east-1b": "10.0.5.0/24"}},
	},
	Names: func(c vpc.Child) string { /* the names your stack already uses */ },
})
// v.VPCID, v.SubnetIDs["app"]["us-east-1a"], ...: export them under the names you choose.
```

### `Args`

| Field | Default | Meaning |
| --- | --- | --- |
| `Provider` | required | The AWS provider every child uses. |
| `Region` | required with endpoints | For the endpoints' service names, `com.amazonaws.<region>.<service>`. |
| `CIDR` | required | The VPC's IPv4 CIDR, `/16` to `/28`. |
| `DisableIPv6` | IPv6 on | On: an Amazon-provided `/56`, a `/64` per subnet and zone with addresses assigned on creation, `::/0` to the internet gateway in the public route table and to an egress-only gateway in each private one. |
| `AvailabilityZones` | required | The zones the VPC spans; every subnet has one CIDR in each, and each gets a private route table. |
| `Subnets` | required | `Name`, `Type` (`vpc.Public` or `vpc.Private`), `CIDRs` (zone to IPv4 CIDR, inside `CIDR`, no overlap), `IPv6Index` (first `/64` index in the `/56`; the subnet's zones, sorted, take it and the following ones), `Tags`. |
| `NAT` | `vpc.NATSingle` | `NATSingle`: one gateway in the first zone, every private route table routes to it. `NATPerZone`: a gateway per zone, each private route table routes to its own. `NATNone`: no gateway and no IPv4 default route. Only when there is a private subnet. |
| `NATSubnet` | first public subnet | The public subnet the NAT gateways sit in. |
| `GatewayEndpoints` | `s3` and `dynamodb` | Nil means both, a non-nil empty slice none. Attached to the public route table and every private one. |
| `KeepDefaultSecurityGroup` | false | Leave the default security group alone. Otherwise it is emptied. |
| `KeepDefaultNACL` | false | Leave the default network ACL alone. Otherwise the component owns it (below). |
| `DefaultNACLHTTPSIngress` | none | Up to six IPv4 CIDRs allowed to reach port 443, as rules 114 to 119. For peered VPCs. |
| `FlowLogs` | on | `Disable`; `LogGroupName` (`/vpc/flow-logs/<component>`), `RoleName` (`<component>-flow-logs`), `RetentionDays` (365), `TrafficType` (`ALL`), `AggregationSeconds` (60), `PermissionsBoundaryARN` (none). |
| `Tags` | none | On every child that takes tags. |
| `ChildTags` | none | `func(Child) map[string]string`, extra tags per child, such as `Name`. |
| `Names` | `DefaultName` | Naming hook, `func(Child) string`. |
| `Protect` | true | `*bool`. |

A child's tags, in increasing precedence: `Name` (the child's `DefaultName`),
the component's structural tags (`LogicalSubnet`, `Type` and
`AvailabilityZone` on subnets; `Type` and, on private tables,
`AvailabilityZone` on route tables), `Tags`, `ChildTags` and, on a subnet,
`Subnet.Tags`.

`Args.Validate()` (called by the constructor before anything is registered)
returns one error joining every problem: a missing provider, a bad, non-IPv4
or wrongly sized CIDR, no zones, a repeated or empty zone, no subnets, a
subnet with no name, a repeated name or a bad type, a subnet that has no CIDR
in a listed zone or has one in an unlisted zone (the zone count must match),
subnet CIDRs outside the VPC or overlapping, IPv6 indexes that overlap or do
not fit the `/56`, a bad NAT mode, a NAT with no public subnet to sit in, a
`NATSubnet` that is unknown, private or set with `NATNone`, an unknown or
repeated endpoint service, a missing region while there are endpoints, more
than six HTTPS sources or a bad one, bad flow-log settings, and a naming
hook that returns an empty name or the same name twice for children of one
Pulumi type. (A subnet and its route table association are different types,
so a hook may give them one name, as an existing state often does.)

### Children

`Names` receives a `Child` (`Component`, `Kind`, `Subnet`, `AZ`, `Service`)
and returns the logical name; the defaults below use the component name
`<c>`. Names are API.

| Child | Type | Default name | Present when |
| --- | --- | --- | --- |
| VPC | `aws:ec2/vpc:Vpc` | `<c>-vpc` | always (protected) |
| default security group | `aws:ec2/defaultSecurityGroup:DefaultSecurityGroup` | `<c>-default-sg` | not `KeepDefaultSecurityGroup` |
| default network ACL | `aws:ec2/defaultNetworkAcl:DefaultNetworkAcl` | `<c>-default-nacl` | not `KeepDefaultNACL` |
| internet gateway | `aws:ec2/internetGateway:InternetGateway` | `<c>-igw` | a public subnet exists |
| public route table | `aws:ec2/routeTable:RouteTable` | `<c>-public-rt` | a public subnet exists |
| public routes | `aws:ec2/route:Route` | `<c>-public-route-ipv4`, `<c>-public-route-ipv6` | a public subnet exists (IPv6 route with IPv6) |
| egress-only gateway | `aws:ec2/egressOnlyInternetGateway:EgressOnlyInternetGateway` | `<c>-eoigw` | a private subnet exists and IPv6 is on |
| private route table | `aws:ec2/routeTable:RouteTable` | `<c>-private-rt-<az>` | per zone, when a private subnet exists |
| private IPv6 route | `aws:ec2/route:Route` | `<c>-private-route-ipv6-<az>` | per zone, with IPv6 |
| subnet | `aws:ec2/subnet:Subnet` | `<c>-subnet-<subnet>-<az>` | per subnet and zone (protected) |
| association | `aws:ec2/routeTableAssociation:RouteTableAssociation` | `<c>-subnet-<subnet>-<az>-assoc` | per subnet and zone |
| NAT address | `aws:ec2/eip:Eip` | `<c>-nat-eip-<az>` | one (first zone) with `NATSingle`, one per zone with `NATPerZone` |
| NAT gateway | `aws:ec2/natGateway:NatGateway` | `<c>-nat-<az>` | same |
| NAT route | `aws:ec2/route:Route` | `<c>-nat-route-<az>` | per zone's private route table |
| gateway endpoint | `aws:ec2/vpcEndpoint:VpcEndpoint` | `<c>-<service>-endpoint` | per entry of `GatewayEndpoints` |
| flow log group | `aws:cloudwatch/logGroup:LogGroup` | `<c>-flow-log-group` | not `FlowLogs.Disable` |
| flow log role | `aws:iam/role:Role` | `<c>-flow-log-role` | same |
| flow log policy | `aws:iam/rolePolicy:RolePolicy` | `<c>-flow-log-policy` | same; write access to the log group only |
| flow log | `aws:ec2/flowLog:FlowLog` | `<c>-flow-log` | same |

Every child uses `Args.Provider`.

### The default network ACL

With `KeepDefaultNACL` unset the component manages the default ACL with a
`DefaultNetworkAcl`, which **replaces the ACL's whole rule list on every
apply**. The component is therefore its sole owner: an `ec2.NetworkAclRule`
created elsewhere against that ACL is deleted by the next apply while its
own stack's state still claims it. Admit extra traffic with
`DefaultNACLHTTPSIngress`, or set `KeepDefaultNACL` and own the ACL yourself.

Inbound, in order: all traffic from the VPC (100, IPv6 101); ephemeral TCP
return traffic (110 to 113); HTTPS from `DefaultNACLHTTPSIngress` (114 to
119); DNS UDP return (120, 121); NTP return (130); ephemeral UDP return (140
to 143). Outbound: all traffic to the VPC (100, 101); HTTPS (110, 111); DNS
over UDP and TCP (120 to 123); NTP (130); ephemeral TCP (140 to 143) and UDP
(150 to 153). The ephemeral ranges skip port 3389, so no rule admits an admin
port from anywhere. Everything else is denied by the ACL's implicit last
rule. IPv6 rules appear only with IPv6.

### Aliases

The component declares no aliases of its own. A caller adopting resources registered elsewhere adds them itself, for example with a `pulumi.Transforms` on the component's options.

### Protection

The VPC and every subnet are protected unless `Protect` points at false:
replacing either destroys everything that lives in them, so a preview that
would delete or replace one fails instead. No other child is protected; they
are rebuilt from the program. Point `Protect` at false only for a VPC that is
meant to be torn down.

### Discovery tags

`vpc.DiscoveryTags(cluster, subnetType, internalELB)` returns the tags that let a
cluster and its load balancer controller find a subnet, for `Subnet.Tags`:
`kubernetes.io/cluster/<cluster>: shared` on every subnet,
`kubernetes.io/role/elb` on a public one and `kubernetes.io/role/internal-elb`
where `internalELB` is true. An empty cluster (a VPC that holds none) gets no
tags. `vpclayout.AZBlocks(calculated, prefix)` lists the per-zone blocks of the
subnets whose name starts with `prefix` (the ranges a pod subnet gives out).

### Outputs

`VPCID`, `IPv6CIDR`, `InternetGatewayID`, `EgressOnlyGatewayID`,
`PublicRouteTableID`, `FlowLogID` (`pulumi.StringOutput`; an empty-string
output for what the args did not ask for), `CIDR` (the string given), and the
maps `PrivateRouteTableIDs` (zone), `SubnetIDs` (subnet, zone),
`NATGatewayIDs` and `NATEIPIDs` (the zone each sits in) and
`GatewayEndpointIDs` (service). The component exports no stack output of its
own: the caller names those.

## `pkg/aws/podidentity`

`truvity:k8s/aws:PodIdentity` deploys one EKS Pod Identity role: the IAM role
whose trust policy admits the EKS Pod Identity service for one namespace and
its service accounts, the permissions it carries, and one
`PodIdentityAssociation` per service account. A role and its associations are
one component because the trust policy is what binds the role to those service
accounts. It takes its AWS provider in `Args.Provider`, never from
`pulumi.Providers`.

```go
id, err := podidentity.New(ctx, "reports", &podidentity.Args{
	Provider:        provider,
	ClusterName:     cluster.Name,
	Namespace:       "reports",
	ServiceAccounts: []string{"reports-api", "reports-job"},
	RoleName:        "reports",
	AccountID:       accountID,
	ClusterARN:      clusterARN,
	InlinePolicy:    &podidentity.InlinePolicy{Name: "access", Document: doc},
	Names: func(c podidentity.Child) string { /* the names your stack already uses */ },
})
// id.RoleARN, id.RoleName: export them under the names you choose.
```

### `Args`

| Field | Meaning |
| --- | --- |
| `Provider` | The AWS provider of the cluster's account and region. Required. |
| `ClusterName` | The cluster the associations are in; pass the cluster's `Name` output to order them after it. Required. |
| `Region` | Set on each association when not empty. Empty leaves the provider's region in force. |
| `Namespace`, `ServiceAccounts` | Which pods may assume the role: one association per service account. Required, no repeats. |
| `RoleName` | The IAM role's name. Required. |
| `PermissionsBoundary` | A permissions boundary ARN. Empty sets none. |
| `AccountID`, `ClusterARN` | Pin the default trust policy to the cluster (`aws:SourceAccount`, `aws:SourceArn`). Required unless `TrustPolicy` is set. |
| `TrustPolicy` | Replaces the default trust policy; used verbatim. For adopting a role whose trust document was rendered another way (IAM compares the JSON, the provider compares the string). |
| `InlinePolicy` | `Name`, `Document`: an inline role policy. |
| `ManagedPolicy` | `Name`, `Description`, `Document`: a customer-managed policy the component creates and attaches. |
| `IgnoreAssociationTags` | Ignore changes to the associations' `tags` and `tagsAll`. |
| `Imports` | IDs of existing `Role`, `Policy`, `Attachment` and per-service-account `Associations` to adopt. Empty creates the child. |
| `Mode` | `""` (`ModePodIdentity`, the default) or `ModeIRSA`; see below. |
| `Issuer`, `Partition`, `ProviderARN` | `ModeIRSA` only: the cluster's service account issuer URL, the ARN partition (empty: `aws`) and the IAM OIDC provider's ARN (empty: derived). Refused in the Pod Identity mode. |
| `Names` | Naming hook, `func(Child) string`. Nil: `DefaultName`. |
| `Protect` | `bool`; false (the default) protects nothing. |

`Args.Validate()` (called by the constructor before anything is registered)
returns one error joining every problem: a missing provider or cluster, an
empty role name or namespace, no service account, an empty or repeated service
account, no way to render the trust policy (neither `TrustPolicy` nor
`AccountID` and `ClusterARN`), an inline or managed policy with no name or
document, an import for a service account that is not listed, and a naming
hook that returns an empty or repeated name.

The default trust policy is always scoped: the EKS Pod Identity service, the
actions `sts:AssumeRole` and `sts:TagSession`, `aws:SourceAccount` and
`aws:SourceArn` for the cluster, and `aws:RequestTag/kubernetes-namespace` and
`aws:RequestTag/kubernetes-service-account` for the namespace and service
accounts (a string for one, a list in the order given for several). A trust
that is not scoped that way can only come through `TrustPolicy`.

### Children

`Names` receives a `Child` (`Component`, `Kind`, `Key`) and returns the
logical name; the defaults below use the component name `<c>`. Names are API.

| Child | Type | Default name | Present when |
| --- | --- | --- | --- |
| policy | `aws:iam/policy:Policy` | `<c>-policy` | `ManagedPolicy` is set |
| role | `aws:iam/role:Role` | `<c>-role` | always |
| inline policy | `aws:iam/rolePolicy:RolePolicy` | `<c>-role-policy` | `InlinePolicy` is set |
| attachment | `aws:iam/rolePolicyAttachment:RolePolicyAttachment` | `<c>-attachment` | `ManagedPolicy` is set |
| association | `aws:eks/podIdentityAssociation:PodIdentityAssociation` | `<c>-pia-<sa>` | one per service account (`Key` is the service account), in the Pod Identity mode only |

### Adopting existing resources

`Imports` makes a child adopt what exists. The IDs must be known when the
program declares the resource, so the caller looks them up first. An
association's import ID (`<cluster>,<association id>`) differs from the ID the
provider keeps in state (the bare association id): leave an import option on
an association that is already in state and the next preview plans a
replacement, whose delete succeeds and whose create may not. Set
`Imports.Associations` only while adopting.

### Aliases

The component declares no aliases of its own. A caller adopting resources registered elsewhere adds them itself, for example with a `pulumi.Transforms` on the component's options.

### Protection

Nothing is protected unless `Protect` is true, which protects the role, the
managed policy and the associations (not the inline policy or the attachment,
which are replaced with the role).

### Outputs

`RoleARN`, `RoleName` (`pulumi.StringOutput`). The component exports no stack
output of its own: the caller names those.

## `pkg/aws/ekscluster`

`truvity:k8s/aws:EksCluster` deploys one EKS Auto Mode cluster: the cluster,
the KMS key its secrets are encrypted with, the cluster's IAM role and the
Auto Mode node role with their policies, and the CloudWatch log group of the
control plane. The shape is fixed: API authentication mode, no bootstrap
creator-admin, no self-managed add-ons, a rotated customer-managed key,
control-plane logs on, EKS-managed compute, load balancing and block storage.
Access entries (`AccessEntries`), the coredns add-on (`CoreDNS`), the API
ingress rules (`APIIngressCIDRs`), the API record (`APIRecord`) and the node
role's registry policies (`NodeECR`) are children too; other security group
rules, records and add-ons are the caller's, attached to `Cluster`. It takes its AWS provider in `Args.Provider`,
never from `pulumi.Providers`.

```go
c, err := ekscluster.New(ctx, "main", &ekscluster.Args{
	Provider:        provider,
	Name:            "c1",
	Version:         "1.31",
	SubnetIDs:       subnetIDs,
	ServiceCIDR:     "172.20.0.0/16",
	ClusterPolicies: clusterPolicyARNs,
	NodePolicies:    nodePolicyARNs,
	NodeInlinePolicies: []ekscluster.InlinePolicy{{Name: "pull", Document: doc}},
	AccessEntries: []ekscluster.AccessEntry{{
		Name:         "admin",
		PrincipalARN: adminRoleARN,
		PolicyARN:    clusterAdminPolicyARN, // an EKS access policy
	}},
	Names: func(ch ekscluster.Child) string { /* the names your stack already uses */ },
})
// c.Cluster, c.KeyARN, c.NodeRoleARN: use and export them under the names you choose.
```

### `Args`

| Field | Meaning |
| --- | --- |
| `Provider` | The AWS provider of the cluster's account and region. Required. |
| `Name`, `Version` | The cluster's name and Kubernetes version. Required. |
| `SubnetIDs` | The subnets of the control plane and the nodes. Required, no repeats. |
| `ServiceCIDR` | The service IPv4 range, with no host bits. Create-time immutable: another value replaces the cluster. Required. |
| `PublicEndpoint` | Opens the API endpoint to the internet. Default false: private-only. |
| `NodePools` | EKS-managed node pools. Default `DefaultNodePools()`: `general-purpose`, `system`. |
| `LogTypes` | Control-plane log types. Default `DefaultLogTypes()`: `api`, `audit`, `authenticator`, `controllerManager`, `scheduler`. |
| `PermissionsBoundary` | A permissions boundary ARN for both roles. Empty sets none. |
| `ClusterRoleName`, `NodeRoleName` | The role names. Default `<Name>-cluster` and `<Name>-node`; they must differ. |
| `ClusterTrustPolicy`, `NodeTrustPolicy` | Replace the default trust documents; used verbatim. For adopting a role whose document was rendered another way (IAM compares the JSON, the provider compares the string). |
| `ClusterPolicies` | ARNs of the managed policies on the cluster role. Required: the caller passes ARNs, the component holds none. |
| `NodePolicies` | ARNs of the managed policies on the node role. |
| `NodeInlinePolicies` | `Name`, `Document`: inline policies of the node role. Names are unique. |
| `KeyDescription`, `KeyAlias` | Default `EKS <Name> cluster secrets encryption` and `alias/eks-<Name>-secrets`. |
| `KeyRotationDays` | 90 to 2560. Default 365. Rotation is always on. |
| `LogGroupName`, `LogRetentionDays` | Default `/aws/eks/<Name>/cluster` (the group EKS writes to) and 90 days. |
| `AccessEntries` | `Name`, `PrincipalARN`, `PolicyARN`, `Namespaces`: one `STANDARD` access entry and one access policy association per principal, scoped to the cluster, or to `Namespaces` when set. Names and principals are unique. The cluster has no bootstrap admin: with no entry nobody reaches its API. |
| `CoreDNS` | `*CoreDNS`: `Version`, `Corefile`, `Extras`. Nil installs no add-on. See below. |
| `APIIngressCIDRs` | IPv4 CIDRs the cluster security group admits on 443 (the API endpoint): one `ingress` rule each, described `HTTPS to the private EKS endpoint`, created after the cluster. No host bits, no repeats. |
| `APIRecord` | `*APIRecord`: `ZoneID`, `Name`, `TTL` (default 300). A CNAME to the endpoint's host (the endpoint without `https://`). Nil publishes none. |
| `NodeECR` | `*NodeECR`: `Partition` (default `aws`), `CrossAccount` (`[]Registry{Region, AccountID}`), `PullThroughCache` (`Registry` + `Prefixes`). Adds the node role's inline policies `cross-account-ecr-pull` (GetAuthorizationToken on `*`; BatchGetImage, GetDownloadUrlForLayer, BatchCheckLayerAvailability on each registry's `repository/*`) and `ptc-import` (BatchImportUpstreamImage, CreateRepository on `repository/<prefix>/*` of the cluster's registry), rendered by the provider's `aws:iam/getPolicyDocument`. Their names may not be `NodeInlinePolicies` names. |
| `UpgradePolicy` | `UpgradePolicyStandard` (`STANDARD`) or `UpgradePolicyExtended` (`EXTENDED`). Empty leaves it unset, so EKS keeps what the cluster has (EXTENDED for a new one). STANDARD: the cluster is upgraded when standard support ends and never pays for extended support. |
| `DeletionProtection` | `*bool`. Nil leaves it unset (off for a new cluster). True: EKS refuses to delete the cluster, a second lock beside `Protect`, which only guards this Pulumi program. |
| `Capabilities` | The contract's capabilities. Empty: `DefaultCapabilities()`, which is `node-pools`, `workload-identity`, `load-balancing`, `api-access`. Add `storage` and `network-policy` once a default StorageClass exists and the NetworkPolicy controller is on (`cluster-foundation` renders both). |
| `Tags` | Set on the key, the roles, the log group and the cluster. |
| `Names` | Naming hook, `func(Child) string`. Nil: `DefaultName`. |
| `ChildOptions` | `func(Child) []pulumi.ResourceOption`: options added to one child's (an alias from an older name, say). Nil adds none. Not for the parent or the provider. |
| `Protect` | `*bool`; nil (the default) protects. |

`Args.Validate()` (called by the constructor before anything is registered)
returns one error joining every problem: a missing provider, name, version,
subnet or service CIDR, a service CIDR that is not IPv4 or has host bits set,
an empty or repeated subnet or policy ARN, no cluster policy, an inline policy
with no name, no document or a repeated name, one name for both roles, an
unknown log type, an empty node pool, a key rotation period outside 90 to
2560 days, a negative retention, an access entry with no name, principal or
policy, a repeated access entry name or principal, an empty namespace, a
`CoreDNS.Version` other than `DefaultCoreDNSVersion` with no `Corefile`, extras
with no `kubernetes` stanza to insert them above, an empty or multi-line extra,
an `UpgradePolicy` other than `STANDARD` or `EXTENDED`, an unknown or repeated
capability, and a naming hook that returns an empty or repeated name.

The cluster is created after both roles, every policy attachment and the log
group; the access entries and the add-on after the cluster, each policy
association after its entry.

### CoreDNS

The add-on's `configurationValues` is `{"corefile": ...}`, which replaces the
WHOLE Corefile. The component renders it from `Corefile` (default
`StockCorefile`, the stock file of `DefaultCoreDNSVersion`, byte for byte)
with every line of `Extras` inserted, in order and indented four spaces, above
the `kubernetes` stanza. CoreDNS runs plugins in its compiled order, so the
position does not change when a line runs. A `Version` other than
`DefaultCoreDNSVersion` needs its own stock `Corefile`: re-read the new
version's default before a bump. Conflicts resolve with `OVERWRITE` on create
and on update.

```go
CoreDNS: &ekscluster.CoreDNS{
	Extras: []string{"rewrite name suffix .c1.example. .example. answer auto"},
},
```

On an EKS Auto Mode cluster the node-local resolver answers the cluster DNS
address ahead of the add-on's Service, so the add-on serves only what queries
it directly.

### Children

`Names` receives a `Child` (`Component`, `Kind`, `Key`) and returns the
logical name; the defaults below use the component name `<c>`. `<key>` is the
last path segment of a policy ARN, `<name>` an inline policy's name. Names are
API.

| Child | Type | Default name | Present when |
| --- | --- | --- | --- |
| key | `aws:kms/key:Key` | `<c>-key` | always |
| key alias | `aws:kms/alias:Alias` | `<c>-key-alias` | always |
| cluster role | `aws:iam/role:Role` | `<c>-cluster-role` | always |
| cluster policy | `aws:iam/rolePolicyAttachment:RolePolicyAttachment` | `<c>-cluster-role-<key>` | one per `ClusterPolicies` entry (`Key` is `<key>`) |
| node role | `aws:iam/role:Role` | `<c>-node-role` | always |
| node policy | `aws:iam/rolePolicyAttachment:RolePolicyAttachment` | `<c>-node-role-<key>` | one per `NodePolicies` entry |
| node inline policy | `aws:iam/rolePolicy:RolePolicy` | `<c>-node-role-policy-<name>` | one per `NodeInlinePolicies` entry |
| log group | `aws:cloudwatch/logGroup:LogGroup` | `<c>-logs` | always |
| cluster | `aws:eks/cluster:Cluster` | `<c>-cluster` | always |
| access entry | `aws:eks/accessEntry:AccessEntry` | `<c>-access-<name>` | one per `AccessEntries` entry (`Key` is its `Name`) |
| access policy | `aws:eks/accessPolicyAssociation:AccessPolicyAssociation` | `<c>-access-<name>-policy` | one per `AccessEntries` entry |
| coredns | `aws:eks/addon:Addon` | `<c>-coredns` | `CoreDNS` set |
| node registry policy | `aws:iam/rolePolicy:RolePolicy` | `<c>-node-role-policy-<name>` | kind `node-inline-policy`, `<name>` `cross-account-ecr-pull` / `ptc-import`, as `NodeECR` asks |
| API ingress rule | `aws:ec2/securityGroupRule:SecurityGroupRule` | `<c>-api-ingress-<index>` | one per `APIIngressCIDRs` entry (`Key` is its index) |
| API record | `aws:route53/record:Record` | `<c>-api-record` | `APIRecord` set |

### Aliases

The component declares no aliases of its own. `ChildOptions` adds options, an alias for example, to one child.

### Protection

The cluster, the KMS key and both roles are protected unless `Protect` points
at false: replacing the cluster is an outage, deleting the key loses what
decrypts the cluster's secrets, and the roles are what the cluster runs as. A
preview that would delete or replace one fails instead. No other child is
protected (access entries and the add-on included); they are rebuilt from the
program. Point `Protect` at false only
for a cluster that is meant to be torn down.

### The state key policy

`ekscluster.StateKeyPolicy(StateKeyPolicyParams{...})` returns the JSON key
policy of the secrets key once the account's Pulumi state encrypts with it too:
the account-root statement as AWS wrote it, the operators (an IAM role path
pattern, `OperatorRolePath`) decrypting the state's objects through S3 for one
bucket and using the `awskms` secrets provider (bound to the
`purpose=pulumi-state` context), and the replication role decrypting at the
source. Every statement is an Allow; the EKS service's grant keeps working. The
component's key carries no policy of its own: attach the document with a
`kms.KeyPolicy` on the key's id, which then owns it.

### Outputs

`Cluster` (`*eks.Cluster`), `KeyARN`, `ClusterRoleARN`, `ClusterRoleName`,
`NodeRoleARN`, `NodeRoleName` (`pulumi.StringOutput`). The component exports no
stack output of its own: the caller names those.

`Contract` (`clusterout.Output`) is the cluster under the provider-neutral
contract: provider `eks`, the name, the endpoint, the certificate authority
decoded from base64 to PEM, the cluster's own service-account token issuer
(empty unless `workload-identity` is in `Capabilities`) and the capabilities.

## `pkg/aws/eksoidc`

`truvity:k8s/aws:EksOidc` points one EKS cluster's API server at an external
OIDC issuer: one `eks.IdentityProviderConfig`. EKS validates the bearer token
and takes the username and the groups from its claims. It takes its AWS
provider in `Args.Provider`, never from `pulumi.Providers`. The association is a
full cluster update (10 to 15 minutes), so callers usually run it as a stack of
its own, last.

```go
o, err := eksoidc.New(ctx, "main", &eksoidc.Args{
	Provider:    provider,
	ClusterName: cluster.Name,
	ConfigName:  "issuer",
	IssuerURL:   "https://issuer.example.test",
	ClientID:    "k8s:c1",
	Names:       func(eksoidc.Child) string { /* the name your stack already uses */ },
})
```

### `Args`

| Field | Meaning |
| --- | --- |
| `Provider` | The AWS provider of the cluster's account and region. Required. |
| `ClusterName` | The cluster, a `pulumi.StringInput`. Pass the cluster's `Name` output to order the association after it. Required. |
| `ConfigName` | The association's name inside EKS. Required. |
| `IssuerURL` | The issuer, an `https://` URL. Required. |
| `ClientID` | The audience of every token the cluster accepts. Required. |
| `UsernameClaim` | Default `sub`. |
| `UsernamePrefix` | Default `-`, EKS's value for no prefix. Left unset EKS prefixes the issuer, which turns every binding on a bare name into another name. |
| `GroupsClaim` | Default `groups`. |
| `Names` | Naming hook, `func(Child) string`. Nil: `DefaultName`. |
| `Protect` | `*bool`; nil (the default) protects. |

`Args.Validate()` (called by the constructor before anything is registered)
returns one error joining every problem: a missing provider or cluster name, an
empty client id, association name or issuer URL, an issuer URL that is not
https, and a naming hook that returns an empty name.

### Children

| Child | Type | Default name | Present when |
| --- | --- | --- | --- |
| provider config | `aws:eks/identityProviderConfig:IdentityProviderConfig` | `<c>-oidc` | always |

Names are API: renaming the child replaces the association. EKS admits one
external OIDC association per cluster, so a replace disassociates first and
sign-in through the issuer is down for both legs; the child is therefore always
registered with delete-before-replace.

### Aliases

The component declares no aliases of its own. A caller adopting resources registered elsewhere adds them itself, for example with a `pulumi.Transforms` on the component's options.

### Protection

The association is protected unless `Protect` points at false: a preview that
would delete or replace it fails instead. Point `Protect` at false only for a
cluster that is meant to be torn down.

### Outputs

`ProviderConfig` (`*eks.IdentityProviderConfig`). The component exports no stack
output of its own: the caller names those.

## `pkg/aws/ackfactory`

The AWS identity of the ACK controllers, as plain functions (not a
component: they register the resources the program they were lifted from
registered, under the same logical names, so adopting them changes no URN).
The cluster, its account, region and partition, the permissions boundary names
and the projects are inputs.

```go
c := ackfactory.Cluster{Name: "c1", AccountID: accountID, Region: region}
o := ackfactory.Options{Provider: provider, ClusterName: cluster.Name, Boundary: "ack-boundary"}

_, err := ackfactory.IAM(ctx, c, o, true)   // c1-ack-iam; true: may assume the project roles
_, err = ackfactory.EKS(ctx, c, o)          // c1-ack-eks
err = ackfactory.Services(ctx, c, ackfactory.ServicesOptions{Options: o, Lookup: lookup})
err = ackfactory.ProjectRoles(ctx, c, ackfactory.ProjectRolesOptions{Boundary: "deploy-boundary"}, projects)
```

| Function | Registers |
| --- | --- |
| `IAM` | A `podidentity` component `ack-iam-<cluster>`: role `<cluster>-ack-iam` (IAM management inside the account, Pod Identity association calls, and with `withProjectAssume` the project roles) and its association for `ack-iam/ack-iam-controller`. |
| `EKS`, `EKSWith` | A `podidentity` component `ack-eks-<cluster>`: role `<cluster>-ack-eks` and its association for `ack-eks/ack-eks-controller`. `EKSWith` takes `EKSOptions` (below). |
| `Services` | One `podidentity` component `ack-svc/<cluster>-ack-<svc>` per service (default `s3`, `kms`, `dynamodb`): managed policy, role, attachment and association for `ack-<svc>/ack-<svc>-controller`. A policy, role or association that is live is adopted (`Lookup`) instead of created. |
| `ProjectRoles` | Per entry a role and its policy `<role>-policy`, resources scoped to the project name, assumed by the controllers. The role is `<cluster>-ack-project-<name>`, or with `Vendor` and `Customer` set `<cluster>-<vendor>-<name>-<customer>[-<part>].ack-project` (see below). |
| `EmployeeRoles` | Per employee sandbox the same pair, `<cluster>-ack-project-<name>` and `-policy`, with the project builder's tightened policy keyed on the role's own tags (see below). |

The roles of the IAM and EKS controllers trust only their own controller's
service account (`ack-iam/ack-iam-controller`, `ack-eks/ack-eks-controller`),
derived from the namespace and service account their association binds, as the
service controllers' roles always did; a Pod Identity association for another
service account of the cluster cannot assume them.

### Inputs

`Cluster`: `Name`, `AccountID`, `Region` required; `Partition` defaults to the
commercial one. `Options`: `Provider`, `ClusterName` and `Boundary` (the NAME of
the permissions boundary of the controller roles, not its ARN) are required.
`ProjectRolesOptions.Boundary` is the project roles' boundary: it should require
the project and cluster tags on `iam:CreateRole` and entrap what the roles
create. Every refusal is reported before anything is registered.

Each of the five controllers' roles can carry its own boundary, sized to what
the controller does as itself: `IAM` and `EKS` take the `Boundary` of the
`Options` of their own call, and `Service.Boundary` (a policy NAME, in
`ServicesOptions.Services`) sets it for a service controller. Empty keeps
`ServicesOptions.Boundary`, so a caller that sets none is unchanged. Changing a
boundary moves the live role to it in place.

### Project roles: the builder's policy

`ProjectRoles` mints the role the controllers assume for a project's namespace.
Its identity policy lets it create a KMS key tagged with its own project
(`kms:CreateKey` and `kms:TagResource` under `aws:RequestTag/project`: a key has
no tag before it exists, so a grant under `aws:ResourceTag/project` alone can
never allow the first one) and denies re-tagging a key that carries another
project's tag. `ProjectRolesOptions` tighten the rest; all are off by default,
and each turns a statement of the policy on or off, so enable one, read the
role's CloudTrail for denials, then the next:

| Option | Effect |
| --- | --- |
| `WorkloadBoundary` | A policy NAME: an explicit deny of `iam:CreateRole` and `iam:PutRolePermissionsBoundary` with any other boundary, or none. |
| `ProtectTags` | Denies setting `project` or `cluster` to another value, removing them, re-tagging a role or association that carries another project's tag, and changing the builder's own role. |
| `RestrictKMS` | Replaces `kms:*` on the project's keys with the management actions a project needs, and denies `kms:PutKeyPolicy`, grants, `ScheduleKeyDeletion` and `DisableKey`: a Key CR cannot be deleted through the builder. |
| `DropSSM`, `DropDynamoDB` | Remove those grants. |
| `PodIdentity` | Pod Identity association calls on the cluster and `iam:PassRole` of the project's roles to `pods.eks.amazonaws.com`, for the EKS controller. |
| `Tighten` | `ProtectTags`, `RestrictKMS`, `DropSSM` and `DropDynamoDB`. |

The builder's own boundary is `ProjectRolesOptions.Boundary`; passing another
name moves the live roles to it in place. A key with no `project` tag is not
protected by the key tag deny, so the builder's boundary should name the tag
too.

### Two builder name shapes

A builder's name is, by default, `<cluster>-ack-project-<name>`. Setting
`ProjectRole.Vendor` and `ProjectRole.Customer` (and optionally `Part`) gives it
the second shape `<cluster>-<vendor>-<name>-<customer>[-<part>].ack-project`,
for example `prod-acme-shop-eu.ack-project`. `ProjectRole.BuilderName(c)` returns
the name. Each of `Name`, `Vendor`, `Customer` and `Part` must be one DNS label
(lower-case letters, digits and hyphens, no leading or trailing hyphen), and the
whole name at most 64 characters; `ProjectRoles` refuses anything else before it
registers a resource.

Only the name changes: the role carries the same `project` and `cluster` tags,
boundary, trust and identity policy as the default shape, except that the
`ProtectTags` deny of touching "the role itself" names the dotted role.

A product installed once per customer names its resources after the
installation, not the product, so a builder scoped to `Name` would reach every
customer's installation. `ProjectRole.Installation` scopes a dotted builder to
`<vendor>-<name>-<customer>[-<part>]` instead: the policy's name patterns, the
`project` tag and the default SSM prefix `/business/<installation>`. Its policy
is then the default builder's for a project named after the installation, and
only the role's name differs. It needs `Vendor` and `Customer`; `ProjectRoles`
refuses it on the default shape.

The two shapes can exist for one project at once: list the project twice, once
without the new fields and once with them (or once per customer or part). The
Pulumi names of a role are its role name and `<role name>-policy`, so the
default builder keeps the names, and the URNs, it always had, and a dotted one
cannot collide with it (a default name has no `.`). Two entries with the same
role name are refused.

The controllers' `sts:AssumeRole` and `sts:TagSession` grants (`IAM` with
`withProjectAssume`, `EKSWith` with `ProjectAssume`, and every service
controller's policy) now name both `<cluster>-ack-project-*` and
`<cluster>-*.ack-project`. Each builder's trust, not that pattern, decides which
controllers may assume it.

### IAMRoleSelector on the EKS controller

By default the EKS controller makes every Pod Identity association as its own
role, which may pass every role named after the cluster. With the
IAMRoleSelector feature gate on it acts in each project namespace as that
namespace's project role (`<cluster>-ack-project-<name>`), like the other ACK
controllers, and its own role needs only the associations of the namespaces
that have no selector. Two halves, both opt-in and neither changing a caller
that does nothing:

- The controller's Helm values (the ACK EKS controller chart, deployed by the
  caller): `featureGates: {IAMRoleSelector: true}` and `enableCARM: false`. The
  selectors themselves are the ones `guardrails-projects` renders from the rows'
  `ackRoleARN`.
- The identity: `EKSWith(ctx, c, o, ackfactory.EKSOptions{ProjectAssume: true})`
  adds `sts:AssumeRole` and `sts:TagSession` on `<cluster>-ack-project-*` and
  `<cluster>-*.ack-project` (without it the gate cannot work: the assume is refused). `RoleNames`
  narrows `iam:GetRole`, `iam:PassRole` and `iam:ListAttachedRolePolicies` from
  `<cluster>-*` to role-name patterns (`*-pg-*`, say), the roles the controller
  still binds as itself. On the project side `ProjectRolesOptions.Controllers`
  must include `"eks"` (the project roles trust the controllers by name) and
  `PodIdentity: true` gives the roles the association calls and `iam:PassRole`
  of their own roles.

Enable it in order: the project roles first (trust and `PodIdentity`), then the
controller's role (`ProjectAssume`), then the gate; the gate before the
role makes every association reconcile fail until the role is updated.

### Employee sandboxes

`EmployeeRoles(ctx, c, ackfactory.EmployeeRolesOptions{...}, sandboxes)` mints
a builder for each sandbox project (`EmployeeSandbox.Name`, which must start
with `NamePrefix`, default `emp-`, and be lower-case letters, digits and single
hyphens), for namespaces whose ACK resources are not a product project's. It
mirrors `ProjectRoles` with every tightening on, with one difference: the policy
is keyed on the role's own `project` and `cluster` tags
(`${aws:PrincipalTag/project}`, `${aws:PrincipalTag/cluster}`), not on a name
written into it, so every sandbox of a cluster carries one identical document.
Roles and policies it manages are `<cluster>-<project>.*`, buckets
`<BucketPrefix><cluster>-<project>-*` (bucket-level actions only, no object
access), KMS aliases `alias/<cluster>-<project>-*`. It may create roles only
under `WorkloadBoundary` (the boundary of data-only workload roles) and may not
re-tag, change its own role, set a key policy, create a grant or retire a key;
it has no SSM or DynamoDB access. It carries the Pod Identity statements, so the
EKS controller can be its identity (add `"eks"` to `Controllers`). `Boundary`
(the builder's own) and `WorkloadBoundary` are required and must differ. Every
refusal is reported before anything is registered. The tag-keyed policy relies on
the builder carrying both tags in the session, which the role's own tags
provide; if a session ever lacks them, every create fails closed.

### `Lookup`

`Services` asks the caller what already exists (`PolicyExists`, `RoleExists`,
`AssociationID`), so the package carries no cloud SDK. A failed association
lookup must be an error: read as "none" it would turn an adoption into a
colliding create. A policy's description is immutable in IAM; `Service.Description`
must equal the live one when adopting.

### Aliases

The Pod Identity roles are podidentity components, and the roles and policies of `ProjectRoles` are registered directly under the stack, as they always were. Neither carries an alias.

## Other provider components

### `pkg/talos/schematic`

A Talos Image Factory schematic (`Schematic`: overlay, extra kernel
arguments, META values, official system extensions, bootloader, SecureBoot,
disk image) and its ID, the hex SHA-256 of its canonical YAML, computed
offline exactly as the factory computes it (the factory's own test vectors
are this package's tests). `Parse` refuses an unknown field.

`Installer` names the image a node installs and upgrades to:

| Field | Meaning |
| --- | --- |
| `SchematicID` | The 64-hex schematic ID. Required unless `Image` is set. |
| `Factory` | The factory host. Default `factory.talos.dev`. A mirror of the factory is a registry mirror in the machine config, not this. |
| `Platform` | `metal` (default), or a cloud or hypervisor platform. |
| `SecureBoot` | The `-installer-secureboot` image. |
| `Image` | A whole repository instead (a board the factory cannot build), without a tag. |
| `TagSuffix` | With `Image` only: the tag is `<version>-<TagSuffix>`, for a pipeline that publishes several builds of one Talos version. Not tried on hardware. |

`Reference(talosVersion)` is `<factory>/<platform>-installer/<id>:<version>`
(or `<Image>:<version>[-<TagSuffix>]`). Pin the ID in the cluster's declaration and keep
the schematic beside it; a test that re-derives the ID from the schematic
catches an extension added without a new ID.

### `pkg/talos/machineconfig`

Renders a self-hosted Talos cluster's machine configs offline, with Talos'
own generator and validator (`github.com/siderolabs/talos/pkg/machinery`),
from a declared `Cluster` and its secrets bundle. One Talos minor per
release: `SupportedTalosMinor` (`v1.14`); another is refused.

```go
bundle, _ := machineconfig.NewSecrets("v1.14.2") // once per cluster; keep it like a root key
data, _ := machineconfig.MarshalSecrets(bundle)   // talosctl's secrets.yaml format
out, err := machineconfig.Render(&machineconfig.Cluster{
	Name:              "example",
	Endpoint:          "https://10.0.0.10:6443",
	TalosVersion:      "v1.14.2",
	KubernetesVersion: "1.36.4",
	Installer:         schematic.Installer{SchematicID: id},
	Network:           machineconfig.Network{NodeSubnets: []string{"10.0.0.0/24"}},
	ControlPlane:      machineconfig.ControlPlane{VIP: "10.0.0.10"},
	Nodes: []machineconfig.Node{
		{Hostname: "cp-1", Role: machineconfig.RoleControlPlane, Address: "10.0.0.11", InstallDisk: "/dev/nvme0n1", VIPLink: "eth0"},
	},
}, bundle)
// out.Nodes["cp-1"] -> talosctl apply-config --insecure -n 10.0.0.11 --file -
// out.Talosconfig, out.Contract, out.Warnings
```

| `Cluster` field | Meaning |
| --- | --- |
| `Name`, `Endpoint` | The cluster's name (DNS label) and its API URL, `https://<host>:<port>`. |
| `TalosVersion`, `KubernetesVersion` | `vX.Y.Z` within `SupportedTalosMinor`; `X.Y.Z` that Talos supports (checked with Talos' compatibility table). |
| `Installer` | The installer of every node; a node's `Installer` replaces it. |
| `Network.PodSubnets`, `ServiceSubnets`, `DNSDomain` | Default: Talos' (`10.244.0.0/16`, `10.96.0.0/12`, `cluster.local`). |
| `Network.CNI` | `none` (default: no CNI at all, the caller installs Cilium) or `flannel` (which needs `KubeProxy`). |
| `Network.KubeProxy` | Default false: the control plane renders no kube-proxy (Cilium replaces it). |
| `Network.KubePrismPort` | The node-local API balancer. Default 7445. |
| `Network.NodeSubnets` | The ranges the kubelet's node IP and etcd's advertised address must be in. Set them on any node with a second address (a VPN, an overlay). |
| `ControlPlane.VIP` | A shared layer-2 address (`Layer2VIPConfig`) on every control plane node's `VIPLink`. |
| `ControlPlane.CertSANs`, `AllowScheduling` | Extra API certificate names; no `NoSchedule` taint on the control plane. |
| `ServiceAccountIssuer` | The https issuer tokens are signed as; the JWKS URI is `<issuer>/openid/v1/jwks`; the endpoint stays an accepted issuer. Empty: the endpoint. |
| `TalosAPIAccess` | `Roles` and `Namespaces` whose ServiceAccounts may reach the Talos API (`os:etcd:backup` for a backup job). |
| `DisableDiscovery` | Turn off the cluster discovery service. |
| `EtcdEncryptionKeyName` | The name of the key the API server encrypts Secrets with; the secret stays the bundle's. For a running cluster generated with another name: the API server finds a stored value's key by name. A patch cannot rename it (lists append). Not in `RenderedPatch`. Default: the name Talos generates. Not tried on hardware. |
| `Capabilities` | The contract's capabilities. Default `api-access`, plus `workload-identity` with an issuer. |
| `Patches`, `ControlPlanePatches`, `WorkerPatches` | Strategic-merge machine config patches; with a node's `Patches`, applied in that order after the rendered settings. The later wins. |
| `Nodes` | `Hostname`, `Role` (`controlplane`, `worker`), `Address`, `InstallDisk` (a `/dev` path) or `InstallDiskSelector` (CEL), `Installer`, `VIPLink`, `Labels`, `Taints`, `LocalVolumes`, `Patches`. |

A `LocalVolume` is a Talos user volume mounted at `/var/mnt/<name>`:
`DiskSelector` (CEL, required), `MinSize` and/or `MaxSize` (`100GiB`, `80%`),
`Filesystem` (`xfs` default, `ext4`), `Encryption` (`tpm`, `nodeID`; a static
key is a secret and belongs in a patch). `VolumeType` is `partition` or
`disk`; unset leaves the field out of the document. With `disk` the volume
takes the whole device, and `MinSize` and `MaxSize` are refused (not tried on
hardware).

Any other document Talos knows is added by a patch, cluster-wide, per role or
per node: `VolumeConfig`, `RawVolumeConfig`, `RAIDArrayConfig`,
`LVMVolumeGroupConfig`, `LVMLogicalVolumeConfig`, `ExtensionServiceConfig`,
network documents, and the older `machine:` section.

`Render` generates each node's config, removes the CNI and generated
hostname documents, applies `RenderedPatch` (the Cluster's settings, no
secret: a reviewer reads exactly that) and then the caller's patches, and
validates the result as Talos does on a metal node, strictly. An invalid
result is an error naming the node. It warns about an even number of control
plane nodes. It is deterministic in its inputs, except for the talosconfig's
freshly minted client certificate. `Contract(bundle)` reports provider
`talos`, the endpoint, the bundle's Kubernetes CA and the issuer.

`Validate` refuses, all at once: a name, endpoint or version of the wrong
shape, another Talos minor, a Kubernetes version Talos does not support, a
bad installer, a CIDR with host bits, an unknown CNI, flannel without
kube-proxy, a VIP that is not an IP or a control plane node without a VIP
link, an issuer that is not https or ends in a slash, an unknown Talos API
role, an unknown capability, no control plane node, a repeated hostname or
address, not exactly one install disk, a local volume without a name,
selector or size (a `disk` volume: with a size), or with an unknown volume
type, filesystem or encryption, and a malformed etcd encryption key name.

### `pkg/talos/oidc`

`Generate(issuer, keys...)` builds the ServiceAccount issuer's discovery
document and key set offline, as kube-apiserver serves them: `kid` is the
unpadded base64url SHA-256 of the key's PKIX DER (`KeyID`), RSA keys are
`RS256`, ECDSA P-256/384/521 `ES256/384/512`, the JWKS URI is
`<issuer>/openid/v1/jwks`. Several keys (a rotation) are published together;
a repeated key, a non-https issuer or one ending in a slash is refused.
`PublicKeysFromPEM` reads the public half of every key in PEM data (the
secrets bundle's ServiceAccount key, PKCS#1, PKCS#8, SEC 1 or a public key).

### `pkg/aws/oidcissuer`

`truvity:k8s/aws:OidcIssuer` publishes the documents and, optionally,
registers the issuer with IAM.

| Field | Meaning |
| --- | --- |
| `ObjectProvider` | The AWS provider the objects go through: S3, or an S3-compatible store set as the provider's S3 endpoint. Required. |
| `Bucket` | The bucket. Required. It must serve the objects publicly at the issuer URL. |
| `KeyPrefix` | `*string`. Nil: the issuer URL's path. |
| `ACL`, `CacheControl` | A canned ACL (none by default); Cache-Control, default `max-age=300`. |
| `Issuer`, `Documents` | The issuer and `oidc.Generate`'s output; the discovery document's issuer must be `Issuer`. Required. |
| `IAMProvider` | An AWS provider to register an IAM OpenID Connect provider through. Nil: none. |
| `Audiences`, `Tags` | The IAM provider's client IDs (default `sts.amazonaws.com`) and tags. |
| `Names` | Naming hook. Default `<c>-discovery`, `<c>-jwks`, `<c>-iam-provider`. |

Outputs: `DiscoveryKey`, `JWKSKey`, `ProviderARN` (empty without
`IAMProvider`). `TrustPolicy(providerARN, issuer, audience, "<ns>/<sa>"...)`
is a role trust policy for those ServiceAccounts (`StringLike` when a name
has a `*`).

## `charts/cilium-config`

The cluster network Cilium provides beyond the CNI, as data. Install a
pinned version from `oci://ghcr.io/truvity/charts/cilium-config` after Cilium
itself (the upstream chart) and its CRDs (`charts/cilium-crds`, the same
Cilium version).

| Value | Default | Meaning |
| --- | --- | --- |
| `loadBalancerIPPools.<name>` | none | One `CiliumLoadBalancerIPPool` (`cilium.io/v2`): `blocks` (each a `cidr`, or a `start` and `stop`; at least one), `serviceSelector`, `allowFirstLastIPs`, `disabled`, `syncWave`, `protect`, `annotations`. |
| `l2Announcements.enabled` | `true` | Render the L2 announcement policies. |
| `l2Announcements.policies.<name>` | `default` (every node, every interface, LoadBalancer addresses) | One `CiliumL2AnnouncementPolicy` (`cilium.io/v2alpha1`): `interfaces` (regexes), `nodeSelector`, `serviceSelector`, `loadBalancerIPs`, `externalIPs` (at least one true). |
| `bgp.enabled` | `false` | Render the BGP objects; refused with no `clusterConfigs`, and objects listed while off are refused. |
| `bgp.clusterConfigs.<name>.spec` | none | A `CiliumBGPClusterConfig` spec, verbatim (`bgpInstances` with `localASN`, peers); every `peerConfigRef` must name a `peerConfigs` entry. |
| `bgp.peerConfigs.<name>.spec` | none | A `CiliumBGPPeerConfig` spec, verbatim. |
| `bgp.advertisements.<name>` | none | `labels` (what peer configs select) and a `CiliumBGPAdvertisement` spec. |
| `protect`, `helmKeep` | `false` | Deletion protection on every object; an entry's `protect` overrides it. |

Name the L2 interfaces whenever a node has a VPN or overlay link: the
default policy answers ARP on every interface. Pools must not overlap and
must stay out of every DHCP scope.

### `pkg/talos/cilium`

`Values(Options)` returns the upstream Cilium chart's values for a Talos
node: the API through KubePrism (`localhost:7445`), kube-proxy replacement,
Kubernetes IPAM, no cgroup automount, the agent's capabilities without
`SYS_MODULE`, BPF masquerading, L2 announcements with their API rate limit
(unless `DisableL2Announcements`, which needs `BGP`), and as options BGP,
native routing (`NativeRoutingCIDR`), `Devices`, Hubble, operator replicas,
policy audit mode and top-level `Overrides`. Install it before the nodes go
Ready:

```sh
helm install cilium-crds oci://ghcr.io/truvity/charts/cilium-crds --version 1.20.6
helm install cilium cilium/cilium --version 1.20.6 -n kube-system -f values.yaml \
  --set operator.skipCRDCreation=true
helm install cilium-config oci://ghcr.io/truvity/charts/cilium-config --version <tag> -f network.yaml
```
## `charts/cluster-baseline`

Pod Security Admission labels, per namespace, as data. Install a pinned
version from `oci://ghcr.io/truvity/charts/cluster-baseline`, for example
`--version 0.8.0`; see [adoption](adoption.md#cluster-baseline-warn-first).

The chart renders one `Namespace` per entry of `podSecurity.namespaces` with
only `metadata.name`, labels and annotations. Apply it server-side
(`ServerSideApply=true` in Argo CD, `kubectl apply --server-side
--field-manager=cluster-baseline`, or Helm 4's `--server-side`): the object
then owns the PSA labels and nothing else, and the namespace's real owner
keeps the rest. A name that does not exist yet is created, empty.

| Value | Default | Meaning |
| --- | --- | --- |
| `podSecurity.level` | `restricted` | The level every mode that is on uses. `privileged`, `baseline` or `restricted`. |
| `podSecurity.version` | `""` | Pin of the Pod Security Standards version for every mode: `latest` or `v1.<minor>`. Empty renders no version label, which the API server reads as latest. |
| `podSecurity.modes.<kind>.enabled` | `warn`: true, `audit`: true, `enforce`: false | One switch per label kind. Off renders no label of that kind. |
| `podSecurity.modes.<kind>.level` / `.version` | `""` | Replace the two values above for this one kind; empty inherits. |
| `podSecurity.namespaces.<name>` | `{}` | The namespaces to label. An empty entry takes the defaults. The name is a DNS label. |
| `podSecurity.namespaces.<name>.level` | unset | Replaces the level for every mode that is on in this namespace. A level other than `podSecurity.level` requires `reason` (the schema refuses it without one). |
| `podSecurity.namespaces.<name>.version` | unset | Replaces the version pin for this namespace. |
| `podSecurity.namespaces.<name>.modes.<kind>.level` / `.version` | unset | Overrides one kind and renders its label even when the kind is off cluster-wide. This is the enforce canary. A level that differs from the default requires `reason`. |
| `podSecurity.namespaces.<name>.reason` | unset | Why this namespace departs from the defaults. Required by the render for any override of the level or any kind that is off; rendered into `reasonAnnotation`. |
| `protect` | `true` | Annotate each Namespace so that Helm keeps it and Argo CD neither prunes nor deletes it. |
| `reasonAnnotation` | `cluster-baseline/psa-reason` | The annotation key that carries the reason. |

Resolution, per namespace and per kind: the namespace's `modes.<kind>.level`
if set, else (when the kind is on) the namespace `level`, else the kind's
`level`, else `podSecurity.level`. The version resolves the same way through
`modes.<kind>.version`, namespace `version`, kind `version` and
`podSecurity.version`. No level resolves to no label.


### The guard

`guard.enabled` (default `false`) renders a `ValidatingAdmissionPolicy` and
its binding (Kubernetes 1.30+). It warns, and writes an audit annotation, when
a `Namespace` is created without a `pod-security.kubernetes.io/<kind>` label,
or updated so that it drops the labels it had. An update that leaves a
never-labelled namespace as it was is not nagged. It only validates, so it
cannot fight a namespace's owner, and the namespaces this chart labels satisfy
it. The policy and binding are never marked for protection: removing them only
stops warnings (with `Deny` in `validationActions` that would loosen a gate,
which is a reviewed values change like any other).

| Value | Default | Meaning |
| --- | --- | --- |
| `guard.enabled` | `false` | Render the policy and its binding. |
| `guard.name` | `cluster-baseline-pod-security-labels` | Name of both objects. |
| `guard.validationActions` | `[Warn, Audit]` | Any of `Warn`, `Audit`, `Deny`. Add `Deny` only after the warnings have been quiet: it refuses every tool that creates a namespace without the labels. |
| `guard.failurePolicy` | `Ignore` | `Ignore` or `Fail`. `Ignore` means a broken policy never blocks a namespace. |
| `guard.satisfiedBy` | `[warn, audit, enforce]` | Label kinds, any one of which satisfies the guard. |
| `guard.excludeNamespaces` | `kube-system`, `kube-public`, `kube-node-lease`, `default` | Never checked. Replaces the list: extend it with namespaces whose owner you do not control. |
| `guard.excludeNamePrefixes` | `[]` | Namespaces whose name starts with one of these are never checked. |
| `guard.namespaceSelector` | `{}` | A label selector over the namespace's own labels. Empty matches all. |

### The per-namespace guardrails kit

Beside Pod Security and the default-deny policy, the chart renders the rest of
what a namespace's guardrails are, all opt-in, all per namespace by name:

| Key | What it renders |
|---|---|
| `podSecurity.namespaces.<ns>.labels` | More labels on the Namespace object (the chart refuses `pod-security.kubernetes.io/*` here: those come from level and modes). |
| `networkPolicy.namespaces.<ns>.intraNamespace` | In the default-deny policy, a rule letting the namespace's own pods through, each denied direction. |
| `networkPolicy.namespaces.<ns>.ingress`, `.egress` | Allow rules in the same policy: NetworkPolicy rules verbatim (`from`/`to`, `ports`) with a required `description`, rendered as a comment. Only for a direction the entry denies. |
| `rbac.namespaces.<ns>.roles.<name>.rules` | A namespaced Role. |
| `rbac.namespaces.<ns>.roleBindings.<name>` | A RoleBinding to a ClusterRole (`clusterRole`) or a Role of the namespace (`role`), with `subjects` (`User`, `Group`, `ServiceAccount`; a ServiceAccount defaults to the namespace). |
| `rbac.clusterRoles.<name>` | A ClusterRole, `rules` and optional `aggregateTo` (`admin`, `edit`, `view`). |
| `rbac.protect` | `false`: removing a binding only takes a right away. |
| `ackRoleSelectors.namespaces.<ns>.roleARN` | A cluster-scoped ACK `IAMRoleSelector` named `<ackRoleSelectors.namePrefix><ns>`, binding the role to the namespace by name: the ACK controllers reconcile the namespace's AWS resources with that role. |
| `ackRoleSelectors.protect` | `true`: removing a selector widens what those resources run as. |

### The label guard

`labelGuard.enabled` (default `false`) renders a `ValidatingAdmissionPolicy`
and its binding that let only named principals set, change or remove the
namespace labels the platform owns. Engines that select namespaces by label
(Pod Security Admission, trust bundles, route grants, scrape selectors) read
those labels, so whoever writes them widens what a namespace gets.

A request from an allowed principal is not looked at. Any other `CREATE` may
carry no protected label, and any other `UPDATE` must leave every protected
label exactly as it was (same keys, same values). The message names the labels
the request set, changed or removed. It only validates; it never mutates.

| Key | Default | Meaning |
|---|---|---|
| `labelGuard.enabled` | `false` | Render the policy and its binding. Needs at least one allowed principal and one protected prefix or domain. |
| `labelGuard.name` | `cluster-baseline-namespace-labels` | Name of both objects. |
| `labelGuard.validationActions` | `[Warn, Audit]` | Any of `Warn`, `Audit`, `Deny`. Add `Deny` once the audit log shows only the expected principals. |
| `labelGuard.failurePolicy` | `Ignore` | `Ignore` or `Fail`. Use `Fail` together with `Deny`. |
| `labelGuard.protectedPrefixes` | `[pod-security.kubernetes.io/]` | Label keys starting with one of these are protected. Each ends in `/`. |
| `labelGuard.protectedDomains` | `[]` | Label keys whose prefix is one of these DNS domains or a subdomain of one: `example.com` protects `example.com/x` and `team.example.com/x`, not `notexample.com/x`. |
| `labelGuard.allowedUsers` | `[]` | Exact user names the guard does not look at. |
| `labelGuard.allowedUserPrefixes` | `[]` | User name prefixes, for principals whose session part varies (an assumed IAM role: its `assumed-role/<role>/` ARN prefix). |
| `labelGuard.allowedGroups` | `[]` | Groups the guard does not look at. |

### The create guard

`createGuard.enabled` (default `false`) renders a `ValidatingAdmissionPolicy`
and its binding that let only named principals create a namespace. A namespace
made outside the platform's own render (by hand, by another tool) gets none of
what the platform renders for its namespaces: no Pod Security labels, no
baseline NetworkPolicy, no quota. Refusing the create closes that gap at the
door. Pair it with an alert on namespaces that lack their baseline, for the
ones that already exist.

A request from an allowed principal is not looked at, nor is a name in
`excludeNamespaces` or one starting with an `excludeNamePrefixes` entry. Any
other `CREATE` fails; the message names the namespace and the user. Updates
and deletes are not looked at. Roll it out like the label guard: `Warn` and
`Audit` first, `Deny` once the audit log shows only the expected principals.

| Key | Default | Meaning |
|---|---|---|
| `createGuard.enabled` | `false` | Render the policy and its binding. Needs at least one allowed principal. |
| `createGuard.name` | `cluster-baseline-namespace-create` | Name of both objects. |
| `createGuard.validationActions` | `[Warn, Audit]` | Any of `Warn`, `Audit`, `Deny`. |
| `createGuard.failurePolicy` | `Ignore` | `Ignore` or `Fail`. Use `Fail` together with `Deny`. |
| `createGuard.excludeNamespaces` | the four control-plane namespaces | Names the guard never looks at: `kube-system`, `kube-public`, `kube-node-lease` and `default`, which the control plane creates and re-creates itself. |
| `createGuard.excludeNamePrefixes` | `[]` | Names starting with one of these are skipped too. |
| `createGuard.allowedUsers` | `[]` | Exact user names that may create a namespace. |
| `createGuard.allowedUserPrefixes` | `[]` | User name prefixes, for principals whose session part varies (an assumed IAM role: its `assumed-role/<role>/` ARN prefix). |
| `createGuard.allowedGroups` | `[]` | Groups that may create a namespace. |

### Opt-in extras

Each renders nothing until a namespace is listed under it, and none of them
creates the namespace: it must exist. They are independent of each other and
of `podSecurity.namespaces`.

**`networkPolicy`: default deny.** Per namespace, `deny` is a non-empty list of
`ingress` and/or `egress`; the policy selects every pod. When egress is denied
the render demands a `dnsEgress` decision (and refuses one on an ingress-only
entry): `true` allows port 53, UDP and TCP, to the DNS pods named by
`networkPolicy.dns` (`namespace`, `podLabelKey`, `podLabelValue`, default
`kube-system` and `k8s-app=kube-dns`) and nothing else; `false` is a
deliberate total egress deny. The object name is `networkPolicy.name`
(`cluster-baseline-default-deny`), or the entry's own `name`. **Do not list a
namespace that already has a default-deny policy from another owner.**
NetworkPolicy is additive, so a second deny changes nothing today, but it
keeps denying after the owner narrows theirs, and a same-named policy is an
apply conflict. Leave such a namespace to its owner. A node-local DNS cache
listening on a link-local address is not covered by the DNS allow.
`networkPolicy.protect` (default `true`): a deny policy carries
`argocd.argoproj.io/sync-options: Prune=false,Delete=false` and
`helm.sh/resource-policy: keep`, because an accidental prune silently opens a
namespace. To hand a namespace to its real owner, set `protect: false` on its
entry (or on the kind), let that apply, then remove it from the list. A
namespace entry may carry its own `protect` to override the kind.

**`resourceQuota`: values only.** Per namespace, `hard` is a non-empty map of
resource name to quantity (a string such as `"20"` or `64Gi`, or a whole
number), and the entry must carry a `reason` or an `owner`, written to
`resourceQuota.reasonAnnotation` / `ownerAnnotation` (`cluster-baseline/quota-reason`,
`cluster-baseline/quota-owner`). The chart supplies no number. Name:
`resourceQuota.name` (`cluster-baseline`) or the entry's `name`.
`resourceQuota.protect` (default `false`): removing a quota only relaxes a
limit, so it is prunable. An entry may carry its own `protect`.

**`limitRange`: container defaults.** Per namespace, `container` is a
non-empty object of `default` (the limit), `defaultRequest`, `min` and `max`,
each a map of resource to quantity. Like a quota, the entry must carry a
`reason` or an `owner` (the schema and the render refuse one with neither),
written to `limitRange.reasonAnnotation` / `ownerAnnotation`
(`cluster-baseline/limit-range-reason`, `cluster-baseline/limit-range-owner`).
No defaults are shipped: a default memory
limit can OOM-kill a workload nobody sized. `limitRange.protect` (default
`false`): removal stops adding defaults to new pods only. Protect it where a
quota in the same namespace requires requests, so that removing it cannot
leave new pods unschedulable. An entry may carry its own `protect`.

| Value | Default |
| --- | --- |
| `networkPolicy.name` / `.protect` / `.dns.*` / `.namespaces.<ns>.{name,deny,dnsEgress,protect}` | see above |
| `resourceQuota.name` / `.protect` / `.reasonAnnotation` / `.ownerAnnotation` / `.namespaces.<ns>.{name,hard,reason,owner,protect}` | see above |
| `limitRange.name` / `.protect` / `.reasonAnnotation` / `.ownerAnnotation` / `.namespaces.<ns>.{name,container,reason,owner,protect}` | see above |

### What is deliberately not here

- A cluster-wide Pod Security floor: no namespace is held to `baseline` by
  default or by switch-flip. Namespaces move to `restricted` one at a time.
- Fixing workloads so that they meet `restricted` rather than exempting them
  is the policy, and is each workload's change, not this chart's.

## `charts/cluster-foundation`

The objects a cluster needs before any workload, as data: Namespaces with
their Pod Security labels and deletion protection, ClusterRoleBindings,
StorageClasses, PriorityClasses and, on EKS Auto Mode, the NetworkPolicy controller switch.
Install a pinned version from `oci://ghcr.io/truvity/charts/cluster-foundation`.

It differs from `cluster-baseline` on purpose. `cluster-baseline` renders
labels-only Namespaces for a namespace some other tool owns; this chart is for
the tool that *is* the owner and renders the whole object (name, labels,
annotations), so it must not be applied by two Applications at once (they
would take turns dropping each other's labels).

Nothing is defaulted to an estate. Every list is empty, and `podSecurity.level`,
`podSecurity.version` and `podSecurity.modes` are required as soon as a
namespace is listed.

| Value | Default | Meaning |
| --- | --- | --- |
| `podSecurity.level` | required | The level a namespace gets: `privileged`, `baseline`, `restricted`. |
| `podSecurity.version` | required | `latest` or a Kubernetes minor (`v1.34`), on every mode. Pin it. |
| `podSecurity.modes` | required | Any of `warn`, `audit`, `enforce`; each renders `<mode>` and `<mode>-version`. |
| `podSecurity.unenforced` | `false` | Without `enforce` in `modes` the render fails unless this says so. |
| `podSecurity.reasonAnnotation` | `cluster-baseline/psa-reason` | Where an exemption's reason is recorded. |
| `protect` | `true` | Every object carries `argocd.argoproj.io/sync-options: Prune=false,Delete=false`. |
| `helmKeep` | `false` | Also `helm.sh/resource-policy: keep` on protected objects. |
| `namespaces.<name>` | `{}` | `level` (needs a `reason`), `reason`, `syncWave`, `protect`, literal `labels` and `annotations`. |
| `clusterRoleBindings.<name>` | none | `clusterRole`, `subjects` (`Group`, `User`, `ServiceAccount` with a `namespace`), `syncWave`, `protect`. |
| `storageClasses.<name>` | none | `provisioner`, `isDefault`, `reclaimPolicy`, `volumeBindingMode`, `allowVolumeExpansion`, `parameters`, `syncWave`, `protect`. |
| `priorityClasses.<name>` | none | `value` (at most 1000000000), `description` (required), `globalDefault` (at most one), `preemptionPolicy`, `syncWave`, `protect`, `annotations`. A `system-` name is refused: Kubernetes reserves it. |
| `eksAuto.networkPolicyController` | off | `enabled`, `syncWave`, `protect`: renders ConfigMap `amazon-vpc-cni` in `kube-system`. |

A literal label or annotation may not set a key the chart computes (the
`pod-security.kubernetes.io/*` labels, sync-wave, sync-options and the reason
annotation); the render refuses it.

### Why the NetworkPolicy switch is here

EKS Auto Mode ships the NetworkPolicy machinery, but the controller is off
until the ConfigMap exists: without it every NetworkPolicy in the cluster is
silently ignored. Enabling it changes nothing until a policy selects a pod.
Deleting it turns every policy off, which is why it is protected like a Namespace.

## `charts/cluster-pki`

A cluster's internal CA as cert-manager objects. Install a pinned version
from `oci://ghcr.io/truvity/charts/cluster-pki` into cert-manager's cluster
resource namespace, after cert-manager.

| Value | Default | Meaning |
| --- | --- | --- |
| `issuer.name` | `internal-ca` | The CA ClusterIssuer workloads use. |
| `root.mode` | `self-signed` | `self-signed`: a bootstrap `<issuer>-selfsigned` ClusterIssuer and a root CA Certificate. `existing-secret`: the root was minted offline, `root.existingSecret` holds it, nothing is minted for it. |
| `root.commonName`, `organization`, `secretName` | `Cluster Internal Root CA`, none, `internal-root-ca` | The root's subject and Secret. |
| `root.duration`, `renewBefore` | `87600h`, `8760h` | Ten years, renewed a year ahead. |
| `root.privateKey` | ECDSA 384 | `ECDSA` (256, 384, 521), `RSA` (3072 or more) or `Ed25519`; `rotationPolicy: Never`, so a renewal keeps the key and every issued certificate keeps chaining. |
| `root.nameConstraints` | none | cert-manager's name constraints (its `NameConstraints` feature gate). |
| `intermediate.*` | off | The same settings for an intermediate signed by `<issuer>-root`; when on, `issuer.name` signs with the intermediate. |
| `protect`, `helmKeep`, `syncWave` | `true`, `false`, none | Deletion protection and an Argo CD wave on every object. |

Refused: a self-signed root without a common name or with an existing
Secret, an existing-secret root without one, an ECDSA size that is not a
curve, RSA under 3072, an enabled intermediate without a name or sharing
the root's Secret, a duration that is not a Go duration.

## `charts/cluster-network-policies`

A cluster's own NetworkPolicies, as data: the policies that contain its platform
workloads. Install a pinned version from
`oci://ghcr.io/truvity/charts/cluster-network-policies`.

The chart is the mechanism, not the policy. It renders one `NetworkPolicy` per
entry and refuses an entry that does not say why it exists; what a policy
admits (the namespaces, ports and address ranges) is the caller's, so the rules
are rendered verbatim. Apply it from the tool that owns the cluster's platform
namespaces, alongside `cluster-foundation`: it renders the policies, never a
namespace.

| Value | Default | Meaning |
| --- | --- | --- |
| `policies[]` | none | One policy per entry (below). |
| `protect` | `false` | Every policy carries `argocd.argoproj.io/sync-options: Prune=false,Delete=false`. Off by default: a NetworkPolicy is cheap to put back and a stale one is the hazard. |
| `helmKeep` | `false` | Also `helm.sh/resource-policy: keep` on protected policies. |
| `presets.metricsServer` | off | metrics-server's egress (below), rendered after `policies[]` as one more entry. |
| `presets.cloudflared`, `presets.tailscaled` | off | An open-egress tunnel connector, and a tailnet router per namespace (below), rendered after `policies[]` too. |

An entry: `name`, `namespace`, `reason` (at least ten characters, not rendered),
`podSelector` (a label selector; `{}` selects every pod of the namespace) and
`policyTypes` are required; `ingress` and `egress` (rules, verbatim), `syncWave`,
`protect` (overrides the chart's) and literal `annotations` are optional.

What the render refuses: an unknown key, a missing reason, an entry listed twice,
`ingress` or `egress` rules for a direction `policyTypes` does not list
(Kubernetes would silently ignore them) and a literal annotation that sets a key
the chart computes.

### Presets

`presets.metricsServer` (`enabled: true`) renders `metrics-server/metrics-server`
for pods labelled `app.kubernetes.io/name: metrics-server`: egress only, to
`nodeCIDRs` and `serviceCIDR` on TCP 10250 (the kubelets) and 443 (the API
server), and to `dnsPeers` (further peers that answer DNS, verbatim), the
service range and the node ranges on 53 UDP and TCP. Ingress is not selected, so
the API server's calls into it stay open. `nodeCIDRs` and `serviceCIDR` are
required; `name`, `namespace`, `podSelector`, `reason`, `syncWave` and
`protect` override the defaults. The preset is an entry like any other: listing
the same namespace and name in `policies[]` too is refused.

`presets.cloudflared` (`enabled: true`) renders `cloudflare-system/cloudflared`
for pods labelled `app.kubernetes.io/name: cloudflared`: egress open (the
connector dials Cloudflare's edge and the origin, which have no fixed address),
ingress not selected. `presets.tailscaled` (`enabled: true`) renders one
`tailscaled` policy in each of `namespaces` (required, at least one) for pods
labelled `app.kubernetes.io/name: tailscaled`: ingress only from `tailnetCIDR`
(default `100.64.0.0/10`, the range every tailnet shares), egress open. For both,
`name`, `namespace` (cloudflared), `podSelector`, `reason`, `syncWave` and
`protect` override the defaults, and the policies are held to the same rules as
the listed ones.

### The first policy denies

The first policy that selects a pod denies everything it does not allow, in each
direction it lists: a type listed with no rules for it is a deny. Adding the
first policy to a namespace that had none turns that namespace's selected pods
default-deny. Check what a namespace already has before adding to it. This
chart cannot see the cluster, so the `reason` is where the decision is recorded.

## `charts/eks-auto-node-pools`

Karpenter NodePools, and the NodeClasses they need, for EKS Auto Mode. Install
a pinned version from `oci://ghcr.io/truvity/charts/eks-auto-node-pools`. A
NodePool change rolls nodes (a changed class or requirement drifts every node
of the pool, one at a time); deleting a NodePool drains every node it owns.
Both are why the objects are protected by default and why Argo CD should sync
them with pruning off.

| Value | Default | Meaning |
| --- | --- | --- |
| `clusterName` | required with a class | The EKS cluster name; the security group is selected by `aws:eks:cluster-name`. |
| `subnetSelectorTags` | required with a class | Tags that select the node subnets. |
| `podSubnetSelectorTags` | required with `podSubnets` | Tags that select the pod subnets. |
| `poolDefaults` | `336h`, `24h0m0s`, `WhenEmptyOrUnderutilized`, `5m` | `expireAfter`, `terminationGracePeriod`, `consolidationPolicy`, `consolidateAfter`; a pool may override the first three. |
| `classDefaults` | `DefaultAllow`, `Disabled`, `Random` | `networkPolicy`, `networkPolicyEventLogs`, `snatPolicy`. |
| `protect` | `true` | `argocd.argoproj.io/sync-options: Prune=false,Delete=false` on every object. |
| `nodePools[]` | none | `name`, `archs`, `capacityTypes`, `categories` required; `weight`, `taints`, `cpuLimit`, `maxInstanceCpu`, `instanceTypes`, `consolidateAfter`, `zones`, `fastEmptyReclaim`, `disruptionNodes`, `budgets`, `nodeClassName` or `nodeClass`. |
| `nodeClasses[]` | none | `name`, `role`, `ephemeralStorage` required; `podSubnets`. Shared by pools through `nodeClassName`. |

A pool with neither `nodeClass` nor `nodeClassName` uses Auto Mode's built-in
`default` class, which this chart never renders. Each pool has one disruption
budget of one node (`disruptionNodes` sets another count or percentage), so
consolidation cannot move more than one node at a time;
`fastEmptyReclaim` adds a budget that lets every empty node go at once.

`budgets` adds more, after the default one: each has `nodes` (a count or a
percentage, as a string) and optionally `reasons` (`Underutilized`, `Empty`,
`Drifted`) and a `schedule` (cron, UTC) with a `duration` (hours and minutes).
Karpenter applies the smallest budget active at a moment, so an extra budget
only tightens. A maintenance window, the hours when drift and consolidation may
replace a pool's nodes, is the complement: zero-node budgets for `Drifted` and
`Underutilized` on the stretches between windows. `pkg/cluster`
(`NodePoolSpec.MaintenanceWindow`: `Days`, `Start` as `HH:MM` UTC, `Duration`)
derives those budgets, so a caller states the window, not its complement.
Expiry (`expireAfter`), spot interruption and node repair are forceful and
ignore every budget. A node is replaced at the weekday and clock time it was
born, so a node created inside the window also expires inside it.


## `charts/local-volumes`

Local PersistentVolumes as data, for workloads that replicate their own data.
Install a pinned version from `oci://ghcr.io/truvity/charts/local-volumes`.

| Value | Default | Meaning |
| --- | --- | --- |
| `storageClasses.<name>` | none | A `kubernetes.io/no-provisioner` class, `WaitForFirstConsumer`: `isDefault`, `reclaimPolicy` (`Retain` by default), `allowVolumeExpansion`, `syncWave`, `protect`, `annotations`. |
| `volumes.<name>` | none | One PersistentVolume: `storageClass`, `node` (`kubernetes.io/hostname`), `path` (under `pathPrefix`, no trailing slash), `capacity`, optional `claim` (`namespace`, `name`: reserved for that claim), `accessModes` (`ReadWriteOnce` default; never `ReadWriteMany`), `volumeMode`, `reclaimPolicy`, `syncWave`, `protect`, `annotations`. Labelled `local-volumes/node`. |
| `pathPrefix` | `/var/mnt/` | Where the nodes' user volumes are mounted; a path elsewhere is refused. |
| `classMustExist` | `true` | Refuse a volume whose class the chart does not render. |
| `protect` | `true` | Deletion protection on every object (they hold data). |

Refused: a path outside `pathPrefix` or climbing out with `..`, the same
node and path twice, an unknown class, a missing node, path or capacity, a
claim without a namespace, `ReadWriteMany`, `Recycle`, and a literal
annotation the chart computes.
## `charts/talos-etcd-backup`

Scheduled, age-encrypted etcd snapshots of a Talos cluster to an
S3-compatible bucket, with
[siderolabs/talos-backup](https://github.com/siderolabs/talos-backup).
Install a pinned version from `oci://ghcr.io/truvity/charts/talos-etcd-backup`
into a namespace the machine config grants `os:etcd:backup`
(`machineconfig.Cluster.TalosAPIAccess`).

| Value | Default | Meaning |
| --- | --- | --- |
| `image.tag` | required | The talos-backup tag. Its environment contract (`CLUSTER_NAME`, `BUCKET`, `S3_PREFIX`, `AWS_REGION`, `CUSTOM_S3_ENDPOINT`, `USE_PATH_STYLE`, `AGE_X25519_PUBLIC_KEY`, `DISABLE_ENCRYPTION`) is what the chart writes, verified against v0.1.0-beta.2, which turns path-style addressing on with `USE_PATH_STYLE=false`; re-check it on a bump. |
| `clusterName` | required | Part of every snapshot's key. |
| `schedule`, `timeZone` | `17 3 * * *`, none | The CronJob's. Runs never overlap. |
| `s3.bucket`, `s3.region` | required | The bucket and region. |
| `s3.prefix`, `s3.endpoint`, `s3.pathStyle` | `etcd`, AWS, `false` | Key prefix; a non-AWS store's URL and its addressing. |
| `encryption.ageRecipient` | required | The age X25519 recipient (`age1...`). Its private key stays off the cluster. |
| `encryption.disabled`, `disabledReason` | `false` | Plaintext, only with a reason. |
| `credentials.secretName` | none | A Secret with `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`. |
| `credentials.webIdentity.roleArn` | none | A role assumed with a token the pod projects itself (audience `sts.amazonaws.com`): no webhook in the path of the recovery backup. Exactly one of the two credentials. |
| `serviceAccountName`, `talosServiceAccountName` | `talos-etcd-backup`, `talos-etcd-backup-talos` | The pod's ServiceAccount (what a trust policy names) and the `talos.dev` ServiceAccount whose Secret carries the Talos API credentials; they must differ. |
| `podSecurityContext`, `securityContext` | restricted | Non-root, read-only root, no capabilities, RuntimeDefault seccomp. |

Refused: a missing tag, cluster name, bucket or region, no recipient (or
plaintext without a reason, or both), a malformed recipient or endpoint,
zero or two credentials, the same name for both ServiceAccounts.

## `charts/tenancy`

**Deprecated.** Tenancy is becoming guidelines (a contract), thin per-tenant
values and a per-tenant identity ServiceAccount. The chart keeps rendering what
it renders, receives correctness and security fixes only, and is removed in a
release of its own after the window in
[0004](decisions/0004-tenancy-deprecation.md): the contract is published, no
cluster installs the chart, and two releases and 60 days have passed since.
New features are not added here.

The per-tenant plumbing of a shared cluster, as data. Install a pinned version
from `oci://ghcr.io/truvity/charts/tenancy`.

A tenant is a namespace. This chart renders what each one needs around it and,
when the tenant's profile (or the tenant) carries a `namespace` map, the
Namespace itself, with its Pod Security labels and deletion protection. A
namespace someone else renders is a tenant with `namespace: false`, or a
profile with no `namespace`: never render one Namespace from two Applications,
they take turns dropping each other's labels. `cluster-foundation` keeps the
cluster's own (system) namespaces.

What it renders, per tenant, in the tenant's own namespace unless noted:

| Feature | Objects |
| --- | --- |
| `namespace` | The `Namespace` (cluster-scoped), with its Pod Security labels and protection; only where asked for (below). |
| `networkPolicy` | One `NetworkPolicy` that selects every pod and lists both policy types: default-deny both ways, plus the ordered `networkPolicy.ingress` and `.egress` rules that apply to the tenant's profile. |
| `quota` | A `ResourceQuota` and a `LimitRange`, from the profile. |
| `rbac` | Namespaced `Role`s and `RoleBinding`s (to a `ClusterRole` or to one of the tenant's own `Role`s), from the tenant. |
| `nats` | The NACK `ServiceAccount`, its long-lived token `Secret` and the `Account` (`jetstream.nats.io`), named after the namespace. |
| `podIdentities` | A `ServiceAccount` and an ACK `PodIdentityAssociation` named `<namespace>-<name>`, created in a namespace of its own so a tenant that can edit its namespace cannot delete its credentials. |

And cluster-wide: `clusterRoles`, optionally aggregated into `admin`, `edit` or
`view`, for the rights a built-in role does not carry (the CRDs of operators).

Nothing is defaulted to an estate. Every map is empty, so nothing renders until
a tenant is listed, and a tenant naming a profile that does not exist is
refused.

| Value | Default | Meaning |
| --- | --- | --- |
| `profiles.<p>` | none | What tenants of one tier share: `labels` (per feature, `default` for the rest), `networkPolicy` (bool), `quota` (`name`, `hard`), `limitRange` (`name`, `limits`), `namespace` (below), `protect` (per feature). |
| `tenants.<namespace>` | none | `profile` (required), `labels` (merged over the profile's), `namespace` (`false`, or a map merged over the profile's), `nats` (bool), `podIdentities` (names), `roles`, `roleBindings`. |
| `networkPolicy` | no name | `name`, `intraNamespace` (default `true`: the first rule both ways), `ingress[]` (`from`, `ports`), `egress[]` (`to`, `ports`). A rule may carry `profiles: [..]` to apply to those tiers only and `description`, neither of which is rendered. Peers are `podSelector`, `namespaceSelector` and `ipBlock`. |
| `clusterRoles.<name>` | none | `rules` (required), `aggregateTo` (`admin`, `edit`, `view`), `labels`, `syncWave`, `protect`. |
| `nats` | none | `servers` (required with a NATS tenant), `serviceAccount` (`nack`), `tokenSecret` (`nack-nats-token`), `tokenKey` (`token`). |
| `podIdentities` | none | `clusterName` and `associations.<name>`: `roleARN`, `associationNamespace` (both required). |
| `protect` | `true` | See below. |
| `helmKeep` | `false` | Also `helm.sh/resource-policy: keep` on protected objects. |
| `syncWaves` | all `null` | `argocd.argoproj.io/sync-wave` per feature: `clusterRoles`, `networkPolicy`, `quota`, `rbac`, `nats`, `podIdentities`, `namespaces`. |
| `podSecurity` | none | `level`, `version` and `modes` of the Namespaces, required once one is rendered; `unenforced` (default modes without `enforce` on purpose); `reasonAnnotation` (the annotation key that carries a `reason`; required when one is used). |

### Protection

`protect` says what Argo CD may do to an object that leaves a render: `true`
renders `argocd.argoproj.io/sync-options: Prune=false,Delete=false`,
`"prune-only"` renders `Prune=false`, `false` renders nothing. The chart's
value is the default; a profile overrides it per feature
(`profiles.<p>.protect.networkPolicy`), and a role, a binding or a ClusterRole
per entry. A tenant that leaves a list is rarely a decision to delete what
sits in its namespace, so removal is meant to be a manual act.

### Namespaces

A `namespace` map on a profile asks for one Namespace per tenant of the profile
(`{}` is enough); one on a tenant is merged over the profile's, and
`namespace: false` on a tenant opts out. Keys, all optional: `level` and
`reason`, `modes`, `unenforced`, `syncWave`, `protect`, `annotations`. The
Namespace carries `pod-security.kubernetes.io/<mode>` and `<mode>-version` for
every mode of the entry's `modes`, else `podSecurity.modes`, at the entry's
`level`, else `podSecurity.level`, and `podSecurity.version`; the labels of the
`namespace` feature (a label under `pod-security.kubernetes.io/` is refused);
the reason as an annotation; `argocd.argoproj.io/sync-options` per `protect`
(the `namespace` feature: a profile may turn it off for tiers whose namespaces
stay deletable on purpose).

Refused rather than guessed: a level other than the default without a `reason`;
no modes anywhere; `modes` outside warn, audit and enforce, repeated, or empty;
a list of modes without `enforce` unless `unenforced: true` (on the entry or
profile, or `podSecurity.unenforced`) says the warn-first rollout is on
purpose.

### Labels

A profile's `labels` are keyed by feature. For an object of a tenant, each of
the profile and the tenant contributes its map for that feature, or its
`default` map when it has none for it, and the tenant's is merged over the
profile's. A `role` or `roleBinding` that sets `labels` uses exactly those.

### NATS

The Account lives with the tenant because it is per-tenant plumbing with the
tenant's lifecycle: it is created and removed with the namespace, in it, and
needs the namespace's token Secret. The broker side (the accounts the broker
knows, the auth callout that maps a namespace to the account of the same name)
belongs with the broker; the contract between them is that name.

## guardrails-projects

One Application renders the guardrails of every project namespace of a
cluster from a list of rows (`projects`), the shape of an L3 `-projects`
Application: the caller computes the rows (one per namespace) and the chart
renders, per row:

| Object | From | Protected |
|---|---|---|
| Namespace | `name`, `labels`, Pod Security (`podSecurity` defaults, or the row's `level`/`modes` with a required `reason`) | yes, unless the row is `deletable` |
| NetworkPolicy `networkPolicy.name` | default deny both ways, `intraNamespace`, the shared `ingress`/`egress` rules (verbatim, each with `description`; a rule with `kinds` only for rows of those kinds), and one ingress rule per tailnet the row lists in `tailnets` (`networkPolicy.tailnetIngress`); with `ingressOptOut`, a second policy `<name>-optout` (see below) | no |
| ResourceQuota `quotaName`, LimitRange `limitRangeName` | the `quotas` profile the row names in `quota` | no |
| Roles, RoleBindings | the row's `roles` and `roleBindings` (to a `clusterRole` or a `role` of the row) | no |
| IAMRoleSelector `<ackRoleSelectors.namePrefix><name>` | the row's `ackRoleARN`, bound to the namespace by name | yes |
| ValidatingAdmissionPolicy and binding `podIdentityAdmission.name` | the rows' `podIdentityRolePrefixes`, with `podIdentityAdmission.enabled` | no |
| ValidatingAdmissionPolicy and binding `imageAllowList.name`, and a second binding `<name>-enforce` when a row enforces | the rows' `images` (`sets`, `allow`, `exempt`, `enforce`), with `imageAllowList.enabled`, `common` and `sets` | no |
| ServiceAccount, and PodIdentityAssociation `<name>-<identity>` unless the entry is `irsa` | the row's `podIdentities` (names under `podIdentities.associations`: `roleARN`, `associationNamespace`, `mode`); the association lives in its own namespace; an `irsa` entry's ServiceAccount carries the role in an annotation | no |

plus the shared `clusterRoles` (`aggregateTo`: admin, edit, view). Protected
objects carry `argocd.argoproj.io/sync-options: Prune=false,Delete=false`
(and `helm.sh/resource-policy: keep` with `helmKeep`), so the Application can
prune everything else. A row listed twice, a Pod Security label among a
row's `labels`, an unknown quota profile and a rule without a description
are refused.

A row's `ingressOptOut: {key, values}` takes the pods whose label `key` has
one of `values` out of every ingress rule of the baseline (the namespace's own
pods, the shared rules and the tailnets), so that a policy of the namespace's
own is the only ingress allow for them. The baseline then selects the other
pods (`key NotIn values`), and a second policy `<networkPolicy.name>-optout`
selects the opted-out pods (`key In values`) with `ingress: []` and the same
egress rules as the baseline: until the namespace's own policy admits a
caller, nothing reaches them, and their egress is unchanged. Use it for a
workload with an unauthenticated admin port, which the baseline's
namespace-wide rules would otherwise open to every pod of the namespace. A row
without the key renders as before. `values` must not be empty.

`ingressOptOut.closeEgress: true` (default `false`) closes the opted-out pods'
egress as well: `<networkPolicy.name>-optout` then has `egress: []` instead of
the baseline's egress rules, and keeps `Ingress` and `Egress` in `policyTypes`,
so the pods fail closed both ways. They can then send only what a policy of the
namespace's own (shipped with the workload) allows. The baseline policy and the
pods it selects are unchanged. `closeEgress` is a field of `ingressOptOut`, so a
row cannot set it without the opt-out.

`networkPolicy.eksEgress` (`enabled: true`) appends, after the shared `egress`
rules and for every row, the egress a workload of an EKS cluster needs: the API
server (443 to `nodeCIDRs` and `serviceCIDR`), HTTPS to the internet except the
instance metadata service (`169.254.169.254/32`), the EKS Pod Identity Agent
(`169.254.170.23/32`, 80) and DNS (53 UDP and TCP to `dnsPeers`, verbatim, then
the service range and the node ranges). `nodeCIDRs` and `serviceCIDR` are
required when it is on.

`networkPolicy.tailnetIngress` (`enabled: true`, off by default) admits tailnets
per tailnet, after the shared `ingress` rules. A tailnet is told apart by a
namespace label: every subnet router namespace carries `routerLabel` with its
tailnet's name as the value. A row lists the tailnets it admits in `tailnets`
and gets one rule per tailnet, in name order: the router pods
(`routerPodSelector`; empty selects every pod) of the namespaces labelled
`<routerLabel>: <tailnet>`, then the tailnet's own `peers` (sources no other
tailnet uses, such as the address of its subnet router outside the cluster), on
the tailnet's `ports`, or on every port with `allPorts: true`. A tailnet sets
exactly one of the two. A row that lists no tailnet admits none. A label every
router namespace carries, or a source range several tailnets share, cannot tell
tailnets apart: `shared` (`enabled`, a required `reason`, `peers`) admits such
peers on every port into every row that lists any tailnet. That is the
behaviour from before tailnets had an identity, kept for compatibility, and it
crosses tailnets. A row that lists a tailnet not under
`tailnetIngress.tailnets`, or lists any while `tailnetIngress` is off, is
refused.

A row's `networkPolicy` departs from the shared baseline for that row alone; a
row without it renders exactly as before (every existing golden is unchanged):

- `intraNamespace: false` drops the rule that lets the namespace's own pods
  through, both ways. The shared `networkPolicy.intraNamespace` stays the default.
- `eksEgress.internetHTTPS: false` leaves out the "internet HTTPS" egress rule
  and keeps the other `eksEgress` rules (API server, Pod Identity Agent, DNS).
  It is refused while `networkPolicy.eksEgress` is not enabled (it would do nothing).
- `tailnetPorts.<tailnet>` is a list of ports (`port`, `endPort`, `protocol`)
  that replaces that tailnet's `ports` or `allPorts` for the row. The tailnet
  must be one the row lists in `tailnets`. An empty list renders no rule for the
  tailnet (a rule without `ports` would admit every port, so empty means none).
  The override must name EVERY tailnet the row lists (a partial one is refused:
  the others, and with them the `shared` rule, would stay on every port). With
  an override the `shared` rule carries the union of the overridden ports, and
  is left out when that union is empty.

A row's `extraPolicies` renders each entry as a further NetworkPolicy in the
row's namespace: `name` (not the baseline's, its `-optout` or another entry's),
optional `labels`, `annotations` and `podSelector` (default every pod), and
`ingress` and/or `egress`, rules verbatim (`from`/`to`, `ports`) with a required
`description`, rendered as a comment. `policyTypes` are the directions the entry
lists; `ingress: []` denies. NetworkPolicies are a union, so an extra policy only
adds: use it for what the baseline no longer says for the row, for example a
temporary policy that keeps same-namespace traffic and HTTPS egress while a
narrowed baseline waits for the policy that replaces them.

`podIdentityAdmission` (`enabled: true`, off by default) renders a
ValidatingAdmissionPolicy and its binding (`podIdentityAdmission.name`, default
`ack-pod-identity-association-guard`) for `podidentityassociations` of
`eks.services.k8s.aws`. A project that can create an association can bind a pod
of its namespace to any IAM role the EKS controller may pass, so the policy
refuses an association unless `spec.namespace` equals the namespace it lives in
and `spec.roleARN` starts with one of the row's `podIdentityRolePrefixes`
(role ARN prefixes, for example `arn:<partition>:iam::<account>:role/<cluster>-<project>.`)
followed by a name with no `/`, or names its role by reference: `spec.roleRef.from.name`
(an ACK iam `Role` of the same namespace; `from.namespace` must be absent or the
association's own) must start with the role-name part of one of those prefixes (what
follows the last `/`, for example `<cluster>-<project>.`). The policy cannot read the
`Role` to learn its ARN, so this checks the `Role`'s name, which in these charts equals
the IAM role's; the namespace's own `Role`s remain bounded by its builder and permissions
boundary. With both `roleARN` and `roleRef` set, both must pass; with neither, the
association is refused. A namespace without a row, or a row without
prefixes, has no ceiling and may create none (default deny), unless the
top-level `podIdentityRolePrefixes` (a map from namespace to prefixes, the same
checks) names it: that gives a namespace written by another component a ceiling
without rendering any object for it, and a namespace named both ways takes the
union. Namespaces are
matched by name, never by a label. **The cluster is not checked:** the policy
does not read `spec.clusterName` or `spec.clusterRef`, so it does not stop an
association from naming another cluster the EKS controller can reach. What bounds
the cluster is the identity policy of the project's builder role (Pod Identity
association calls only on its own cluster, `ProjectRolesOptions.PodIdentity`),
not this policy. **The target hop is checked only with `checkTarget`.** An association may name a role
in another account to assume from the first (`spec.targetRoleARN`, or
`spec.targetRoleRef`). `podIdentityAdmission.checkTarget` (default `false`: nothing is
rendered for it and every existing render is byte-identical) adds three checks. A
`targetRoleARN` must be `arn:<partition>:iam::<account>:role/<name>` where `<name>` has
no path and starts with the role-name part of one of the namespace's
`podIdentityRolePrefixes`: the same plain `startsWith` as for `roleARN`, so a dotted
prefix (`<cluster>-<vendor>-<project>-`, `...-eu.`) needs no chart change, and the
partition is the prefix's. Its `<account>` must be one of the namespace's target
accounts: the row's `podIdentityTargetAccounts` and the top-level
`podIdentityTargetAccounts` (a map from namespace to account IDs), as a union;
a namespace that has none uses `podIdentityAdmission.targetAccounts`, the chart-wide
default (`[]`). With no account for a namespace, every `targetRoleARN` is refused.
`spec.targetRoleRef` is refused unless `podIdentityAdmission.allowTargetRoleRef` is
`true` (default `false`); then it is checked like `roleRef`: a `Role` of the same
namespace whose name starts with the role-name part of a prefix. The policy cannot read
the `Role`, so its account is not checked: allow it only where the namespace's `Role`s
are bounded to their account. The same `validationActions` apply to the target checks.
`podIdentityAdmission.reservedRoleSuffixes` (default `[]`, nothing rendered) lists
the classes of the platform's roles that sit under a namespace's own prefix but are
never a workload's, as role-name suffixes (`.ack-project`): `spec.roleARN` and
`spec.roleRef.from.name`, and with `checkTarget` `spec.targetRoleARN` and
`spec.targetRoleRef.from.name`, may not end with one. A vendor-first prefix
`<cluster>-<namespace>.` covers the namespace's ACK builder
`<cluster>-<namespace>.ack-project`; the builder's trust admits only the ACK
controllers, and this refuses the association too.
Exempt by name, because their associations
bind other namespaces by design: `podIdentityAdmission.exemptNamespaces` (a
database operator's, say) and the `associationNamespace` of every
`podIdentities.associations` entry. An update that leaves `spec` alone is
skipped, so a finalizer edit on an association with an older name cannot block
its deletion. `validationActions` is `[Warn, Audit]` by default (nothing is
refused: the API server warns and the audit log records the verdict); set it to
`[Deny, Audit]` to enforce. `Deny` cannot be combined with `Warn` and the chart
refuses it. `failurePolicy` is `Fail` (`Ignore` is the other value). Roll out in
the default mode, read the audit log for the policy's name, then enforce.

`podIdentities.mode` (`pod-identity`, the default, or `irsa`) says how a row's
identity reaches its pods, and an entry under `podIdentities.associations` may
set its own `mode`, so a cluster can hold both. In `pod-identity` mode the chart
renders the `ServiceAccount` and the ACK `PodIdentityAssociation`, in the
entry's `associationNamespace`, and needs `podIdentities.clusterName`. In `irsa`
mode, for a cluster that runs the pod identity webhook against its own OIDC
issuer (the Go side is [IRSA mode](#irsa-mode) of `podidentity`), it renders the
`ServiceAccount` alone, annotated `podIdentities.roleARNAnnotation` (default
`eks.amazonaws.com/role-arn`) with the entry's `roleARN`: no association exists,
so neither `clusterName` nor `associationNamespace` is needed, and an
`associationNamespace` on an `irsa` entry is refused, as is one missing on a
`pod-identity` entry. An `irsa` entry brings no namespace to the association
guard's exemptions. **The annotation is not a ceiling.** A tenant that can edit
its namespace can write any role ARN on its own ServiceAccount; what stops a
role from being assumed is its trust policy, which names the namespace and
service account (`oidcissuer.TrustPolicy`, `podidentity.ModeIRSA`). The
association guard (`podIdentityAdmission`) has no counterpart for the annotation
yet. The default mode renders exactly what it did before the field existed.

`imageAllowList` (`enabled: true`, off by default) renders a
ValidatingAdmissionPolicy and its binding (`imageAllowList.name`, default
`pod-image-allow-list`) over pods. One node role per cluster pulls every image,
so what a namespace may run cannot come from where a registry sits; it comes from
a list of registry prefixes per namespace, built from the rows. A pod is refused
unless every image it names is on its namespace's list: `spec.containers`,
`spec.initContainers`, `spec.ephemeralContainers` (the `pods/ephemeralcontainers`
subresource, what `kubectl debug` adds) and image volumes
(`spec.volumes[].image.reference`, pulled by the same node role). It needs a
cluster that serves image volumes (Kubernetes 1.31 or later).

An entry is `host[:port]/path`, lower case, with no `*`, tag or digest. One that
ends in `/` is a path prefix: `registry.example/shop/` admits everything below
`shop/`, and not `shop-evil/`. One that does not is exactly that repository, with
or without a tag or a digest: `registry.example/shop/api` admits `api`, `api:1` and
`api@sha256:...`, and not `api2`. A host alone is not an entry; `host/` is a whole
registry. An image with no registry host (`nginx`) never matches: write the
registry. An image containing `..`, `//` or `/.` never matches either, whatever
its prefix says; entries containing them are refused at render. A row's list is
`imageAllowList.common` (admitted in every checked namespace: an injected sidecar,
a debug image) plus the `imageAllowList.sets` the row names in `images.sets` plus
its own `images.allow`. A set holds one registry owner's prefixes; an unknown or
empty set is refused.

A namespace is checked when its row has a list. A namespace with no row, a row
with no list, and a row with `images.exempt` (a required reason) are not: pods
exist in every namespace, so refusing the unlisted would stop the platform, unlike
the PodIdentityAssociation policy, which can default to deny. That hole is closed
by `imageAllowList.kinds` instead: a row of a listed kind (`product`, say) with
neither a list nor `images.exempt` fails the render, and so does `exempt` beside a
list. `kinds` is empty by default, so no row is forced to carry one until a
cluster sets it. A row with `images` while the policy is off is refused, since
the list would be ignored.

An update that leaves every image alone is skipped, so a label edit or a
finalizer removal on a pod that predates the list cannot deadlock. The refusal
names the first offending image and the namespace; the audit annotation
`offending-images` on the request lists all of them, which is the signal to read
when a controller creates the pod and no human sees the warning. The same
`validationActions` and `failurePolicy` apply as for `podIdentityAdmission`:
`[Warn, Audit]` by default, `[Deny, Audit]` to enforce, `Deny` with `Warn`
refused.

`images.enforce: true` on a row (default `false`) enforces that namespace alone,
whatever `validationActions` says. The chart then renders a second binding of
the same policy, `<name>-enforce`, with `[Deny, Audit]`, that selects the
enforcing rows' namespaces (`kubernetes.io/metadata.name` In the list), and the
main binding selects every other namespace (NotIn the same list). The two
partition the namespaces, so a namespace is judged by exactly one of them, and
the policy, its messages and the audit annotation are the same in both. With no
enforcing row the render is the single binding of before, byte for byte; with
`validationActions` already holding `Deny` there is still one binding and
`enforce` changes nothing. A row that enforces must have a list: `enforce` with
`exempt`, or with no `sets` and no `allow`, fails the render, since a namespace
with no list is not checked and there would be nothing to enforce. The enforcing
namespaces are written in both bindings' selectors, so moving a row to enforce
is a one-line values change that the diff of the rendered bindings shows.

