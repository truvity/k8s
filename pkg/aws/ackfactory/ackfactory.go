package ackfactory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws"
	"github.com/pulumi/pulumi-aws/sdk/v7/go/aws/iam"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"

	"github.com/truvity/k8s/pkg/aws/podidentity"
)

const (
	actionAssumeRole = "sts:AssumeRole"
	actionTagSession = "sts:TagSession"

	// DefaultPartition is the ARN partition used when Cluster.Partition is empty.
	DefaultPartition = "aws"

	// BuilderSuffix ends the name of a builder role of the dotted shape,
	// "<cluster>-<vendor>-<project>-<customer>[-<part>].ack-project".
	BuilderSuffix = ".ack-project"

	// maxRoleName is IAM's limit on a role name.
	maxRoleName = 64
)

// Cluster is the EKS cluster the controllers run in.
type Cluster struct {
	// Name is the cluster's name. Every role is named after it. Required.
	Name string
	// AccountID is the AWS account of the cluster. Required.
	AccountID string
	// Region is the cluster's region. Required.
	Region string
	// Partition is the ARN partition. Empty means DefaultPartition.
	Partition string
	// ForeignBuilders are builder roles of this cluster's projects that live
	// in ANOTHER account (a customer's own account), by exact ARN: the
	// controllers may assume them too (IAM with withProjectAssume, EKSWith
	// with ProjectAssume, and every service controller). Each is a role ARN
	// with no path, in this partition, in an account other than AccountID,
	// named as a builder of this cluster: "<Name>-ack-project-<project>" or
	// "<Name>-<...>.ack-project". The builder's own trust still decides who
	// may assume it (see ProjectRolesOptions.AccountID). Empty: the
	// controllers assume builders in their own account only, as before.
	ForeignBuilders []string
}

func (c Cluster) partition() string {
	if c.Partition == "" {
		return DefaultPartition
	}

	return c.Partition
}

// ARN is the cluster's ARN: the aws:SourceArn EKS stamps on every Pod
// Identity assume, which the trust policies pin.
func (c Cluster) ARN() string {
	return fmt.Sprintf("arn:%s:eks:%s:%s:cluster/%s", c.partition(), c.Region, c.AccountID, c.Name)
}

func (c Cluster) policyARN(name string) string {
	return fmt.Sprintf("arn:%s:iam::%s:policy/%s", c.partition(), c.AccountID, name)
}

func (c Cluster) roleARN(name string) string {
	return fmt.Sprintf("arn:%s:iam::%s:role/%s", c.partition(), c.AccountID, name)
}

// projectAssumeResources are the builder roles a controller may assume: the
// default shape "<cluster>-ack-project-*" and the dotted shape
// "<cluster>-*.ack-project" (see ProjectRole.BuilderName). The trust policy of
// each builder, not this pattern, decides which controllers may assume it.
//
// The ForeignBuilders follow, by exact ARN.
func (c Cluster) projectAssumeResources() []string {
	return append([]string{
		c.roleARN(c.Name + "-ack-project-*"),
		c.roleARN(c.Name + "-*" + BuilderSuffix),
	}, c.ForeignBuilders...)
}

// foreignBuilderARN matches a role ARN with no path: partition, account, name.
var foreignBuilderARN = regexp.MustCompile(`^arn:([a-z-]+):iam::([^:*?/]+):role/([^/*?]+)$`)

// validateForeignBuilder refuses a ForeignBuilders entry that is not a
// builder of this cluster in another account.
func (c Cluster) validateForeignBuilder(arn string) error {
	m := foreignBuilderARN.FindStringSubmatch(arn)
	if m == nil {
		return fmt.Errorf("cluster: foreign builder %q is not a role ARN with no path and no wildcard", arn)
	}

	partition, account, name := m[1], m[2], m[3]

	var errs []error

	if partition != c.partition() {
		errs = append(errs, fmt.Errorf("cluster: foreign builder %q is not in partition %q", arn, c.partition()))
	}

	if account == c.AccountID {
		errs = append(errs, fmt.Errorf("cluster: foreign builder %q is in the cluster's own account: its own-account builders need no entry", arn))
	}

	defaultShape := strings.HasPrefix(name, c.Name+"-ack-project-") && len(name) > len(c.Name+"-ack-project-")
	dottedShape := strings.HasPrefix(name, c.Name+"-") && strings.HasSuffix(name, BuilderSuffix) &&
		len(name) > len(c.Name+"-"+BuilderSuffix)

	if !defaultShape && !dottedShape {
		errs = append(errs, fmt.Errorf("cluster: foreign builder %q is not named as a builder of cluster %q (%s-ack-project-<project> or %s-<...>%s)",
			arn, c.Name, c.Name, c.Name, BuilderSuffix))
	}

	return errors.Join(errs...)
}

