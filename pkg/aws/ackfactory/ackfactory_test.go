package ackfactory_test

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	pulumiaws "github.com/pulumi/pulumi-aws/sdk/v7/go/aws"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"

	"github.com/truvity/k8s/pkg/aws/ackfactory"
)

type registration struct {
	typ, name, parent, importID string
	inputs                      resource.PropertyMap
}

type recorder struct {
	mu    sync.Mutex
	regs  []registration
	calls []resource.PropertyMap
}

func (r *recorder) NewResource(args pulumi.MockResourceArgs) (string, resource.PropertyMap, error) {
	reg := registration{typ: args.TypeToken, name: args.Name, inputs: args.Inputs}

	if rpc := args.RegisterRPC; rpc != nil {
		reg.parent = rpc.GetParent()
		reg.importID = rpc.GetImportId()
	}

	r.mu.Lock()
	r.regs = append(r.regs, reg)
	r.mu.Unlock()

	return args.Name + "-id", args.Inputs.Copy(), nil
}

func (r *recorder) Call(args pulumi.MockCallArgs) (resource.PropertyMap, error) {
	r.mu.Lock()
	r.calls = append(r.calls, args.Args)
	r.mu.Unlock()

	return resource.PropertyMap{"json": resource.NewProperty(`{"stub":true}`)}, nil
}

var cluster = ackfactory.Cluster{Name: "c1", AccountID: "acct-example", Region: "eu-central-1", Partition: "part"}

type lookup struct {
	policies, roles map[string]bool
	assoc           map[string]string
	err             error
}

func (l lookup) PolicyExists(_ context.Context, arn string) (bool, error) {
	return l.policies[arn], nil
}
func (l lookup) RoleExists(_ context.Context, name string) (bool, error) { return l.roles[name], nil }
func (l lookup) AssociationID(_ context.Context, _, ns, sa string) (string, error) {
	return l.assoc[ns+"/"+sa], l.err
}

func run(t *testing.T, f func(ctx *pulumi.Context, o ackfactory.Options) error) ([]registration, error) {
	t.Helper()

	rec, err := runRecorded(t, f)

	return rec.regs, err
}

// runRecorded is run, returning the recorder: the registrations and the
// policy documents the program asked the provider to render.
func runRecorded(t *testing.T, f func(ctx *pulumi.Context, o ackfactory.Options) error) (*recorder, error) {
	t.Helper()

	rec := &recorder{}

	err := pulumi.RunErr(func(ctx *pulumi.Context) error {
		p, err := pulumiaws.NewProvider(ctx, "aws", &pulumiaws.ProviderArgs{})
		if err != nil {
			return err
		}

		return f(ctx, ackfactory.Options{Provider: p, ClusterName: pulumi.String("c1"), Boundary: "boundary"})
	}, pulumi.WithMocks("example", "dev", rec))

	return rec, err
}

func names(regs []registration) []string {
	var got []string

	for _, r := range regs {
		if strings.HasPrefix(r.typ, "pulumi:providers:") || strings.HasPrefix(r.typ, "truvity:") {
			continue
		}

		got = append(got, r.typ+" "+r.name)
	}

	sort.Strings(got)

	return got
}

func find(t *testing.T, regs []registration, typ, name string) registration {
	t.Helper()

	for _, r := range regs {
		if r.typ == typ && r.name == name {
			return r
		}
	}

	t.Fatalf("no %s %s registered", typ, name)

	return registration{}
}

func str(r registration, key string) string {
	return r.inputs[resource.PropertyKey(key)].StringValue()
}

// The names are API (docs/decisions/0002): these are the names the stacks
// that adopted the factory already hold in state.
func TestIAMKeepsTheNamesOfTheStacksItWasLiftedFrom(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		_, err := ackfactory.IAM(ctx, cluster, o, true)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"aws:eks/podIdentityAssociation:PodIdentityAssociation ack-iam-c1-assoc",
		"aws:iam/role:Role c1-ack-iam-role",
		"aws:iam/rolePolicy:RolePolicy c1-ack-iam-policy",
	}
	if got := names(regs); !slices.Equal(got, want) {
		t.Fatalf("children differ.\n got: %q\nwant: %q", got, want)
	}

	role := find(t, regs, "aws:iam/role:Role", "c1-ack-iam-role")
	if got := str(role, "name"); got != "c1-ack-iam" {
		t.Errorf("role name %q", got)
	}

	if got := str(role, "permissionsBoundary"); got != "arn:part:iam::acct-example:policy/boundary" {
		t.Errorf("boundary %q", got)
	}
}

func TestEKSKeepsTheNamesOfTheStacksItWasLiftedFrom(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		_, err := ackfactory.EKS(ctx, cluster, o)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"aws:eks/podIdentityAssociation:PodIdentityAssociation ack-eks-c1-assoc",
		"aws:iam/role:Role c1-ack-eks-role",
		"aws:iam/rolePolicy:RolePolicy c1-ack-eks-policy",
	}
	if got := names(regs); !slices.Equal(got, want) {
		t.Fatalf("children differ.\n got: %q\nwant: %q", got, want)
	}
}

func TestServicesDeclareEachControllerAndAdoptWhatIsLive(t *testing.T) {
	l := lookup{
		policies: map[string]bool{"arn:part:iam::acct-example:policy/c1-ack-s3": true},
		roles:    map[string]bool{"c1-ack-s3": true},
		assoc:    map[string]string{"ack-s3/ack-s3-controller": "a-123"},
	}

	regs, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		return ackfactory.Services(ctx, cluster, ackfactory.ServicesOptions{Options: o, Lookup: l})
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{}

	for _, s := range []string{"dynamodb", "kms", "s3"} {
		p := "ack-svc/c1-ack-" + s
		want = append(want,
			"aws:eks/podIdentityAssociation:PodIdentityAssociation "+p+"/pia",
			"aws:iam/policy:Policy "+p+"/policy",
			"aws:iam/role:Role "+p+"/role",
			"aws:iam/rolePolicyAttachment:RolePolicyAttachment "+p+"/attachment",
		)
	}

	sort.Strings(want)

	if got := names(regs); !slices.Equal(got, want) {
		t.Fatalf("children differ.\n got: %q\nwant: %q", got, want)
	}

	if got := find(t, regs, "aws:iam/role:Role", "ack-svc/c1-ack-s3/role").importID; got != "c1-ack-s3" {
		t.Errorf("live s3 role not adopted: import %q", got)
	}

	if got := find(t, regs, "aws:iam/policy:Policy", "ack-svc/c1-ack-s3/policy").importID; got != "arn:part:iam::acct-example:policy/c1-ack-s3" {
		t.Errorf("live s3 policy not adopted: import %q", got)
	}

	if got := find(t, regs, "aws:eks/podIdentityAssociation:PodIdentityAssociation", "ack-svc/c1-ack-s3/pia").importID; got != "c1,a-123" {
		t.Errorf("live s3 association not adopted: import %q", got)
	}

	if got := find(t, regs, "aws:iam/role:Role", "ack-svc/c1-ack-kms/role").importID; got != "" {
		t.Errorf("kms role is not live but import is %q", got)
	}
}

