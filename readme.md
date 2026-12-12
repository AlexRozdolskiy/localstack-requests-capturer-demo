# LocalStack request capturer

This demo reads [LocalStack](https://localstack.cloud) request logs and prints two things:

- a draft IAM policy for the AWS API calls in the log
- a Terraform `aws_iam_policy` resource that embeds that draft

![Capturer flow](doc/Capturer-flow.jpg)

The draft is an inventory of calls the log showed. Every statement uses `Resource: "*"`, because a line such as `AWS s3.GetObject => 200` has no bucket, key, or ARN. Apply it only after a person narrows the actions and resources. It is not a production least-privilege policy.

Hobby and Base LocalStack licenses do not include [IAM Policy Stream](https://docs.localstack.cloud/aws/developer-tools/security-testing/iam-policy-stream/). The log scrape is a free way to list attempted calls on those tiers. Scoped policies belong to the tools in [Where this can go](#where-this-can-go).

## Run against a log file

```bash
go test ./...
go run . -logs testdata/demo.log
```

`-logs -` reads stdin. With no `-logs` flag, the process tails the LocalStack pod in the `default` namespace.

## Example

`testdata/demo.log` is the log line for each command the demo app runs:

```bash
aws --endpoint-url=http://localstack:4566 s3 ls
aws --endpoint-url=http://localstack:4566 sqs list-queues
aws --endpoint-url=http://localstack:4566 kinesis list-streams
aws --endpoint-url=http://localstack:4566 lambda list-functions
```

`s3 ls` is the `ListBuckets` API. The IAM action is `s3:ListAllMyBuckets`. The other three names are copied from the API operation. Those four actions are account-level, so IAM wants `Resource: "*"` for them. The same renderer still emits `Resource: "*"` for a resource-scoped call such as `s3:GetObject`.

```
====== Draft policy ===============
Draft IAM policy from observed LocalStack API calls. Resource is "*" for every action because these logs do not include resource ARNs. Action names are API operations, with a few known overrides (s3.ListBuckets -> s3:ListAllMyBuckets). Unmapped names may not be valid IAM actions. Attempted calls are included, including non-200 responses. This is not a least-privilege policy and is not safe to apply in production as-is.

{
    "Version": "2012-10-17",
    "Statement": [
        {
            "Sid": "ObservedApiCalls",
            "Effect": "Allow",
            "Action": [
                "s3:ListAllMyBuckets",
                "sqs:ListQueues",
                "kinesis:ListStreams",
                "lambda:ListFunctions"
            ],
            "Resource": "*"
        }
    ]
}
====== ============== =======

====== Terraform snippet =======
resource "aws_iam_policy" "observed_api_calls" {
  name        = "observed-api-calls"
  path        = "/"
  description = "Draft IAM policy from observed LocalStack API calls. Resource is \"*\" for every action because these logs do not include resource ARNs. Action names are API operations, with a few known overrides (s3.ListBuckets -> s3:ListAllMyBuckets). Unmapped names may not be valid IAM actions. Attempted calls are included, including non-200 responses. This is not a least-privilege policy and is not safe to apply in production as-is."
  policy      = jsonencode(jsondecode(<<'EOT'
{
    "Version": "2012-10-17",
    "Statement": [
        {
            "Sid": "ObservedApiCalls",
            "Effect": "Allow",
            "Action": [
                "s3:ListAllMyBuckets",
                "sqs:ListQueues",
                "kinesis:ListStreams",
                "lambda:ListFunctions"
            ],
            "Resource": "*"
        }
    ]
}
EOT
))
}
====== ============== =======
```

`testdata/golden.txt` is this output. `go test ./...` fails if the program or this example drifts.

## Kubernetes demo

The cluster demo is manual. It needs Docker, [KinD](https://kind.sigs.k8s.io/), Helm, and kubectl. On macOS the Makefile installs KinD and Helm with Homebrew when they are missing.

```bash
make bootstrap
```

Bootstrap creates a KinD cluster and a local registry on `localhost:5001`, installs the community LocalStack image, and starts a pod with the demo client and the capturer. The capturer follows LocalStack logs for up to 90 seconds, prints after calls stop arriving for 5 seconds, and then stays running so the pod keeps that output.

```bash
make log
```

Edit the AWS CLI commands in [demo-app/local.sh](demo-app/local.sh), then:

```bash
make rebuild-demo
make log
```

Recreate the KinD cluster if it was created before the registry config in [deploy/kind-registry.sh](deploy/kind-registry.sh) changed. Current KinD expects a `certs.d` hosts file, not the old containerd mirror stanza.

[deploy/localstack-values.yaml](deploy/localstack-values.yaml) pins `localstack/localstack`. The Helm chart's default image is `localstack/localstack-pro`. Add `LOCALSTACK_AUTH_TOKEN` in that values file if the container asks for one. This demo does not call IAM Policy Stream.

The capturer ServiceAccount can get and list pods and get pod logs.

## Limitations

- The parser matches `localstack.request.aws : AWS <service>.<Operation> => <status>` ([LocalStack logging](https://docs.localstack.cloud/aws/customization/logging/)). A format change yields an empty draft.
- Denied and failed calls stay in the draft. The status code is recorded and then ignored, because the application attempted the call.
- The only IAM-action override is `s3.ListBuckets` to `s3:ListAllMyBuckets`. Every other name is `service:Operation` and may not be an IAM action.
- `Resource` is `*` for every action. The log line carries no ARN, principal, or condition key.
- The Terraform output is a resource snippet. It is not a plan, and this repo does not emit Pulumi.
- Checkov, tfsec, and Parliament should flag `Resource: "*"` until someone narrows it.

## Where this can go

Finding the IAM actions an application uses, without calling a real AWS account, is still a normal development step. LocalStack still logs each AWS call at info level. Turning that log line into a least-privilege policy is a different product, and several already exist.

```mermaid
flowchart LR
  app[App or AWS CLI]
  ls[LocalStack]
  logs[Request log line]
  draft["This demo: action draft with Resource star"]
  stream[IAM Policy Stream]
  iamlive[iamlive proxy or CSM]
  sentry[Policy Sentry or Access Analyzer]
  app --> ls
  ls --> logs
  logs --> draft
  ls --> stream
  app --> iamlive
  stream --> sentry
  iamlive --> sentry
```

- [IAM Policy Stream](https://docs.localstack.cloud/aws/developer-tools/security-testing/iam-policy-stream/) is the in-product generator when the license includes it. It is a preview on Ultimate, Enterprise, and Student, and it is absent from Hobby and Base ([plans](https://docs.localstack.cloud/aws/licensing/)). `localstack aws iam stream` prints a policy per call, including a resource ARN, and `localstack aws iam summary` merges them ([legacy CLI](https://docs.localstack.cloud/aws/developer-tools/running-localstack/localstack-cli/)). `lstk` cannot stream yet. [App Inspector](https://docs.localstack.cloud/aws/developer-tools/app-inspector/) is the `lstk` path. The [MCP server](https://docs.localstack.cloud/aws/developer-tools/running-localstack/mcp-server/) can build a policy from denial logs on a paid license. A later exporter in this repo could render that JSON as Terraform. It should not reimplement the policy engine.
- [iamlive](https://github.com/iann0036/iamlive) watches the AWS client. CSM mode records actions, and the resource stays `*`. Proxy mode can scope resources. `*` is an explicit `--force-wildcard-resource` flag there. LocalStack support is unfinished upstream ([issue 50](https://github.com/iann0036/iamlive/issues/50)). A redirect-host example lives at [rulio/iamlive-localstack](https://github.com/rulio/iamlive-localstack/).
- [trailscraper](https://github.com/flosell/trailscraper) builds a policy from CloudTrail and documents the same two gaps: guessed action names, and `Resource: "*"`.
- [Policy Sentry](https://engineering.salesforce.com/salesforce-cloud-security-automating-least-privilege-in-aws-iam-with-policy-sentry-b04fe457b8dc/) expands known actions and ARNs into scoped statements. It does not observe calls. IAM Access Analyzer policy generation is the step to use once the application runs in an account that has CloudTrail.

Later work can wrap `localstack aws iam stream --format json`, document an iamlive CSM run pointed at LocalStack, or fail CI when a linter finds `Resource: "*"`. This repo does not need a Kubernetes operator or a full IAM action database to stay useful.

## Layout

- `./` — capturer. `-logs` reads a file. The default tails Kubernetes logs.
- [demo-app/](demo-app/) — AWS CLI commands that generate traffic.
- [build/](build/) — image build.
- [deploy/](deploy/) — KinD, Helm, RBAC, and the demo pod.
- [testdata/](testdata/) — example log and golden output.
