package openapi

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

const APIPathPrefix = "/api/"

var operationMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

func Operations(document []byte) ([]string, error) {
	var parsed struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(document, &parsed); err != nil {
		return nil, fmt.Errorf("parse the OpenAPI document: %w", err)
	}
	var operations []string
	for path, item := range parsed.Paths {
		for key := range item {
			if slices.Contains(operationMethods, key) {
				operations = append(operations, strings.ToUpper(key)+" "+path)
			}
		}
	}
	slices.Sort(operations)
	return operations, nil
}

func PendingOperations(list []byte) []string {
	var pending []string
	for line := range strings.Lines(string(list)) {
		if operation := strings.TrimSpace(line); operation != "" {
			pending = append(pending, operation)
		}
	}
	return pending
}

func RouteFindings(servedPatterns, operations, pending []string) []string {
	var findings []string
	var served []string
	for _, pattern := range servedPatterns {
		method, path, hasMethod := strings.Cut(pattern, " ")
		if !hasMethod {
			method, path = "", pattern
		}
		if !strings.HasPrefix(path, APIPathPrefix) {
			continue
		}
		if method == "" {
			findings = append(findings, pattern+" is served under "+APIPathPrefix+" without a method")
			continue
		}
		served = append(served, pattern)
		if !slices.Contains(operations, pattern) {
			findings = append(findings, pattern+" is served but is no operation of the document")
		}
	}
	for _, operation := range operations {
		isServed := slices.Contains(served, operation)
		isPending := slices.Contains(pending, operation)
		switch {
		case isServed && isPending:
			findings = append(findings, operation+" is served and still listed as pending")
		case !isServed && !isPending:
			findings = append(findings, operation+" is an operation of the document but is neither served nor listed as pending")
		}
	}
	for _, operation := range pending {
		if !slices.Contains(operations, operation) {
			findings = append(findings, operation+" is listed as pending but is no operation of the document")
		}
	}
	return findings
}
