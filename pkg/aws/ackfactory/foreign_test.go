package ackfactory_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"

	"github.com/truvity/k8s/pkg/aws/ackfactory"
)

const foreignBuilder = "arn:part:iam::acct-customer:role/c1-acme-shop-eu.ack-project"

// A builder in another account is assumable by every controller, by its exact
// ARN, after the two own-account patterns.
func TestControllersMayAssumeAForeignBuilderByExactARN(t *testing.T) {
	c := cluster
	c.ForeignBuilders = []string{foreignBuilder}

	want := []string{
		"arn:part:iam::acct-example:role/c1-ack-project-*",
		"arn:part:iam::acct-example:role/c1-*.ack-project",
		foreignBuilder,
	}

	rec, err := runRecorded(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		_, err := ackfactory.IAM(ctx, c, o, true)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := policyStatements(t, rec)["AssumeProjectRoles"].Resources; !slices.Equal(got, want) {
		t.Errorf("IAM assume resources %q, want %q", got, want)
	}

	rec, err = runRecorded(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		_, err := ackfactory.EKSWith(ctx, c, o, ackfactory.EKSOptions{ProjectAssume: true})

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := policyStatements(t, rec)["AssumeProjectRoles"].Resources; !slices.Equal(got, want) {
		t.Errorf("EKS assume resources %q, want %q", got, want)
	}

	regs, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		return ackfactory.Services(ctx, c, ackfactory.ServicesOptions{Options: o, Lookup: lookup{}})
	})
	if err != nil {
		t.Fatal(err)
	}

	wantResource := `"Resource":["` + strings.Join(want, `","`) + `"]`

	for _, svc := range []string{"s3", "kms", "dynamodb"} {
		doc := str(find(t, regs, "aws:iam/policy:Policy", "ack-svc/c1-ack-"+svc+"/policy"), "policy")
		if !strings.Contains(doc, wantResource) {
			t.Errorf("%s policy assume list is not %s: %s", svc, wantResource, doc)
		}
	}
}