func TestServicesRefuseALookupThatFails(t *testing.T) {
	_, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		return ackfactory.Services(ctx, cluster,
			ackfactory.ServicesOptions{Options: o, Lookup: lookup{err: errors.New("denied")}})
	})
	if err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("a failed association lookup must fail the program, got %v", err)
	}
}

func TestProjectRolesAreOneRoleAndOnePolicyPerProject(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
		return ackfactory.ProjectRoles(ctx, cluster, ackfactory.ProjectRolesOptions{Boundary: "deploy"},
			[]ackfactory.ProjectRole{{Name: "alpha"}, {Name: "beta", SSMPrefix: "/custom/beta"}})
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"aws:iam/role:Role c1-ack-project-alpha",
		"aws:iam/role:Role c1-ack-project-beta",
		"aws:iam/rolePolicy:RolePolicy c1-ack-project-alpha-policy",
		"aws:iam/rolePolicy:RolePolicy c1-ack-project-beta-policy",
	}
	if got := names(regs); !slices.Equal(got, want) {
		t.Fatalf("resources differ.\n got: %q\nwant: %q", got, want)
	}

	trust := str(find(t, regs, "aws:iam/role:Role", "c1-ack-project-alpha"), "assumeRolePolicy")
	for _, ctl := range []string{"iam", "s3", "kms", "dynamodb"} {
		if !strings.Contains(trust, `"arn:part:iam::acct-example:role/c1-ack-`+ctl+`"`) {
			t.Errorf("trust does not name the %s controller: %s", ctl, trust)
		}
	}

	if got := str(find(t, regs, "aws:iam/rolePolicy:RolePolicy", "c1-ack-project-beta-policy"), "policy"); !strings.Contains(got, "parameter/custom/beta/*") {
		t.Errorf("custom SSM prefix not used: %s", got)
	}

	if got := str(find(t, regs, "aws:iam/rolePolicy:RolePolicy", "c1-ack-project-alpha-policy"), "policy"); !strings.Contains(got, "parameter/business/alpha/*") {
		t.Errorf("default SSM prefix not used: %s", got)
	}

	alpha := str(find(t, regs, "aws:iam/rolePolicy:RolePolicy", "c1-ack-project-alpha-policy"), "policy")
	for _, w := range []string{
		`"kms:ListAliases"`,
		`"kms:CreateAlias", "kms:UpdateAlias", "kms:DeleteAlias"`,
		`:alias/*-alpha-*"`,
	} {
		if !strings.Contains(alpha, w) {
			t.Errorf("KMS alias grant lacks %s: %s", w, alpha)
		}
	}

	if strings.Contains(alpha, `alias/*"`) {
		t.Errorf("alias grant is not project-scoped: %s", alpha)
	}
}

func TestInputsAreRefusedBeforeAnythingIsRegistered(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		o.Boundary = ""
		_, err := ackfactory.IAM(ctx, ackfactory.Cluster{}, o, false)
		return err
	})
	if err == nil {
		t.Fatal("empty cluster and boundary were accepted")
	}

	for _, want := range []string{"Name is empty", "AccountID is empty", "Region is empty", "Boundary is empty"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not report %q", err, want)
		}
	}

	if got := names(regs); len(got) != 0 {
		t.Errorf("registered %q before refusing", got)
	}
}

func TestThePartitionIsAnInput(t *testing.T) {
	c := cluster
	c.Partition = "part2"

	regs, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		_, err := ackfactory.IAM(ctx, c, o, false)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	role := find(t, regs, "aws:iam/role:Role", "c1-ack-iam-role")
	if got := str(role, "permissionsBoundary"); got != "arn:part2:iam::acct-example:policy/boundary" {
		t.Errorf("boundary %q", got)
	}
}

func TestTheDefaultPartitionIsTheCommercialOne(t *testing.T) {
	c := cluster
	c.Partition = ""

	if got, want := c.ARN(), "arn:"+ackfactory.DefaultPartition+":eks:eu-central-1:acct-example:cluster/c1"; got != want {
		t.Errorf("cluster ARN %q, want %q", got, want)
	}
}

func TestProjectRolesCanForbidRolesThePlatformMints(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
		return ackfactory.ProjectRoles(ctx, cluster,
			ackfactory.ProjectRolesOptions{Boundary: "deploy", ForbiddenRoles: []string{"c1-archive-*"}},
			[]ackfactory.ProjectRole{{Name: "alpha"}})
	})
	if err != nil {
		t.Fatal(err)
	}

	got := str(find(t, regs, "aws:iam/rolePolicy:RolePolicy", "c1-ack-project-alpha-policy"), "policy")
	for _, want := range []string{`"Effect": "Deny"`, `"iam:*"`, `arn:part:iam::acct-example:role/c1-archive-*`} {
		if !strings.Contains(got, want) {
			t.Errorf("policy lacks %s: %s", want, got)
		}
	}

	// And with none, the allow-only document is untouched.
	plain, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
		return ackfactory.ProjectRoles(ctx, cluster, ackfactory.ProjectRolesOptions{Boundary: "deploy"},
			[]ackfactory.ProjectRole{{Name: "alpha"}})
	})
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(str(find(t, plain, "aws:iam/rolePolicy:RolePolicy", "c1-ack-project-alpha-policy"), "policy"), "DenyPlatformMintedRoles") {
		t.Error("a policy with no forbidden roles carries the forbidden-roles deny")
	}
}

var update = flag.Bool("update", false, "rewrite testdata/trust-*.json")

// golden compares a trust policy with testdata/trust-<name>.json, byte for
// byte: the provider compares the string, so any change to it is an update
// of the live role.
func golden(t *testing.T, name, got string) {
	t.Helper()
	goldenFile(t, "trust-"+name, got)
}