func (c Cluster) iamARN(suffix string) string {
	return fmt.Sprintf("arn:%s:iam::%s:%s", c.partition(), c.AccountID, suffix)
}

// Validate reports every problem with the cluster at once, or returns nil.
func (c Cluster) Validate() error {
	var errs []error

	if c.Name == "" {
		errs = append(errs, errors.New("cluster: Name is empty"))
	}

	if c.AccountID == "" {
		errs = append(errs, errors.New("cluster: AccountID is empty"))
	}

	if c.Region == "" {
		errs = append(errs, errors.New("cluster: Region is empty"))
	}

	seen := map[string]bool{}

	for _, arn := range c.ForeignBuilders {
		if seen[arn] {
			errs = append(errs, fmt.Errorf("cluster: foreign builder %q is listed twice", arn))

			continue
		}

		seen[arn] = true

		if c.Name != "" && c.AccountID != "" {
			if err := c.validateForeignBuilder(arn); err != nil {
				errs = append(errs, err)
			}
		}
	}

	return errors.Join(errs...)
}

// Options are the inputs every function that registers a Pod Identity role
// shares.
type Options struct {
	// Provider is the AWS provider of the cluster's account and region.
	// Required: nothing here falls back to a default provider.
	Provider *aws.Provider
	// ClusterName is the cluster the associations are in. Pass the cluster's
	// Name output to order the associations after the cluster. Required.
	ClusterName pulumi.StringInput
	// Boundary is the NAME (not the ARN) of the permissions boundary the
	// controller roles carry. Required.
	Boundary string
}

func (o Options) validate(c Cluster) error {
	var errs []error

	if err := c.Validate(); err != nil {
		errs = append(errs, err)
	}

	if o.Provider == nil {
		errs = append(errs, errors.New("options: Provider is nil"))
	}

	if o.ClusterName == nil {
		errs = append(errs, errors.New("options: ClusterName is nil"))
	}

	if o.Boundary == "" {
		errs = append(errs, errors.New("options: Boundary is empty"))
	}

	return errors.Join(errs...)
}

// policyJSON renders a policy document through the provider's invoke, so the
// document is validated and ordered as the provider orders it.
func policyJSON(ctx *pulumi.Context, provider *aws.Provider, statements []iam.GetPolicyDocumentStatement) (string, error) {
	doc, err := iam.GetPolicyDocument(ctx, &iam.GetPolicyDocumentArgs{
		Statements: statements,
	}, pulumi.Provider(provider))
	if err != nil {
		return "", fmt.Errorf("get policy document: %w", err)
	}

	return doc.Json, nil
}

