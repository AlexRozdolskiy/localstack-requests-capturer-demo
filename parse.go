package main

import (
	"bufio"
	"io"
	"regexp"
)

// ObservedCall is one LocalStack AWS request log line.
// Status is kept so denied and failed attempts stay in the draft.
type ObservedCall struct {
	Service   string
	Operation string
	Status    string
	Action    string
}

// requestPattern matches the info-level line documented by LocalStack:
//
//	localstack.request.aws : AWS s3.ListBuckets => 200
//
// An optional parenthetical reason after the status is ignored.
var requestPattern = regexp.MustCompile(`localstack\.request\.aws\s*:\s*AWS\s+([A-Za-z0-9-]+)\.([A-Za-z0-9]+)\s*=>\s*(\d+)`)

// actionOverrides is a handful of API operations whose IAM action name differs.
// It is not a service-authorization catalog. Unmapped operations are copied
// through as service:Operation and may not be valid IAM actions.
var actionOverrides = map[string]string{
	"s3.ListBuckets": "s3:ListAllMyBuckets",
}

func ParseLine(line string) (ObservedCall, bool) {
	match := requestPattern.FindStringSubmatch(line)
	if match == nil {
		return ObservedCall{}, false
	}
	service, operation, status := match[1], match[2], match[3]
	return ObservedCall{
		Service:   service,
		Operation: operation,
		Status:    status,
		Action:    iamAction(service, operation),
	}, true
}

func iamAction(service, operation string) string {
	if action, ok := actionOverrides[service+"."+operation]; ok {
		return action
	}
	return service + ":" + operation
}

func ParseLines(r io.Reader) ([]ObservedCall, error) {
	scanner := bufio.NewScanner(r)
	var calls []ObservedCall
	for scanner.Scan() {
		if call, ok := ParseLine(scanner.Text()); ok {
			calls = append(calls, call)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return calls, nil
}