// goldenFile compares a document with testdata/<file>.json, byte for byte.
func goldenFile(t *testing.T, file, got string) {
	t.Helper()

	path := filepath.Join("testdata", file+".json")
	if *update {
		if err := os.WriteFile(path, []byte(got+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if got != strings.TrimSuffix(string(want), "\n") {
		t.Errorf("%s differs (run with -update and review):\n got: %s\nwant: %s", path, got, want)
	}
}

// trustConditions returns the StringEquals and ArnEquals conditions of a
// single-statement trust policy.
func trustConditions(t *testing.T, doc string) (stringEquals, arnEquals map[string]any) {
	t.Helper()

	var policy struct {
		Statement []struct {
			Condition map[string]map[string]any
		}
	}

	if err := json.Unmarshal([]byte(doc), &policy); err != nil {
		t.Fatalf("trust policy is not JSON: %v: %s", err, doc)
	}

	if len(policy.Statement) != 1 {
		t.Fatalf("trust policy has %d statements, want 1: %s", len(policy.Statement), doc)
	}

	c := policy.Statement[0].Condition

	return c["StringEquals"], c["ArnEquals"]
}

// The controller roles trust only their own controller's service account:
// without the namespace and service-account conditions, any Pod Identity
// association in the cluster could name the role, and the EKS controller may
// pass every role named after the cluster.
func TestIAMAndEKSTrustOnlyTheirControllerServiceAccount(t *testing.T) {
	for _, tc := range []struct {
		name   string
		deploy func(*pulumi.Context, ackfactory.Options) error
	}{
		{"iam", func(ctx *pulumi.Context, o ackfactory.Options) error {
			_, err := ackfactory.IAM(ctx, cluster, o, true)
			return err
		}},
		{"eks", func(ctx *pulumi.Context, o ackfactory.Options) error {
			_, err := ackfactory.EKS(ctx, cluster, o)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			regs, err := run(t, tc.deploy)
			if err != nil {
				t.Fatal(err)
			}

			ns, sa := "ack-"+tc.name, "ack-"+tc.name+"-controller"
			trust := str(find(t, regs, "aws:iam/role:Role", "c1-ack-"+tc.name+"-role"), "assumeRolePolicy")

			stringEquals, arnEquals := trustConditions(t, trust)
			for k, want := range map[string]string{
				"aws:SourceAccount":                         "acct-example",
				"aws:RequestTag/kubernetes-namespace":       ns,
				"aws:RequestTag/kubernetes-service-account": sa,
			} {
				if got := stringEquals[k]; got != want {
					t.Errorf("StringEquals %s = %v, want %q: %s", k, got, want, trust)
				}
			}

			if got, want := arnEquals["aws:SourceArn"], cluster.ARN(); got != want {
				t.Errorf("ArnEquals aws:SourceArn = %v, want %q: %s", got, want, trust)
			}

			// The association binds the same pair the trust names.
			assoc := find(t, regs, "aws:eks/podIdentityAssociation:PodIdentityAssociation", "ack-"+tc.name+"-c1-assoc")
			if got := str(assoc, "namespace"); got != ns {
				t.Errorf("association namespace %q, want %q", got, ns)
			}

			if got := str(assoc, "serviceAccount"); got != sa {
				t.Errorf("association service account %q, want %q", got, sa)
			}

			golden(t, tc.name, trust)
		})
	}
}

// The service controllers' trust documents are pinned: they already carried
// the namespace and service-account conditions, and a re-rendered string is
// an update of every live role.
func TestServicesTrustIsUnchanged(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		return ackfactory.Services(ctx, cluster, ackfactory.ServicesOptions{Options: o, Lookup: lookup{}})
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, s := range []string{"s3", "kms", "dynamodb"} {
		golden(t, s, str(find(t, regs, "aws:iam/role:Role", "ack-svc/c1-ack-"+s+"/role"), "assumeRolePolicy"))
	}
}

// projectPolicyOf deploys one project role under the options and returns its
// identity policy.
func projectPolicyOf(t *testing.T, o ackfactory.ProjectRolesOptions) string {
	t.Helper()

	regs, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
		return ackfactory.ProjectRoles(ctx, cluster, o, []ackfactory.ProjectRole{{Name: "alpha"}})
	})
	if err != nil {
		t.Fatal(err)
	}

	return str(find(t, regs, "aws:iam/rolePolicy:RolePolicy", "c1-ack-project-alpha-policy"), "policy")
}

type statement struct {
	Sid       string
	Effect    string
	Action    any
	Resource  any
	Condition map[string]map[string]any
}

func statements(t *testing.T, doc string) map[string]statement {
	t.Helper()

	var policy struct{ Statement []statement }
	if err := json.Unmarshal([]byte(doc), &policy); err != nil {
		t.Fatalf("policy is not JSON: %v: %s", err, doc)
	}

	out := map[string]statement{}

	for _, s := range policy.Statement {
		if _, dup := out[s.Sid]; dup {
			t.Fatalf("two statements named %q", s.Sid)
		}

		out[s.Sid] = s
	}

	return out
}

// actions flattens a statement's Action to a set.
func actions(s statement) map[string]bool {
	out := map[string]bool{}

	switch a := s.Action.(type) {
	case string:
		out[a] = true
	case []any:
		for _, v := range a {
			out[v.(string)] = true
		}
	}

	return out
}

// A key has no tag before it exists, so a grant under aws:ResourceTag/project
// can never allow kms:CreateKey: the builder needs its own grant, under the
// tag the request sets.
func TestProjectRolesMayCreateAKeyTaggedWithTheirProject(t *testing.T) {
	doc := projectPolicyOf(t, ackfactory.ProjectRolesOptions{Boundary: "deploy"})
	st := statements(t, doc)

	create, ok := st["KMSCreateKeyWithProjectTag"]
	if !ok {
		t.Fatalf("no key creation grant: %s", doc)
	}

	if create.Effect != "Allow" || !actions(create)["kms:CreateKey"] || !actions(create)["kms:TagResource"] {
		t.Errorf("creation grant is %+v", create)
	}

	if got := create.Condition["StringEquals"]["aws:RequestTag/project"]; got != "alpha" {
		t.Errorf("creation is not tied to the project tag of the request: %v", create.Condition)
	}

	if _, ok := create.Condition["StringEquals"]["aws:ResourceTag/project"]; ok {
		t.Errorf("a resource tag condition can never allow CreateKey: %v", create.Condition)
	}

	// The tagging grant must not let a project claim another project's key.
	deny := st["DenyRetagForeignKeys"]
	if deny.Effect != "Deny" || !actions(deny)["kms:TagResource"] || !actions(deny)["kms:UntagResource"] {
		t.Fatalf("no deny of re-tagging another project's key: %+v", deny)
	}

	if got := deny.Condition["StringNotEquals"]["aws:ResourceTag/project"]; got != "alpha" {
		t.Errorf("deny is not scoped to the project: %v", deny.Condition)
	}

	if got := deny.Condition["Null"]["aws:ResourceTag/project"]; got != "false" {
		t.Errorf("deny must skip a key with no project tag (creation): %v", deny.Condition)
	}
}

// assertNoClaimOfUntaggedKeys checks the deny that keeps a role from tagging an
// existing key that has no project tag (and so from reaching it through the
// grant on keys that carry the tag), and that key creation is still allowed.
func assertNoClaimOfUntaggedKeys(t *testing.T, st map[string]statement) {
	t.Helper()

	deny, ok := st["DenyClaimUntaggedKeys"]
	if !ok {
		t.Fatal("no deny of tagging a key that has no project tag")
	}

	if deny.Effect != "Deny" || !actions(deny)["kms:TagResource"] || !actions(deny)["kms:UntagResource"] {
		t.Errorf("deny is %+v", deny)
	}

	if len(deny.Condition) != 1 || len(deny.Condition["Null"]) != 1 || deny.Condition["Null"]["aws:ResourceTag/project"] != "true" {
		t.Errorf("deny condition is %v, want exactly Null aws:ResourceTag/project=true", deny.Condition)
	}

	// The tags of kms:CreateKey are checked against "*", where the key has no
	// tag: the deny must name key ARNs only, or it refuses every first key.
	if r, _ := deny.Resource.(string); r != "arn:part:kms:*:*:key/*" {
		t.Errorf("deny resource is %v, want the key ARNs only", deny.Resource)
	}

	// Creation still works: the Allow on kms:CreateKey with the project tag of
	// the request is there, and the new deny does not name kms:CreateKey.
	if actions(deny)["kms:CreateKey"] {
		t.Error("the deny names kms:CreateKey")
	}

	create := st["KMSCreateKeyWithProjectTag"]
	if create.Effect != "Allow" || !actions(create)["kms:CreateKey"] || !actions(create)["kms:TagResource"] || create.Resource != "*" {
		t.Errorf("key creation grant is %+v", create)
	}
}

func TestProjectPolicyDeniesClaimingAnUntaggedKey(t *testing.T) {
	for name, o := range map[string]ackfactory.ProjectRolesOptions{
		"default": {Boundary: "deploy"},
		"tighten": {Boundary: "deploy", Tighten: true},
	} {
		t.Run(name, func(t *testing.T) {
			assertNoClaimOfUntaggedKeys(t, statements(t, projectPolicyOf(t, o)))
		})
	}
}

func TestEmployeePolicyDeniesClaimingAnUntaggedKey(t *testing.T) {
	policy, _ := employeePolicyOf(t, employeeOptions())
	assertNoClaimOfUntaggedKeys(t, statements(t, policy))
}

// With no option set, the policy keeps every grant earlier releases rendered.
func TestProjectPolicyDefaultKeepsEveryEarlierGrant(t *testing.T) {
	doc := projectPolicyOf(t, ackfactory.ProjectRolesOptions{Boundary: "deploy"})
	st := statements(t, doc)

	for _, sid := range []string{
		"IAMRead", "IAMWriteProjectPrefixed", "S3AccountReads", "S3ProjectPrefixed", "KMSByProjectTag",
		"KMSAliasList", "KMSAliasByProjectName", "DynamoDBAccountReads", "DynamoDBProjectPrefixed", "SSMByProjectPrefix",
	} {
		if _, ok := st[sid]; !ok {
			t.Errorf("default policy lost %s", sid)
		}
	}

	if !actions(st["KMSByProjectTag"])["kms:*"] {
		t.Errorf("default KMS grant is not kms:*: %+v", st["KMSByProjectTag"])
	}

	for _, sid := range []string{"DenyOtherBoundary", "DenyRetagProject", "DenyTouchOwnRole", "AllowPodIdentityAssociations", "DenyKeyPolicyGrantsAndRetirement"} {
		if _, ok := st[sid]; ok {
			t.Errorf("default policy carries the opt-in statement %s", sid)
		}
	}

	goldenFile(t, "policy-project-default", doc)
}

func TestProjectPolicyDropSSMAndDynamoDBAreOptIn(t *testing.T) {
	for _, tc := range []struct {
		name          string
		o             ackfactory.ProjectRolesOptions
		ssm, dynamodb bool
	}{
		{"ssm", ackfactory.ProjectRolesOptions{Boundary: "deploy", DropSSM: true}, false, true},
		{"dynamodb", ackfactory.ProjectRolesOptions{Boundary: "deploy", DropDynamoDB: true}, true, false},
		{"tighten", ackfactory.ProjectRolesOptions{Boundary: "deploy", Tighten: true}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := projectPolicyOf(t, tc.o)

			if got := strings.Contains(doc, "ssm:"); got != tc.ssm {
				t.Errorf("ssm grant present = %v, want %v", got, tc.ssm)
			}

			if got := strings.Contains(doc, "dynamodb:"); got != tc.dynamodb {
				t.Errorf("dynamodb grant present = %v, want %v", got, tc.dynamodb)
			}
		})
	}
}

