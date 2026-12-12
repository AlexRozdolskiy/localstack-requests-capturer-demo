package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// draftNotice is printed above the policy and stored in the Terraform
// description. Resource stays "*" because the log line has no ARN.
const draftNotice = `Draft IAM policy from observed LocalStack API calls. Resource is "*" for every action because these logs do not include resource ARNs. Action names are API operations, with a few known overrides (s3.ListBuckets -> s3:ListAllMyBuckets). Unmapped names may not be valid IAM actions. Attempted calls are included, including non-200 responses. This is not a least-privilege policy and is not safe to apply in production as-is.`

type Policy struct {
	Version   string      `json:"Version"`
	Statement []Statement `json:"Statement"`
}

type Statement struct {
	Sid      string   `json:"Sid"`
	Effect   string   `json:"Effect"`
	Action   []string `json:"Action"`
	Resource string   `json:"Resource"`
}

func actionsFrom(calls []ObservedCall) []string {
	seen := make(map[string]struct{})
	actions := make([]string, 0)
	for _, call := range calls {
		if _, ok := seen[call.Action]; ok {
			continue
		}
		seen[call.Action] = struct{}{}
		actions = append(actions, call.Action)
	}
	return actions
}

func newPolicy(actions []string) Policy {
	if actions == nil {
		actions = []string{}
	}
	return Policy{
		Version: "2012-10-17",
		Statement: []Statement{{
			Sid:    "ObservedApiCalls",
			Effect: "Allow",
			Action: actions,
			// Request logs do not include ARNs. "*" is a placeholder, including
			// for actions that IAM can scope to a resource.
			Resource: "*",
		}},
	}
}

func Render(calls []ObservedCall) string {
	policyJSON := mustPolicyJSON(newPolicy(actionsFrom(calls)))
	var b strings.Builder
	b.WriteString("====== Draft policy ===============\n")
	b.WriteString(draftNotice)
	b.WriteString("\n\n")
	b.WriteString(policyJSON)
	b.WriteString("\n====== ============== =======\n\n")
	b.WriteString("====== Terraform snippet =======\n")
	b.WriteString(terraformSnippet(policyJSON))
	b.WriteString("====== ============== =======\n")
	return b.String()
}

func mustPolicyJSON(policy Policy) string {
	body, err := json.MarshalIndent(policy, "", "    ")
	if err != nil {
		panic(err)
	}
	return string(body)
}

func terraformSnippet(policyJSON string) string {
	return fmt.Sprintf(`resource "aws_iam_policy" "observed_api_calls" {
  name        = "observed-api-calls"
  path        = "/"
  description = %s
  policy      = jsonencode(jsondecode(<<'EOT'
%s
EOT
))
}
`, hclQuote(draftNotice), policyJSON)
}

func hclQuote(s string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
	return `"` + escaped + `"`
}