// With no foreign builder the service controllers' policy document is the one
// earlier releases rendered, byte for byte.
func TestServicePolicyWithoutForeignBuildersIsUnchanged(t *testing.T) {
	regs, err := run(t, func(ctx *pulumi.Context, o ackfactory.Options) error {
		return ackfactory.Services(ctx, cluster, ackfactory.ServicesOptions{Options: o, Lookup: lookup{}})
	})
	if err != nil {
		t.Fatal(err)
	}

	want := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"s3:*","Resource":"*"},` +
		`{"Sid":"AssumeProjectRoles","Effect":"Allow","Action":["sts:AssumeRole","sts:TagSession"],` +
		`"Resource":["arn:part:iam::acct-example:role/c1-ack-project-*","arn:part:iam::acct-example:role/c1-*.ack-project"]}]}`

	if got := str(find(t, regs, "aws:iam/policy:Policy", "ack-svc/c1-ack-s3/policy"), "policy"); got != want {
		t.Errorf("s3 policy changed:\n got: %s\nwant: %s", got, want)
	}
}

func TestForeignBuildersThatCannotBeABuilderOfTheClusterAreRefused(t *testing.T) {
	for name, arn := range map[string]string{
		"own account":      "arn:part:iam::acct-example:role/c1-acme-shop-eu.ack-project",
		"another cluster":  "arn:part:iam::acct-customer:role/c2-acme-shop-eu.ack-project",
		"not a builder":    "arn:part:iam::acct-customer:role/c1-acme-shop-eu.app",
		"bare suffix":      "arn:part:iam::acct-customer:role/c1-.ack-project",
		"bare prefix":      "arn:part:iam::acct-customer:role/c1-ack-project-",
		"wildcard":         "arn:part:iam::acct-customer:role/c1-*.ack-project",
		"wildcard account": "arn:part:iam::*:role/c1-acme-shop-eu.ack-project",
		"path":             "arn:part:iam::acct-customer:role/x/c1-acme-shop-eu.ack-project",
		"partition":        "arn:other:iam::acct-customer:role/c1-acme-shop-eu.ack-project",
		"not a role":       "arn:part:iam::acct-customer:policy/c1-acme-shop-eu.ack-project",
	} {
		t.Run(name, func(t *testing.T) {
			c := cluster
			c.ForeignBuilders = []string{arn}

			if err := c.Validate(); err == nil {
				t.Errorf("%s accepted", arn)
			}
		})
	}

	c := cluster
	c.ForeignBuilders = []string{foreignBuilder, foreignBuilder}

	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("a foreign builder listed twice: %v", err)
	}

	c.ForeignBuilders = []string{foreignBuilder, "arn:part:iam::acct-customer:role/c1-ack-project-shop"}
	if err := c.Validate(); err != nil {
		t.Errorf("both builder shapes refused: %v", err)
	}
}

// A builder made in a customer's account: its boundary and policy are that
// account's, its trust names the cluster account's controllers.
func TestProjectRolesInAnotherAccount(t *testing.T) {
	p := ackfactory.ProjectRole{Name: "shop", Vendor: "acme", Customer: "eu"}

	regs, err := projectRolesRun(t, ackfactory.ProjectRolesOptions{AccountID: "acct-customer", Tighten: true, WholeNames: true}, p)
	if err != nil {
		t.Fatal(err)
	}

	role := find(t, regs, "aws:iam/role:Role", "c1-acme-shop-eu.ack-project")

	if got, want := str(role, "permissionsBoundary"), "arn:part:iam::acct-customer:policy/deploy"; got != want {
		t.Errorf("boundary %s, want %s", got, want)
	}

	trust := str(role, "assumeRolePolicy")
	for _, w := range []string{
		`"AWS": "arn:part:iam::acct-example:root"`,
		`"arn:part:iam::acct-example:role/c1-ack-s3"`,
		`"arn:part:iam::acct-example:role/c1-ack-iam"`,
	} {
		if !strings.Contains(trust, w) {
			t.Errorf("trust lacks %s: %s", w, trust)
		}
	}

	if strings.Contains(trust, "acct-customer") {
		t.Errorf("trust names the customer's account: %s", trust)
	}

	policy := str(find(t, regs, "aws:iam/rolePolicy:RolePolicy", "c1-acme-shop-eu.ack-project-policy"), "policy")
	if !strings.Contains(policy, "arn:part:iam::acct-customer:role/c1-shop.") {
		t.Errorf("policy does not scope to the customer's account: %s", policy)
	}

	if strings.Contains(policy, "acct-example") {
		t.Errorf("policy names the cluster's account: %s", policy)
	}

	// The same builder in the cluster's account differs only by the account.
	same, err := projectRolesRun(t, ackfactory.ProjectRolesOptions{Tighten: true, WholeNames: true}, p)
	if err != nil {
		t.Fatal(err)
	}

	local := str(find(t, same, "aws:iam/rolePolicy:RolePolicy", "c1-acme-shop-eu.ack-project-policy"), "policy")
	if got := strings.ReplaceAll(policy, "acct-customer", "acct-example"); got != local {
		t.Errorf("the customer-account policy is not the local one with its account:\n got: %s\nwant: %s", got, local)
	}
}

func TestProjectRolesInAnotherAccountRefusePodIdentity(t *testing.T) {
	_, err := projectRolesRun(t, ackfactory.ProjectRolesOptions{AccountID: "acct-customer", PodIdentity: true},
		ackfactory.ProjectRole{Name: "shop", Vendor: "acme", Customer: "eu"})
	if err == nil || !strings.Contains(err.Error(), "PodIdentity") {
		t.Errorf("PodIdentity in another account: %v", err)
	}

	_, err = projectRolesRun(t, ackfactory.ProjectRolesOptions{AccountID: "acct-*"}, ackfactory.ProjectRole{Name: "shop"})
	if err == nil {
		t.Error("a wildcard AccountID accepted")
	}
}