// Key policy, grants and retirement are the platform's, not a project's.
func TestProjectPolicyRestrictKMSDropsKeyPolicyGrantsAndRetirement(t *testing.T) {
	doc := projectPolicyOf(t, ackfactory.ProjectRolesOptions{Boundary: "deploy", RestrictKMS: true})
	st := statements(t, doc)

	if _, ok := st["KMSByProjectTag"]; ok {
		t.Error("the kms:* grant is still there")
	}

	manage := st["KMSManageByProjectTag"]
	if manage.Effect != "Allow" || manage.Condition["StringEquals"]["aws:ResourceTag/project"] != "alpha" {
		t.Fatalf("management grant is %+v", manage)
	}

	for a := range actions(manage) {
		if strings.HasSuffix(a, "*") {
			t.Errorf("management grant has a wildcard action %s", a)
		}
	}

	for _, a := range []string{"kms:PutKeyPolicy", "kms:CreateGrant", "kms:RetireGrant", "kms:ScheduleKeyDeletion"} {
		if actions(manage)[a] {
			t.Errorf("management grant allows %s", a)
		}

		if deny := st["DenyKeyPolicyGrantsAndRetirement"]; deny.Effect != "Deny" || !actions(deny)[a] {
			t.Errorf("no explicit deny of %s: %+v", a, deny)
		}
	}

	if !actions(st["KMSCreateKeyWithProjectTag"])["kms:CreateKey"] {
		t.Error("restricting KMS must keep the key creation grant")
	}

	if !actions(st["KMSAliasList"])["kms:ListKeys"] {
		t.Errorf("key list missing: %+v", st["KMSAliasList"])
	}
}

func TestProjectPolicyProtectTagsDeniesRetaggingAndTouchingTheRole(t *testing.T) {
	doc := projectPolicyOf(t, ackfactory.ProjectRolesOptions{Boundary: "deploy", ProtectTags: true})
	st := statements(t, doc)

	for key, want := range map[string]string{"DenyRetagProject": "alpha", "DenyRetagCluster": "c1"} {
		deny := st[key]
		if deny.Effect != "Deny" || !actions(deny)["iam:CreateRole"] || !actions(deny)["iam:TagRole"] || !actions(deny)["kms:TagResource"] {
			t.Fatalf("%s is %+v", key, deny)
		}

		tag := "aws:RequestTag/" + strings.ToLower(strings.TrimPrefix(key, "DenyRetag"))
		if got := deny.Condition["StringNotEquals"][tag]; got != want {
			t.Errorf("%s: %s must equal %q, is %v", key, tag, want, got)
		}

		if got := deny.Condition["Null"][tag]; got != "false" {
			t.Errorf("%s: an absent tag must not be denied (a request that does not set it), Null is %v", key, got)
		}
	}

	untag := st["DenyUntagProjectOrCluster"]
	if untag.Effect != "Deny" || !actions(untag)["iam:UntagRole"] || !actions(untag)["kms:UntagResource"] {
		t.Fatalf("untag guard is %+v", untag)
	}

	keys, _ := untag.Condition["ForAnyValue:StringEquals"]["aws:TagKeys"].([]any)
	if len(keys) != 2 || keys[0] != "project" || keys[1] != "cluster" {
		t.Errorf("untag guard names the wrong keys: %v", untag.Condition)
	}

	own := st["DenyTouchOwnRole"]
	if own.Effect != "Deny" || own.Resource != "arn:part:iam::acct-example:role/c1-ack-project-alpha" {
		t.Errorf("own-role guard is %+v", own)
	}

	for _, a := range []string{"iam:TagRole", "iam:UntagRole", "iam:PutRolePolicy", "iam:PutRolePermissionsBoundary"} {
		if !actions(own)[a] {
			t.Errorf("own-role guard lacks %s", a)
		}
	}
}