// IAM deploys the {cluster}-ack-iam role and its association: the
// controller that mints every other IAM role in the bundle.
//
// WithProjectAssume additionally lets the controller assume the per-project
// capability roles ({cluster}-ack-project-* and {cluster}-*.ack-project): set
// it on clusters that host projects.
//
// The trust is podidentity's default: the cluster's account and ARN, and the
// controller's namespace and service account (ack-iam/ack-iam-controller),
// the same pair the association binds. Without the last two, any Pod Identity
// association in the cluster could name this role.
//
// It returns the identity; the caller exports the role ARN if it wants to.
func IAM(ctx *pulumi.Context, c Cluster, o Options, withProjectAssume bool) (*podidentity.PodIdentity, error) {
	if err := o.validate(c); err != nil {
		return nil, err
	}

	statements := []iam.GetPolicyDocumentStatement{
		{
			Sid:       pulumi.StringRef("IAMManagement"),
			Effect:    pulumi.StringRef("Allow"),
			Actions:   []string{"iam:*"},
			Resources: []string{c.iamARN("*")},
		},
		{
			Sid:    pulumi.StringRef("EKSPodIdentity"),
			Effect: pulumi.StringRef("Allow"),
			Actions: []string{
				"eks:CreatePodIdentityAssociation",
				"eks:DeletePodIdentityAssociation",
				"eks:DescribePodIdentityAssociation",
				"eks:ListPodIdentityAssociations",
			},
			Resources: []string{"*"},
		},
	}

	if withProjectAssume {
		// TagSession: Pod Identity sessions carry transitive session tags, so
		// chaining into the project roles needs it.
		statements = append(statements, iam.GetPolicyDocumentStatement{
			Sid:       pulumi.StringRef("AssumeProjectRoles"),
			Effect:    pulumi.StringRef("Allow"),
			Actions:   []string{actionAssumeRole, actionTagSession},
			Resources: c.projectAssumeResources(),
		})
	}

	policy, err := policyJSON(ctx, o.Provider, statements)
	if err != nil {
		return nil, fmt.Errorf("build ACK IAM inline policy: %w", err)
	}

	role, err := podidentity.New(ctx, "ack-iam-"+c.Name, &podidentity.Args{
		Provider:            o.Provider,
		ClusterName:         o.ClusterName,
		Namespace:           "ack-iam",
		ServiceAccounts:     []string{"ack-iam-controller"},
		RoleName:            c.Name + "-ack-iam",
		PermissionsBoundary: c.policyARN(o.Boundary),
		AccountID:           c.AccountID,
		ClusterARN:          c.ARN(),
		InlinePolicy:        &podidentity.InlinePolicy{Name: c.Name + "-ack-iam-policy", Document: pulumi.String(policy)},
		Names: func(k podidentity.Child) string {
			switch k.Kind {
			case podidentity.KindRolePolicy:
				return c.Name + "-ack-iam-policy"
			case podidentity.KindAssociation:
				return "ack-iam-" + c.Name + "-assoc"
			default:
				return c.Name + "-ack-iam-role"
			}
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create ACK IAM identity: %w", err)
	}

	return role, nil
}

// EKS deploys the {cluster}-ack-eks role and its association: the controller
// that mints Pod Identity associations for workloads. Its permissions are the
// controller's recommended inline policy, with the IAM reads and PassRole
// scoped to roles named after the cluster.
//
// The trust is pinned like IAM's, to ack-eks/ack-eks-controller.
//
// It returns the identity; the caller exports the role ARN if it wants to.
// EKSWith is the same with options.
func EKS(ctx *pulumi.Context, c Cluster, o Options) (*podidentity.PodIdentity, error) {
	return EKSWith(ctx, c, o, EKSOptions{})
}

// EKSOptions are the optional inputs of EKSWith. All zero: EKS.
type EKSOptions struct {
	// ProjectAssume lets the controller assume the per-project roles
	// ({cluster}-ack-project-* and {cluster}-*.ack-project), as IAM's
	// withProjectAssume does. Required
	// once the controller runs with the IAMRoleSelector feature gate on
	// (featureGates.IAMRoleSelector in the controller's Helm values, with
	// enableCARM off): it then acts in each project namespace as that
	// namespace's role, so it must be able to assume it. Add "eks" to
	// ProjectRolesOptions.Controllers so the project roles trust it, and
	// ProjectRolesOptions.PodIdentity so they may call Pod Identity.
	ProjectAssume bool
	// RoleNames narrows iam:GetRole, iam:PassRole and iam:ListAttachedRolePolicies
	// from every role named after the cluster ({cluster}-*) to these role-name
	// patterns (`*` allowed), for example "c1-pg-*": the roles the controller
	// binds as itself, without a selector. Empty keeps {cluster}-*.
	RoleNames []string
}

// EKSWith is EKS with options.
func EKSWith(ctx *pulumi.Context, c Cluster, o Options, e EKSOptions) (*podidentity.PodIdentity, error) {
	if err := o.validate(c); err != nil {
		return nil, err
	}

	roles := []string{c.roleARN(c.Name + "-*")}
	if len(e.RoleNames) > 0 {
		roles = roles[:0]
		for _, pattern := range e.RoleNames {
			roles = append(roles, c.roleARN(pattern))
		}
	}

	statements := []iam.GetPolicyDocumentStatement{
		{
			Sid:    pulumi.StringRef("EKSPodIdentityManagement"),
			Effect: pulumi.StringRef("Allow"),
			Actions: []string{
				"eks:CreatePodIdentityAssociation",
				"eks:DeletePodIdentityAssociation",
				"eks:DescribePodIdentityAssociation",
				"eks:UpdatePodIdentityAssociation",
				"eks:ListPodIdentityAssociations",
				"eks:TagResource",
				"eks:UntagResource",
			},
			Resources: []string{"*"},
		},
		{
			Sid:    pulumi.StringRef("IAMForPodIdentity"),
			Effect: pulumi.StringRef("Allow"),
			Actions: []string{
				"iam:GetRole",
				"iam:PassRole",
				"iam:ListAttachedRolePolicies",
			},
			Resources: roles,
		},
	}

	if e.ProjectAssume {
		statements = append(statements, iam.GetPolicyDocumentStatement{
			Sid:       pulumi.StringRef("AssumeProjectRoles"),
			Effect:    pulumi.StringRef("Allow"),
			Actions:   []string{actionAssumeRole, actionTagSession},
			Resources: c.projectAssumeResources(),
		})
	}

	policy, err := policyJSON(ctx, o.Provider, statements)
	if err != nil {
		return nil, fmt.Errorf("build ACK EKS inline policy: %w", err)
	}

	role, err := podidentity.New(ctx, "ack-eks-"+c.Name, &podidentity.Args{
		Provider:            o.Provider,
		ClusterName:         o.ClusterName,
		Namespace:           "ack-eks",
		ServiceAccounts:     []string{"ack-eks-controller"},
		RoleName:            c.Name + "-ack-eks",
		PermissionsBoundary: c.policyARN(o.Boundary),
		AccountID:           c.AccountID,
		ClusterARN:          c.ARN(),
		InlinePolicy:        &podidentity.InlinePolicy{Name: c.Name + "-ack-eks-policy", Document: pulumi.String(policy)},
		Names: func(k podidentity.Child) string {
			switch k.Kind {
			case podidentity.KindRolePolicy:
				return c.Name + "-ack-eks-policy"
			case podidentity.KindAssociation:
				return "ack-eks-" + c.Name + "-assoc"
			default:
				return c.Name + "-ack-eks-role"
			}
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create ACK EKS identity: %w", err)
	}

	return role, nil
}

// Lookup answers what already exists, so a live role, policy or association
// is adopted instead of created. The answers must be known when the program
// declares the resource, which is why they are lookups and not outputs.
type Lookup interface {
	// PolicyExists says whether the managed policy with this ARN exists.
	PolicyExists(ctx context.Context, arn string) (bool, error)
	// RoleExists says whether the role with this name exists.
	RoleExists(ctx context.Context, name string) (bool, error)
	// AssociationID returns the ID of the Pod Identity association of the
	// service account, or "" when there is none. A lookup that fails must
	// return an error: a failure silently read as "none" would turn an
	// adoption into a colliding create.
	AssociationID(ctx context.Context, cluster, namespace, serviceAccount string) (string, error)
}

// Service is one service controller's identity shape.
type Service struct {
	// Name is the short name (s3, kms, dynamodb): the namespace is
	// ack-<Name>, the service account ack-<Name>-controller, and the role and
	// the managed policy are both <cluster>-ack-<Name>.
	Name string
	// Description is the managed policy's description. IAM cannot change it
	// once set, so adopting an existing policy needs the live value.
	Description string
	// Action is the wildcard grant, for example "s3:*".
	Action string
	// Boundary is the NAME of the permissions boundary of this controller's
	// role. Empty means the Boundary of the ServicesOptions, as before: each
	// controller can carry its own boundary, sized to what it does as itself.
	Boundary string
}

// IAM and EKS take their boundary from the Options of their own call, so each
// of the five controllers can carry a different one: pass IAM and EKS their own
// Options, and set Service.Boundary for the service controllers.

// DefaultServices is the controller set the factory was built for.
func DefaultServices() []Service {
	return []Service{
		{Name: "s3", Description: "S3 full access for the ACK S3 controller", Action: "s3:*"},
		{Name: "kms", Description: "KMS full access for the ACK KMS controller", Action: "kms:*"},
		{Name: "dynamodb", Description: "DynamoDB full access for the ACK DynamoDB controller", Action: "dynamodb:*"},
	}
}

// ServicesOptions are the inputs of Services.
type ServicesOptions struct {
	Options
	// Lookup adopts what is live. Required.
	Lookup Lookup
	// Services is the controller set. Nil means DefaultServices. A Service with
	// its own Boundary overrides Options.Boundary for its role.
	Services []Service
}

// Services deploys, or adopts, the identity of each service controller: a
// managed policy, a role under the boundary, the attachment and the
// association, looked up with the program's context. Each controller may also
// assume the project roles ({cluster}-ack-project-* and {cluster}-*.ack-project).
func Services(ctx *pulumi.Context, c Cluster, o ServicesOptions) error {
	if err := o.validate(c); err != nil {
		return err
	}

	if o.Lookup == nil {
		return errors.New("options: Lookup is nil")
	}

	svcs := o.Services
	if svcs == nil {
		svcs = DefaultServices()
	}

	for _, svc := range svcs {
		if err := deployService(ctx, c, o, svc); err != nil {
			return fmt.Errorf("ack-%s identity: %w", svc.Name, err)
		}
	}

	return nil
}

func deployService(ctx *pulumi.Context, c Cluster, o ServicesOptions, svc Service) error {
	name := fmt.Sprintf("%s-ack-%s", c.Name, svc.Name)
	ns := "ack-" + svc.Name
	sa := ns + "-controller"
	policyARN := c.policyARN(name)

	boundary := svc.Boundary
	if boundary == "" {
		boundary = o.Boundary
	}

	assume, err := json.Marshal(c.projectAssumeResources())
	if err != nil {
		return fmt.Errorf("render assume resources: %w", err)
	}

	policyDoc := fmt.Sprintf(
		`{"Version":"2012-10-17","Statement":[`+
			`{"Effect":"Allow","Action":%q,"Resource":"*"},`+
			`{"Sid":"AssumeProjectRoles","Effect":"Allow",`+
			`"Action":["sts:AssumeRole","sts:TagSession"],"Resource":%s}]}`,
		svc.Action, assume)

	trust := fmt.Sprintf(
		`{"Version":"2012-10-17","Statement":[{"Effect":"Allow",`+
			`"Principal":{"Service":"pods.eks.amazonaws.com"},`+
			`"Action":["sts:AssumeRole","sts:TagSession"],`+
			`"Condition":{"StringEquals":{"aws:SourceAccount":%q,`+
			`"aws:RequestTag/kubernetes-namespace":%q,`+
			`"aws:RequestTag/kubernetes-service-account":%q},`+
			`"ArnEquals":{"aws:SourceArn":%q}}}]}`,
		c.AccountID, ns, sa, c.ARN())

	goCtx := ctx.Context()
	imports := podidentity.Imports{}

	if ok, err := o.Lookup.PolicyExists(goCtx, policyARN); err != nil {
		return fmt.Errorf("look up policy: %w", err)
	} else if ok {
		imports.Policy = policyARN
	}

	if ok, err := o.Lookup.RoleExists(goCtx, name); err != nil {
		return fmt.Errorf("look up role: %w", err)
	} else if ok {
		imports.Role = name
		imports.Attachment = name + "/" + policyARN
	}

	id, err := o.Lookup.AssociationID(goCtx, c.Name, ns, sa)
	if err != nil {
		return fmt.Errorf("list pod identity associations: %w", err)
	}

	if id != "" {
		imports.Associations = map[string]string{sa: fmt.Sprintf("%s,%s", c.Name, id)}
	}

	// Tags another tool set on an adopted association stay
	// (IgnoreAssociationTags): stripping them in the import operation poisons
	// the provider's raw state.
	_, err = podidentity.New(ctx, "ack-svc/"+name, &podidentity.Args{
		Provider:              o.Provider,
		ClusterName:           o.ClusterName,
		Region:                c.Region,
		Namespace:             ns,
		ServiceAccounts:       []string{sa},
		RoleName:              name,
		PermissionsBoundary:   c.policyARN(boundary),
		TrustPolicy:           pulumi.String(trust),
		ManagedPolicy:         &podidentity.ManagedPolicy{Name: name, Description: svc.Description, Document: pulumi.String(policyDoc)},
		IgnoreAssociationTags: true,
		Imports:               imports,
		Names: func(k podidentity.Child) string {
			switch k.Kind {
			case podidentity.KindPolicy:
				return "ack-svc/" + name + "/policy"
			case podidentity.KindAttachment:
				return "ack-svc/" + name + "/attachment"
			case podidentity.KindAssociation:
				return "ack-svc/" + name + "/pia"
			default:
				return "ack-svc/" + name + "/role"
			}
		},
	})

	return err
}

// ProjectRole is one project's capability role.
type ProjectRole struct {
	// Name is the project's name: the role is <cluster>-ack-project-<Name>
	// and the policy scopes to resources carrying the name. Required.
	Name string
	// SSMPrefix is the parameter-store prefix the role may use, without a
	// trailing slash. Empty means "/business/<Name>".
	SSMPrefix string
	// Slug is what the project's older resources carry after the cluster in
	// place of Name: "<cluster>-<Slug>-<x>". Empty means Name. Read only with
	// ProjectRolesOptions.WholeNames and LegacyNames.
	Slug string

	// Vendor, Customer and Part pick the second name shape of the role:
	// "<cluster>-<Vendor>-<Name>-<Customer>[-<Part>].ack-project", for example
	// "prod-acme-shop-eu.ack-project". All three empty (the default) keep
	// "<cluster>-ack-project-<Name>". Vendor and Customer are set together;
	// Part is optional and needs them. Each is one DNS label (lower-case
	// letters, digits and hyphens, not starting or ending with a hyphen), as
	// Name then is, and the whole role name is at most 64 characters.
	//
	// The role still carries the tags project=<Name> and cluster=<cluster>, and
	// the same policy as the default shape would: only its name differs. The
	// two shapes can exist at once for one project: list the project twice,
	// once without these fields and once with them (see ProjectRoles).
	Vendor, Customer, Part string

	// Installation scopes a dotted builder to its whole installation,
	// "<Vendor>-<Name>-<Customer>[-<Part>]", instead of to Name: the policy's
	// name patterns, the project tag and the default SSM prefix
	// "/business/<installation>" take the installation, so the builder of one
	// customer's installation reaches none of another's. It is for a product
	// installed once per customer, whose resources start with
	// "<cluster>-<installation>": the policy is then the default builder's for
	// a project named after the installation, only the role's name differs.
	// It needs Vendor and Customer.
	Installation bool
}

// scope is what the builder's policy, tag and default SSM prefix are about:
// Name, or with Installation the whole installation.
func (p ProjectRole) scope() string {
	if !p.Installation {
		return p.Name
	}

	s := p.Vendor + "-" + p.Name + "-" + p.Customer
	if p.Part != "" {
		s += "-" + p.Part
	}

	return s
}

// BuilderName is the name of the project's builder role in the cluster: the
// default "<cluster>-ack-project-<Name>", or, when Vendor and Customer are
// set, "<cluster>-<Vendor>-<Name>-<Customer>[-<Part>].ack-project". It does
// not validate; ProjectRoles does.
func (p ProjectRole) BuilderName(c Cluster) string {
	if !p.dotted() {
		return defaultBuilderName(c, p.Name)
	}

	name := c.Name + "-" + p.Vendor + "-" + p.Name + "-" + p.Customer
	if p.Part != "" {
		name += "-" + p.Part
	}

	return name + BuilderSuffix
}

func defaultBuilderName(c Cluster, project string) string {
	return c.Name + "-ack-project-" + project
}

// dotted says whether the role has the dotted name shape. Any of the three
// fields set means it does; validateBuilderName refuses an incomplete set.
func (p ProjectRole) dotted() bool {
	return p.Vendor != "" || p.Customer != "" || p.Part != ""
}

// dnsLabel is one name segment of the dotted shape.
var dnsLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// validateBuilderName checks the fields of the dotted shape and returns the
// role name. The default shape is returned as it always was, unchecked.
func (p ProjectRole) validateBuilderName(c Cluster) (string, error) {
	if !p.dotted() {
		if p.Installation {
			return "", errors.New("installation scope needs the dotted shape: set vendor and customer")
		}

		return defaultBuilderName(c, p.Name), nil
	}

	var errs []error

	if p.Vendor == "" || p.Customer == "" {
		errs = append(errs, errors.New("vendor and customer are set together, and part needs both"))
	}

	for _, f := range []struct{ field, v string }{{"Name", p.Name}, {"Vendor", p.Vendor}, {"Customer", p.Customer}, {"Part", p.Part}} {
		if f.v == "" && f.field != "Name" {
			continue
		}

		if !dnsLabel.MatchString(f.v) {
			errs = append(errs, fmt.Errorf("%s %q is not a DNS label (lower-case letters, digits and hyphens, at most 63, no leading or trailing hyphen)", f.field, f.v))
		}
	}

	name := p.BuilderName(c)
	if len(name) > maxRoleName {
		errs = append(errs, fmt.Errorf("role name %q is %d characters, the limit is %d", name, len(name), maxRoleName))
	}

	return name, errors.Join(errs...)
}

// ProjectRolesOptions are the inputs of ProjectRoles.
type ProjectRolesOptions struct {
	// Boundary is the NAME of the permissions boundary of the project roles
	// themselves (the builders): one that requires the project and cluster
	// tags on iam:CreateRole and entraps the roles the controllers create
	// under it. Changing it moves the live roles to the new boundary in place.
	// Required.
	Boundary string
	// ForbiddenRoles are role-name patterns (`*` allowed) a project role may
	// NOT touch, whatever its project prefix would otherwise allow: a role the
	// platform's own identity mints for the project (an archive role, say).
	// An explicit deny, so it wins over the project-prefixed allow. Empty adds
	// nothing: the policy is unchanged.
	ForbiddenRoles []string
	// Controllers are the short names of the controllers allowed to assume
	// the roles. Nil means DefaultProjectControllers.
	Controllers []string
	// ResourceOptions apply to every resource, normally the AWS provider.
	ResourceOptions []pulumi.ResourceOption
	// AccountID is the account the builder roles are created in when it is
	// not the cluster's: a customer's own account, reached through a provider
	// of that account in ResourceOptions. The builders' boundary and identity
	// policy then name that account; their trust still names the cluster's
	// controllers (the cluster account's root, narrowed to the controller
	// roles by aws:PrincipalArn). The cluster's controller program must list
	// each such builder in Cluster.ForeignBuilders, or the controllers cannot
	// assume it. Refused with PodIdentity: an association belongs to the
	// cluster's account, so a builder elsewhere cannot make it. Empty, or the
	// cluster's own account: the builders are the cluster account's, as before.
	AccountID string

	// The fields below are opt-in tightenings of the role's identity policy.
	// All zero: the policy is the one earlier releases rendered, plus the
	// KMS key creation grant (see ProjectRoles).

	// WorkloadBoundary is the NAME of the one permissions boundary the project
	// may put on the roles it creates (and set with iam:PutRolePermissionsBoundary).
	// Set, an explicit deny refuses iam:CreateRole and
	// iam:PutRolePermissionsBoundary with any other boundary, or none. Empty:
	// the identity policy names none and the role's own Boundary alone limits
	// what a created role may carry.
	WorkloadBoundary string
	// ProtectTags denies changing or removing the project and cluster tags:
	// setting either to a value other than this project's (iam:CreateRole,
	// iam:CreatePolicy, iam:TagRole, iam:TagPolicy, kms:CreateKey,
	// kms:TagResource, eks:TagResource), removing either from any role, policy,
	// key or association, re-tagging a role or key that carries another
	// project's tag, and touching the project role itself (tags, policies,
	// trust, boundary, deletion). Boundaries and workload roles key on those
	// two tags, so a project that could rewrite them could reach another
	// project's data.
	ProtectTags bool
	// RestrictKMS replaces the "kms:*" grant on keys tagged with the project
	// by the key-management actions a project needs (describe, tag, rotation,
	// aliases, description, enable) and denies the rest that decides who owns
	// a key or when it dies: kms:PutKeyPolicy, kms:CreateGrant,
	// kms:RetireGrant, kms:RevokeGrant, kms:ScheduleKeyDeletion and
	// kms:DisableKey. Key policy, grants and retirement are then a platform
	// act, not a project's.
	RestrictKMS bool
	// DropSSM removes the "ssm:*" grant on the project's parameter prefix.
	// SSMPrefix of the projects is then unused.
	DropSSM bool
	// DropDynamoDB removes the dynamodb grants (account reads and "dynamodb:*"
	// on the project's tables).
	DropDynamoDB bool
	// PodIdentity adds what a builder needs to be the identity of the EKS
	// controller (IAMRoleSelector on ack-eks): the Pod Identity association
	// calls on this cluster's associations, and iam:PassRole of the project's
	// roles to pods.eks.amazonaws.com. Add "eks" to Controllers too, or
	// ack-eks cannot assume the role.
	PodIdentity bool
	// Tighten is shorthand for ProtectTags, RestrictKMS, DropSSM and
	// DropDynamoDB. It does not turn on PodIdentity or set WorkloadBoundary.
	Tighten bool
	// WholeNames binds the role's grants on roles, policies, instance
	// profiles, buckets, DynamoDB tables, key aliases and the PassRole of Pod
	// Identity to the project's whole names, instead of to every name that
	// contains the project's ("*<Name>*", which also fits another project
	// whose name contains it, and the platform's roles and buckets that carry
	// it). Roles, policies, instance profiles and tables are
	// "<cluster>-<Name>.<x>", buckets "<BucketPrefix><cluster>-<Name>-<x>",
	// key aliases "alias/<cluster>-<Name>-<x>". The two hyphen forms are exact
	// only while no project name is a hyphen-prefix of another; the caller
	// holds that. Names must be lower-case letters, digits and single hyphens.
	// Off, the policy is the one earlier releases rendered.
	WholeNames bool
	// LegacyNames, with WholeNames, also accepts the names projects used
	// before the "." form: roles, policies, instance profiles and tables
	// "<cluster>-<Slug>-<x>", and buckets and aliases with the slug in place
	// of the name. It is for resources that already exist; a project created
	// with it off cannot create one.
	LegacyNames bool
	// BucketPrefix is what comes before "<cluster>-<project>-" in the names of
	// the project's buckets, for example "acme-". May be empty. Read only with
	// WholeNames.
	BucketPrefix string
}

func (o ProjectRolesOptions) tightening() tightening {
	return tightening{
		workloadBoundary: o.WorkloadBoundary,
		protectTags:      o.ProtectTags || o.Tighten,
		restrictKMS:      o.RestrictKMS || o.Tighten,
		dropSSM:          o.DropSSM || o.Tighten,
		dropDynamoDB:     o.DropDynamoDB || o.Tighten,
		podIdentity:      o.PodIdentity,
		wholeNames:       o.WholeNames,
		legacyNames:      o.WholeNames && o.LegacyNames,
		bucketPrefix:     o.BucketPrefix,
	}
}

// DefaultProjectControllers are the controllers that may assume a project role.
func DefaultProjectControllers() []string {
	return []string{"iam", "s3", "kms", "dynamodb"}
}

// ProjectRoles mints one builder role per entry: {cluster}-ack-project-{name},
// or, for an entry with Vendor and Customer, the dotted
// {cluster}-{vendor}-{name}-{customer}[-{part}].ack-project. The controllers
// assume it for the CRs of the project's namespace.
//
// A project may be listed more than once when the entries carry different role
// names (the default shape and one or more dotted ones): each is its own role
// and policy, registered under its own name, so a project with both shapes at
// once changes no resource the default shape already registers. Two entries
// with the same role name are refused. The service
// controllers' roles are created later (by the IAM controller, in two phases),
// so the trust names the account root with an ArnEquals condition on the
// controller roles: robust to a controller role being recreated.
//
// The identity policy lets the role create a KMS key tagged with its own
// project (kms:CreateKey and kms:TagResource under aws:RequestTag/project): a
// key has no tag before it exists, so the grant on keys that carry the tag
// can never allow the first creation. It also denies re-tagging a key that
// carries another project's tag. The options of ProjectRolesOptions tighten the
// rest; none set, the policy is otherwise what earlier releases rendered.
func ProjectRoles(ctx *pulumi.Context, c Cluster, o ProjectRolesOptions, projects []ProjectRole) error {
	if err := c.Validate(); err != nil {
		return err
	}

	if o.Boundary == "" {
		return errors.New("options: Boundary is empty")
	}

	if o.LegacyNames && !o.WholeNames {
		return errors.New("options: LegacyNames needs WholeNames")
	}

	if o.BucketPrefix != "" && !o.WholeNames {
		return errors.New("options: BucketPrefix needs WholeNames")
	}

	if strings.ContainsAny(o.BucketPrefix, "*?") {
		return errors.New("options: BucketPrefix holds a wildcard")
	}

	// home is the account the builders live in: the cluster's, or AccountID.
	home := c
	if o.AccountID != "" {
		if strings.ContainsAny(o.AccountID, "*?:/") {
			return fmt.Errorf("options: AccountID %q is not an account ID", o.AccountID)
		}

		if o.PodIdentity && o.AccountID != c.AccountID {
			return errors.New("options: PodIdentity needs the builders in the cluster's account (AccountID is another)")
		}

		home.AccountID = o.AccountID
	}

	seen := map[string]bool{}

	for _, p := range projects {
		if p.Name == "" {
			return errors.New("project role: Name is empty")
		}

		roleName, err := p.validateBuilderName(c)
		if err != nil {
			return fmt.Errorf("project role %s: %w", p.Name, err)
		}

		if seen[roleName] {
			return fmt.Errorf("project role %s: the role name %q is listed twice", p.Name, roleName)
		}

		seen[roleName] = true

		scope := p.scope()

		ssm := "/business/" + scope
		if p.SSMPrefix != "" {
			ssm = p.SSMPrefix
		}

		t := o.tightening()
		t.slug = p.Slug

		if o.WholeNames {
			for _, n := range []string{scope, p.Slug} {
				if n != "" && !sandboxName.MatchString(n) {
					return fmt.Errorf("project role %s: %q is not lower-case letters, digits and single hyphens (WholeNames)", p.Name, n)
				}
			}
		}

		policy := projectPolicy(home, scope, roleName, ssm, o.ForbiddenRoles, t)

		if err := newBuilderRole(ctx, c, home, o.Boundary, roleName, scope, o.Controllers, policy, o.ResourceOptions); err != nil {
			return fmt.Errorf("project role for %s: %w", p.Name, err)
		}
	}

	return nil
}

// newBuilderRole registers the builder role roleName in home's account, tagged
// with the project and cluster, trusting the controllers of cluster c, with its
// inline policy. The Pulumi
// names are the role name and "<role name>-policy": for the default shape
// "<cluster>-ack-project-<project>" those are what they always were, and a
// dotted name differs from every default one (it ends in ".ack-project"). The
// identity policy scopes the builder; the boundary supplies the entrapment
// (the tag requirement and the child-boundary allow-list).
func newBuilderRole(
	ctx *pulumi.Context, c, home Cluster, boundary, roleName, project string,
	controllers []string, policy string, ro []pulumi.ResourceOption,
) error {
	if controllers == nil {
		controllers = DefaultProjectControllers()
	}

	var arns string

	for i, ctl := range controllers {
		if i > 0 {
			arns += ", "
		}

		arns += fmt.Sprintf("%q", c.roleARN(fmt.Sprintf("%s-ack-%s", c.Name, ctl)))
	}

	trust := fmt.Sprintf(`{
  "Version": "2012-10-17",
  "Statement": [{
    "Effect": "Allow",
    "Principal": {"AWS": %q},
    "Action": ["sts:AssumeRole", "sts:TagSession"],
    "Condition": {"ArnEquals": {"aws:PrincipalArn": [%s]}}
  }]
}`, c.iamARN("root"), arns)

	role, err := iam.NewRole(ctx, roleName, &iam.RoleArgs{
		Name:                pulumi.String(roleName),
		AssumeRolePolicy:    pulumi.String(trust),
		PermissionsBoundary: pulumi.String(home.policyARN(boundary)),
		Tags: pulumi.StringMap{
			"project": pulumi.String(project),
			"cluster": pulumi.String(c.Name),
		},
	}, ro...)
	if err != nil {
		return fmt.Errorf("create role: %w", err)
	}

	if _, err := iam.NewRolePolicy(ctx, roleName+"-policy", &iam.RolePolicyArgs{
		Role:   role.Name,
		Name:   pulumi.String(roleName + "-policy"),
		Policy: pulumi.String(policy),
	}, ro...); err != nil {
		return fmt.Errorf("attach policy: %w", err)
	}

	return nil
}
