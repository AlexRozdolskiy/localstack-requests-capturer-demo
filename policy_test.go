package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseLine(t *testing.T) {
	line := `2022-07-12T10:12:03.250  INFO --- [   asgi_gw_0] localstack.request.aws     : AWS s3.PutObject => 404 (NoSuchBucket)`
	call, ok := ParseLine(line)
	if !ok {
		t.Fatal("expected a match")
	}
	if call.Service != "s3" || call.Operation != "PutObject" || call.Status != "404" || call.Action != "s3:PutObject" {
		t.Fatalf("parsed %#v", call)
	}

	if _, ok := ParseLine(`localstack.request.http     : GET /_localstack/health => 200`); ok {
		t.Fatal("health checks are not AWS API calls")
	}
	if _, ok := ParseLine("noise"); ok {
		t.Fatal("unrelated lines are ignored")
	}
}

func TestListBucketsOverrideAndDedupe(t *testing.T) {
	input := strings.Join([]string{
		`localstack.request.aws : AWS s3.ListBuckets => 200`,
		`localstack.request.aws : AWS s3.ListBuckets => 200`,
		`localstack.request.aws : AWS sqs.ListQueues => 403 (AccessDenied)`,
	}, "\n")
	calls, err := ParseLines(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	actions := actionsFrom(calls)
	if len(actions) != 2 || actions[0] != "s3:ListAllMyBuckets" || actions[1] != "sqs:ListQueues" {
		t.Fatalf("actions %#v", actions)
	}
}

func TestGetObjectStaysWildcard(t *testing.T) {
	calls, err := ParseLines(strings.NewReader(`localstack.request.aws : AWS s3.GetObject => 200` + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	rendered := Render(calls)
	policy := decodePolicy(t, rendered)
	if len(policy.Statement) != 1 {
		t.Fatalf("statements %#v", policy.Statement)
	}
	stmt := policy.Statement[0]
	if len(stmt.Action) != 1 || stmt.Action[0] != "s3:GetObject" {
		t.Fatalf("action %#v", stmt.Action)
	}
	if stmt.Resource != "*" {
		t.Fatalf("resource %q", stmt.Resource)
	}
	if !strings.Contains(rendered, "not a least-privilege policy") {
		t.Fatal("missing least-privilege warning")
	}
	if !strings.Contains(rendered, "not safe to apply in production") {
		t.Fatal("missing production warning")
	}
}

func TestDemoGolden(t *testing.T) {
	calls := parseFile(t, "testdata/demo.log")
	got := Render(calls)
	want := string(readFile(t, "testdata/golden.txt"))
	if got != want {
		t.Fatalf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	policy := decodePolicy(t, got)
	if policy.Version != "2012-10-17" {
		t.Fatalf("version %q", policy.Version)
	}
	stmt := policy.Statement[0]
	wantActions := []string{"s3:ListAllMyBuckets", "sqs:ListQueues", "kinesis:ListStreams", "lambda:ListFunctions"}
	if strings.Join(stmt.Action, ",") != strings.Join(wantActions, ",") {
		t.Fatalf("actions %#v", stmt.Action)
	}
	if stmt.Sid != "ObservedApiCalls" || stmt.Effect != "Allow" || stmt.Resource != "*" {
		t.Fatalf("statement %#v", stmt)
	}
	if !strings.Contains(got, `resource "aws_iam_policy" "observed_api_calls"`) {
		t.Fatal("missing terraform resource")
	}
	if !strings.Contains(got, "jsonencode(jsondecode(<<'EOT'") {
		t.Fatal("terraform policy is not a jsonencode heredoc")
	}
	if !strings.Contains(got, hclQuote(draftNotice)) {
		t.Fatal("terraform description drifted from the banner")
	}
	if strings.Contains(got, "Terraform plan") || strings.Contains(got, "S3 IAM policy") {
		t.Fatal("output still describes a plan or an S3-only policy")
	}
}

func TestReadmeIncludesGolden(t *testing.T) {
	golden := readFile(t, "testdata/golden.txt")
	readme := readFile(t, "readme.md")
	if !bytes.Contains(readme, golden) {
		t.Fatal("readme.md example drifted from testdata/golden.txt")
	}
}

func TestCollectFollowReadsUntilEOF(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := collectFollow(ctx, strings.NewReader(string(readFile(t, "testdata/demo.log"))), time.Second, time.Second)
	if len(calls) != 4 {
		t.Fatalf("got %d calls", len(calls))
	}
	if calls[0].Action != "s3:ListAllMyBuckets" {
		t.Fatalf("first action %s", calls[0].Action)
	}
}

func decodePolicy(t *testing.T, rendered string) Policy {
	t.Helper()
	start := strings.Index(rendered, "{")
	end := strings.Index(rendered, "\n====== ============== =======")
	if start < 0 || end < start {
		t.Fatalf("policy JSON not found in:\n%s", rendered)
	}
	var policy Policy
	if err := json.Unmarshal([]byte(rendered[start:end]), &policy); err != nil {
		t.Fatal(err)
	}
	return policy
}

func parseFile(t *testing.T, path string) []ObservedCall {
	t.Helper()
	calls, err := ParseLines(strings.NewReader(string(readFile(t, path))))
	if err != nil {
		t.Fatal(err)
	}
	return calls
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