func TestProjectPolicyWorkloadBoundaryIsTheOnlyOneARoleMayCarry(t *testing.T) {
	doc := projectPolicyOf(t, ackfactory.ProjectRolesOptions{Boundary: "project-ack", WorkloadBoundary: "workload"})
	deny := statements(t, doc)["DenyOtherBoundary"]

	if deny.Effect != "Deny" || !actions(deny)["iam:CreateRole"] || !actions(deny)["iam:PutRolePermissionsBoundary"] {
		t.Fatalf("boundary guard is %+v", deny)
	}

	if got := deny.Condition["StringNotEquals"]["iam:PermissionsBoundary"]; got != "arn:part:iam::acct-example:policy/workload" {
		t.Errorf("guard names the boundary %v", got)
	}
}

func TestProjectPolicyPodIdentityIsScopedToTheClusterAndTheProjectsRoles(t *testing.T) {
	doc := projectPolicyOf(t, ackfactory.ProjectRolesOptions{Boundary: "deploy", PodIdentity: true})
	st := statements(t, doc)

	assoc := st["AllowPodIdentityAssociations"]
	if !actions(assoc)["eks:CreatePodIdentityAssociation"] {
		t.Fatalf("association grant is %+v", assoc)
	}

	res, _ := assoc.Resource.([]any)
	if len(res) != 2 || res[0] != cluster.ARN() || res[1] != "arn:part:eks:eu-central-1:acct-example:podidentityassociation/c1/*" {
		t.Errorf("association grant resources %v", assoc.Resource)
	}

	pass := st["AllowPassOwnRoleToPodIdentity"]
	if !actions(pass)["iam:PassRole"] || pass.Resource == nil {
		t.Fatalf("pass role grant is %+v", pass)
	}

	if got := pass.Condition["StringEqualsIfExists"]["iam:PassedToService"]; got != "pods.eks.amazonaws.com" {
		t.Errorf("pass role is not tied to Pod Identity: %v", pass.Condition)
	}

	if r, _ := pass.Resource.([]any); len(r) != 1 || r[0] != "arn:part:iam::acct-example:role/*alpha*" {
		t.Errorf("pass role resources %v", pass.Resource)
	}
}

func TestProjectPolicyTightenedGolden(t *testing.T) {
	doc := projectPolicyOf(t, ackfactory.ProjectRolesOptions{
		Boundary: "project-ack", WorkloadBoundary: "workload", Tighten: true, PodIdentity: true,
		ForbiddenRoles: []string{"c1-archive-*"},
	})

	goldenFile(t, "policy-project-tight", doc)
}

// The builder's own boundary is an input: gitops moves the roles to a new
// boundary by passing another name.
func TestProjectRolesTakeTheirBoundaryFromTheOptions(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
		return ackfactory.ProjectRoles(ctx, cluster, ackfactory.ProjectRolesOptions{Boundary: "project-ack"},
			[]ackfactory.ProjectRole{{Name: "alpha"}})
	})
	if err != nil {
		t.Fatal(err)
	}

	role := find(t, regs, "aws:iam/role:Role", "c1-ack-project-alpha")
	if got := str(role, "permissionsBoundary"); got != "arn:part:iam::acct-example:policy/project-ack" {
		t.Errorf("boundary %q", got)
	}
}

func TestProjectRolesTrustOnlyTheNamedControllers(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
		return ackfactory.ProjectRoles(ctx, cluster,
			ackfactory.ProjectRolesOptions{Boundary: "deploy", Controllers: append(ackfactory.DefaultProjectControllers(), "eks")},
			[]ackfactory.ProjectRole{{Name: "alpha"}})
	})
	if err != nil {
		t.Fatal(err)
	}

	trust := str(find(t, regs, "aws:iam/role:Role", "c1-ack-project-alpha"), "assumeRolePolicy")
	if !strings.Contains(trust, `"arn:part:iam::acct-example:role/c1-ack-eks"`) {
		t.Errorf("trust does not name the eks controller: %s", trust)
	}
}

// Each controller's role can carry its own boundary: IAM and EKS by the
// Options of their call, a service controller by Service.Boundary. Unset, a
// service controller keeps the boundary of the ServicesOptions.
func TestEachControllerCanCarryItsOwnBoundary(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		iamOpts, eksOpts := o, o
		iamOpts.Boundary, eksOpts.Boundary = "b-iam", "b-eks"

		if _, err := ackfactory.IAM(ctx, cluster, iamOpts, false); err != nil {
			return err
		}

		if _, err := ackfactory.EKS(ctx, cluster, eksOpts); err != nil {
			return err
		}

		svcs := ackfactory.DefaultServices()
		svcs[0].Boundary = "b-s3"
		svcs[1].Boundary = "b-kms"

		return ackfactory.Services(ctx, cluster, ackfactory.ServicesOptions{Options: o, Lookup: lookup{}, Services: svcs})
	})
	if err != nil {
		t.Fatal(err)
	}

	for role, want := range map[string]string{
		"c1-ack-iam-role":              "b-iam",
		"c1-ack-eks-role":              "b-eks",
		"ack-svc/c1-ack-s3/role":       "b-s3",
		"ack-svc/c1-ack-kms/role":      "b-kms",
		"ack-svc/c1-ack-dynamodb/role": "boundary", // not set: the ServicesOptions' own
	} {
		got := str(find(t, regs, "aws:iam/role:Role", role), "permissionsBoundary")
		if got != "arn:part:iam::acct-example:policy/"+want {
			t.Errorf("%s: boundary %q, want policy/%s", role, got, want)
		}
	}
}

// Nothing set, every service controller's role carries the one boundary of
// the ServicesOptions, as before the field existed.
func TestServicesWithoutABoundaryKeepTheSharedOne(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		return ackfactory.Services(ctx, cluster, ackfactory.ServicesOptions{Options: o, Lookup: lookup{}})
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, s := range []string{"s3", "kms", "dynamodb"} {
		got := str(find(t, regs, "aws:iam/role:Role", "ack-svc/c1-ack-"+s+"/role"), "permissionsBoundary")
		if got != "arn:part:iam::acct-example:policy/boundary" {
			t.Errorf("%s: boundary %q", s, got)
		}
	}
}

// policyStatements returns the statements of the only policy document the
// program asked the provider to render, keyed by Sid, each as its actions and
// resources.
func policyStatements(t *testing.T, rec *recorder) map[string]struct{ Actions, Resources []string } {
	t.Helper()

	if len(rec.calls) != 1 {
		t.Fatalf("%d policy documents rendered, want 1", len(rec.calls))
	}

	list := func(v resource.PropertyValue) []string {
		var out []string
		for _, e := range v.ArrayValue() {
			out = append(out, e.StringValue())
		}

		return out
	}

	out := map[string]struct{ Actions, Resources []string }{}

	for _, st := range rec.calls[0]["statements"].ArrayValue() {
		m := st.ObjectValue()
		out[m["sid"].StringValue()] = struct{ Actions, Resources []string }{list(m["actions"]), list(m["resources"])}
	}

	return out
}

func TestEKSDefaultPolicyIsUnchanged(t *testing.T) {
	rec, err := runRecorded(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		_, err := ackfactory.EKS(ctx, cluster, o)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	st := policyStatements(t, rec)
	if len(st) != 2 {
		t.Fatalf("statements %v", st)
	}

	if got := st["IAMForPodIdentity"].Resources; !slices.Equal(got, []string{"arn:part:iam::acct-example:role/c1-*"}) {
		t.Errorf("PassRole scope %q", got)
	}

	if _, ok := st["AssumeProjectRoles"]; ok {
		t.Error("the default EKS policy assumes project roles")
	}
}

// With IAMRoleSelector on, the EKS controller acts as each namespace's project
// role, so it must be able to assume them.
func TestEKSWithProjectAssumeAndNarrowedRoles(t *testing.T) {
	rec, err := runRecorded(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		_, err := ackfactory.EKSWith(ctx, cluster, o, ackfactory.EKSOptions{
			ProjectAssume: true,
			RoleNames:     []string{"*-pg-*", "*-tenant-test-*"},
		})

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	st := policyStatements(t, rec)

	assume := st["AssumeProjectRoles"]
	if !slices.Equal(assume.Actions, []string{"sts:AssumeRole", "sts:TagSession"}) ||
		!slices.Equal(assume.Resources, []string{
			"arn:part:iam::acct-example:role/c1-ack-project-*",
			"arn:part:iam::acct-example:role/c1-*.ack-project",
		}) {
		t.Errorf("project assume statement %+v", assume)
	}

	want := []string{"arn:part:iam::acct-example:role/*-pg-*", "arn:part:iam::acct-example:role/*-tenant-test-*"}
	if got := st["IAMForPodIdentity"].Resources; !slices.Equal(got, want) {
		t.Errorf("PassRole scope %q, want %q", got, want)
	}
}

func TestEKSWithRefusesWhatEKSRefuses(t *testing.T) {
	_, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		o.Boundary = ""
		_, err := ackfactory.EKSWith(ctx, cluster, o, ackfactory.EKSOptions{ProjectAssume: true})

		return err
	})
	if err == nil || !strings.Contains(err.Error(), "Boundary is empty") {
		t.Fatalf("got %v", err)
	}
}

func employeeOptions() ackfactory.EmployeeRolesOptions {
	return ackfactory.EmployeeRolesOptions{Boundary: "project-ack", WorkloadBoundary: "workload", BucketPrefix: "acme-"}
}

func employeePolicyOf(t *testing.T, o ackfactory.EmployeeRolesOptions) (string, []registration) {
	t.Helper()

	regs, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
		return ackfactory.EmployeeRoles(ctx, cluster, o, []ackfactory.EmployeeSandbox{{Name: "emp-alice"}, {Name: "emp-bob"}})
	})
	if err != nil {
		t.Fatal(err)
	}

	return str(find(t, regs, "aws:iam/rolePolicy:RolePolicy", "c1-ack-project-emp-alice-policy"), "policy"), regs
}

func TestEmployeeRolesAreOneBuilderPerSandboxKeyedOnItsOwnTags(t *testing.T) {
	policy, regs := employeePolicyOf(t, employeeOptions())

	want := []string{
		"aws:iam/role:Role c1-ack-project-emp-alice",
		"aws:iam/role:Role c1-ack-project-emp-bob",
		"aws:iam/rolePolicy:RolePolicy c1-ack-project-emp-alice-policy",
		"aws:iam/rolePolicy:RolePolicy c1-ack-project-emp-bob-policy",
	}
	if got := names(regs); !slices.Equal(got, want) {
		t.Fatalf("resources differ.\n got: %q\nwant: %q", got, want)
	}

	role := find(t, regs, "aws:iam/role:Role", "c1-ack-project-emp-alice")
	if got := str(role, "name"); got != "c1-ack-project-emp-alice" {
		t.Errorf("role name %q", got)
	}

	if got := str(role, "permissionsBoundary"); got != "arn:part:iam::acct-example:policy/project-ack" {
		t.Errorf("builder boundary %q", got)
	}

	tags := role.inputs["tags"].ObjectValue()
	if tags["project"].StringValue() != "emp-alice" || tags["cluster"].StringValue() != "c1" {
		t.Errorf("tags %v", tags)
	}

	trust := str(role, "assumeRolePolicy")
	for _, ctl := range []string{"iam", "s3", "kms", "dynamodb"} {
		if !strings.Contains(trust, `"arn:part:iam::acct-example:role/c1-ack-`+ctl+`"`) {
			t.Errorf("trust does not name the %s controller: %s", ctl, trust)
		}
	}

	// One document serves every sandbox: nothing in it names one.
	if bob := str(find(t, regs, "aws:iam/rolePolicy:RolePolicy", "c1-ack-project-emp-bob-policy"), "policy"); bob != policy {
		t.Error("the policy differs between sandboxes")
	}

	if strings.Contains(policy, "emp-") {
		t.Errorf("the policy names a sandbox: %s", policy)
	}

	goldenFile(t, "policy-employee", policy)
}

func TestEmployeePolicyDelegatesOnlyTheWorkloadBoundary(t *testing.T) {
	policy, _ := employeePolicyOf(t, employeeOptions())
	st := statements(t, policy)

	create := st["AllowCreateWorkloadRole"]
	if create.Effect != "Allow" || !actions(create)["iam:CreateRole"] {
		t.Fatalf("create grant is %+v", create)
	}

	eq := create.Condition["StringEquals"]
	if eq["iam:PermissionsBoundary"] != "arn:part:iam::acct-example:policy/workload" ||
		eq["aws:RequestTag/project"] != "${aws:PrincipalTag/project}" ||
		eq["aws:RequestTag/cluster"] != "${aws:PrincipalTag/cluster}" {
		t.Errorf("create conditions %v", create.Condition)
	}

	if r, _ := create.Resource.(string); r != "arn:part:iam::acct-example:role/${aws:PrincipalTag/cluster}-${aws:PrincipalTag/project}.*" {
		t.Errorf("create resource %v", create.Resource)
	}

	deny := st["DenyOtherBoundary"]
	if deny.Effect != "Deny" || !actions(deny)["iam:CreateRole"] || !actions(deny)["iam:PutRolePermissionsBoundary"] {
		t.Fatalf("boundary guard is %+v", deny)
	}

	if got := deny.Condition["StringNotEquals"]["iam:PermissionsBoundary"]; got != "arn:part:iam::acct-example:policy/workload" {
		t.Errorf("guard names %v", got)
	}

	// Only the project's own policies can be attached, never an AWS-managed one.
	attach := st["AllowAttachOwnPolicy"]
	if got := attach.Condition["ArnLike"]["iam:PolicyARN"]; got != "arn:part:iam::acct-example:policy/${aws:PrincipalTag/cluster}-${aws:PrincipalTag/project}.*" {
		t.Errorf("attach is scoped to %v", got)
	}
}

func TestEmployeePolicyHasNoObjectAccessSSMDynamoDBKeyPolicyOrRetirement(t *testing.T) {
	policy, _ := employeePolicyOf(t, employeeOptions())
	st := statements(t, policy)

	for sid, s := range st {
		if s.Effect != "Allow" {
			continue
		}

		for a := range actions(s) {
			switch {
			case strings.HasPrefix(a, "ssm:"), strings.HasPrefix(a, "dynamodb:"), strings.HasSuffix(a, ":*"),
				a == "s3:GetObject", a == "s3:PutObject", a == "s3:DeleteObject",
				a == "kms:PutKeyPolicy", a == "kms:CreateGrant", a == "kms:ScheduleKeyDeletion", a == "kms:DisableKey":
				t.Errorf("%s allows %s", sid, a)
			}
		}
	}

	buckets := st["AllowOwnBucketAdmin"]
	if r, _ := buckets.Resource.(string); r != "arn:part:s3:::acme-${aws:PrincipalTag/cluster}-${aws:PrincipalTag/project}-*" {
		t.Errorf("bucket scope %v", buckets.Resource)
	}

	create := st["KMSCreateKeyWithProjectTag"]
	if !actions(create)["kms:CreateKey"] || create.Condition["StringEquals"]["aws:RequestTag/project"] != "${aws:PrincipalTag/project}" {
		t.Errorf("key creation is %+v", create)
	}

	for _, sid := range []string{
		"DenyKeyPolicyGrantsAndRetirement", "DenyRetagForeignKeys", "DenyRetagProject", "DenyRetagCluster",
		"DenyUntagProjectOrCluster", "DenyTouchOwnRole",
	} {
		if st[sid].Effect != "Deny" {
			t.Errorf("no deny %s", sid)
		}
	}

	ownRole := "arn:part:iam::acct-example:role/${aws:PrincipalTag/cluster}-ack-project-${aws:PrincipalTag/project}"
	if r, _ := st["DenyTouchOwnRole"].Resource.(string); r != ownRole {
		t.Errorf("own role %v", st["DenyTouchOwnRole"].Resource)
	}

	for _, sid := range []string{"AllowPodIdentityAssociations", "AllowPassOwnRoleToPodIdentity"} {
		if st[sid].Effect != "Allow" {
			t.Errorf("no grant %s", sid)
		}
	}
}

func TestEmployeeRolesRefuseWhatWouldMakeAnOpenBuilder(t *testing.T) {
	for _, tc := range []struct {
		name string
		o    func(*ackfactory.EmployeeRolesOptions)
		sbs  []string
		want string
	}{
		{"no boundary", func(o *ackfactory.EmployeeRolesOptions) { o.Boundary = "" }, []string{"emp-a"}, "Boundary is empty"},
		{"no workload boundary", func(o *ackfactory.EmployeeRolesOptions) { o.WorkloadBoundary = "" }, []string{"emp-a"}, "WorkloadBoundary is empty"},
		{"the builder's boundary is the workload's", func(o *ackfactory.EmployeeRolesOptions) {
			o.WorkloadBoundary = o.Boundary
		}, []string{"emp-a"}, "equals Boundary"},
		{"a name outside the prefix", func(*ackfactory.EmployeeRolesOptions) {}, []string{"shop"}, `must start with "emp-"`},
		{"only the prefix", func(*ackfactory.EmployeeRolesOptions) {}, []string{"emp-"}, `must start with "emp-"`},
		{"upper case", func(*ackfactory.EmployeeRolesOptions) {}, []string{"emp-Alice"}, `must start with "emp-"`},
		{"a wildcard", func(*ackfactory.EmployeeRolesOptions) {}, []string{"emp-*"}, `must start with "emp-"`},
		{"another prefix", func(o *ackfactory.EmployeeRolesOptions) { o.NamePrefix = "sbx-" }, []string{"emp-a"}, `must start with "sbx-"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := employeeOptions()
			tc.o(&o)

			var sbs []ackfactory.EmployeeSandbox
			for _, n := range tc.sbs {
				sbs = append(sbs, ackfactory.EmployeeSandbox{Name: n})
			}

			regs, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
				return ackfactory.EmployeeRoles(ctx, cluster, o, sbs)
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error with %q", err, tc.want)
			}

			if got := names(regs); len(got) != 0 {
				t.Errorf("registered %q before refusing", got)
			}
		})
	}
}

func TestEmployeeRolesTakeAnotherPrefixAndControllers(t *testing.T) {
	o := employeeOptions()
	o.NamePrefix = "sbx-"
	o.Controllers = []string{"iam", "eks"}

	regs, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
		return ackfactory.EmployeeRoles(ctx, cluster, o, []ackfactory.EmployeeSandbox{{Name: "sbx-a"}})
	})
	if err != nil {
		t.Fatal(err)
	}

	trust := str(find(t, regs, "aws:iam/role:Role", "c1-ack-project-sbx-a"), "assumeRolePolicy")
	if !strings.Contains(trust, `role/c1-ack-eks"`) || strings.Contains(trust, `role/c1-ack-s3"`) {
		t.Errorf("trust %s", trust)
	}
}

// iamMatch reports whether an IAM resource pattern (only "*" is a wildcard here)
// matches the string.
func iamMatch(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}

	if !strings.HasPrefix(s, parts[0]) {
		return false
	}

	s = s[len(parts[0]):]

	for _, mid := range parts[1 : len(parts)-1] {
		i := strings.Index(s, mid)
		if i < 0 {
			return false
		}

		s = s[i+len(mid):]
	}

	return strings.HasSuffix(s, parts[len(parts)-1])
}

func resources(t *testing.T, st statement) []string {
	t.Helper()

	switch r := st.Resource.(type) {
	case string:
		return []string{r}
	case []any:
		var out []string
		for _, x := range r {
			out = append(out, x.(string))
		}

		return out
	}

	t.Fatalf("statement %s has resources %v", st.Sid, st.Resource)

	return nil
}

func matchesAny(t *testing.T, st statement, arn string) bool {
	t.Helper()

	for _, p := range resources(t, st) {
		if iamMatch(p, arn) {
			return true
		}
	}

	return false
}

func wholeNamesPolicy(t *testing.T, o ackfactory.ProjectRolesOptions, p ackfactory.ProjectRole) string {
	t.Helper()

	o.Boundary = "deploy"
	o.WholeNames = true

	regs, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
		return ackfactory.ProjectRoles(ctx, cluster, o, []ackfactory.ProjectRole{p})
	})
	if err != nil {
		t.Fatal(err)
	}

	return str(find(t, regs, "aws:iam/rolePolicy:RolePolicy", "c1-ack-project-"+p.Name+"-policy"), "policy")
}

// The default policy matches every name that contains the project's, so the
// project "alpha" reaches the resources of "alpha-beta" and the platform's and
// release roles that carry the name. WholeNames binds it to the project's own
// names.
func TestProjectPolicyWholeNamesDoNotReachOtherProjectsOrThePlatform(t *testing.T) {
	const acct = "arn:part:iam::acct-example:"

	foreign := map[string][]string{
		"IAMWriteProjectPrefixed": {
			acct + "role/c1-alpha-beta.x", acct + "role/c1-ack-project-alpha", acct + "role/c1-pg-backup-alpha",
			acct + "role/release-alpha-codeartifact", acct + "role/c1-beta-alpha.x", acct + "role/c1-alphabet.x",
			acct + "policy/c1-stable-alpha-charts-read", acct + "instance-profile/c1-beta-alpha.x",
		},
		"S3ProjectPrefixed": {
			"arn:part:s3:::acme-c1-beta-alpha-x", "arn:part:s3:::acme-c1-alphabet-x",
			"arn:part:s3:::acme-c2-alpha-x", "arn:part:s3:::alpha-legacy",
		},
		"DynamoDBProjectPrefixed": {"arn:part:dynamodb:*:acct-example:table/c1-alpha-beta.t", "arn:part:dynamodb:*:acct-example:table/beta-alpha"},
		"KMSAliasByProjectName":   {"arn:part:kms:*:acct-example:alias/alpha-legacy-vault", "arn:part:kms:*:acct-example:alias/c1-beta-alpha-x"},
	}

	own := map[string][]string{
		"IAMWriteProjectPrefixed": {acct + "role/c1-alpha.x", acct + "role/c1-alpha.vault", acct + "policy/c1-alpha.x", acct + "instance-profile/c1-alpha.x"},
		"S3ProjectPrefixed":       {"arn:part:s3:::acme-c1-alpha-x", "arn:part:s3:::acme-c1-alpha-x/key"},
		"DynamoDBProjectPrefixed": {"arn:part:dynamodb:*:acct-example:table/c1-alpha.t", "arn:part:dynamodb:*:acct-example:table/c1-alpha.t/index/i"},
		"KMSAliasByProjectName":   {"arn:part:kms:*:acct-example:alias/c1-alpha-vault"},
	}

	// The default policy is the substring: it must reach what the test calls
	// foreign, or this test proves nothing.
	def := statements(t, projectPolicyOf(t, ackfactory.ProjectRolesOptions{Boundary: "deploy", PodIdentity: true}))
	if !matchesAny(t, def["IAMWriteProjectPrefixed"], acct+"role/release-alpha-codeartifact") {
		t.Fatal("the default policy no longer matches by substring: the test's premise is gone")
	}

	st := statements(t, wholeNamesPolicy(t, ackfactory.ProjectRolesOptions{BucketPrefix: "acme-", PodIdentity: true}, ackfactory.ProjectRole{Name: "alpha"}))

	for sid, arns := range foreign {
		for _, arn := range arns {
			if matchesAny(t, st[sid], arn) {
				t.Errorf("%s matches %s, another project's or the platform's", sid, arn)
			}
		}
	}

	for sid, arns := range own {
		for _, arn := range arns {
			if !matchesAny(t, st[sid], arn) {
				t.Errorf("%s does not match %s, the project's own", sid, arn)
			}
		}
	}

	pass := st["AllowPassOwnRoleToPodIdentity"]
	if !matchesAny(t, pass, acct+"role/c1-alpha.x") || matchesAny(t, pass, acct+"role/c1-beta-alpha.x") {
		t.Errorf("PassRole resources %v", st["AllowPassOwnRoleToPodIdentity"].Resource)
	}

	// The ceiling role itself is no longer one of the project's roles.
	if matchesAny(t, st["IAMWriteProjectPrefixed"], acct+"role/c1-ack-project-alpha") {
		t.Error("the project may write its own ceiling role")
	}
}

func TestProjectPolicyLegacyNamesAcceptTheSlugAndNothingElse(t *testing.T) {
	const acct = "arn:part:iam::acct-example:"

	st := statements(t, wholeNamesPolicy(t,
		ackfactory.ProjectRolesOptions{LegacyNames: true, BucketPrefix: "acme-"},
		ackfactory.ProjectRole{Name: "alpha", Slug: "al"}))

	for sid, arns := range map[string][]string{
		"IAMWriteProjectPrefixed": {acct + "role/c1-alpha.x", acct + "role/c1-al-alpha-x", acct + "policy/c1-al-x"},
		"S3ProjectPrefixed":       {"arn:part:s3:::acme-c1-alpha-x", "arn:part:s3:::acme-c1-al-x/key"},
		"KMSAliasByProjectName":   {"arn:part:kms:*:acct-example:alias/c1-al-vault", "arn:part:kms:*:acct-example:alias/c1-alpha-vault"},
	} {
		for _, arn := range arns {
			if !matchesAny(t, st[sid], arn) {
				t.Errorf("%s does not match the legacy name %s", sid, arn)
			}
		}
	}

	for sid, arns := range map[string][]string{
		"IAMWriteProjectPrefixed": {acct + "role/c1-beta-al-x", acct + "role/release-alpha-x", acct + "role/c1-pg-backup-alpha"},
		"S3ProjectPrefixed":       {"arn:part:s3:::acme-c1-beta-al-x", "arn:part:s3:::acme-c1-alp-x"},
	} {
		for _, arn := range arns {
			if matchesAny(t, st[sid], arn) {
				t.Errorf("%s matches %s", sid, arn)
			}
		}
	}
}

func TestProjectPolicyWholeNamesGolden(t *testing.T) {
	goldenFile(t, "policy-project-whole-names", wholeNamesPolicy(t, ackfactory.ProjectRolesOptions{
		WorkloadBoundary: "workload", Tighten: true, PodIdentity: true, LegacyNames: true, BucketPrefix: "acme-",
		ForbiddenRoles: []string{"c1-archive-*"},
	}, ackfactory.ProjectRole{Name: "alpha", Slug: "al"}))
}

func TestWholeNamesOptionsAreRefusedWhenTheyCannotWork(t *testing.T) {
	for name, tc := range map[string]struct {
		o ackfactory.ProjectRolesOptions
		p ackfactory.ProjectRole
	}{
		"legacy names without whole names":    {ackfactory.ProjectRolesOptions{Boundary: "deploy", LegacyNames: true}, ackfactory.ProjectRole{Name: "alpha"}},
		"a bucket prefix without whole names": {ackfactory.ProjectRolesOptions{Boundary: "deploy", BucketPrefix: "acme-"}, ackfactory.ProjectRole{Name: "alpha"}},
		"a wildcard in the prefix": {
			ackfactory.ProjectRolesOptions{Boundary: "deploy", WholeNames: true, BucketPrefix: "a*"},
			ackfactory.ProjectRole{Name: "alpha"},
		},
		"a dot in the name": {ackfactory.ProjectRolesOptions{Boundary: "deploy", WholeNames: true}, ackfactory.ProjectRole{Name: "al.pha"}},
		"a wildcard in the slug": {
			ackfactory.ProjectRolesOptions{Boundary: "deploy", WholeNames: true, LegacyNames: true},
			ackfactory.ProjectRole{Name: "alpha", Slug: "a*"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := run(t, func(ctx *pulumi.Context, _ ackfactory.Options) error {
				return ackfactory.ProjectRoles(ctx, cluster, tc.o, []ackfactory.ProjectRole{tc.p})
			})
			if err == nil {
				t.Fatal("want an error")
			}
		})
	}
}
