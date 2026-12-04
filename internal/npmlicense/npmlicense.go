package npmlicense

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
)

const (
	LockFileName      = "package-lock.json"
	modulesDirectory  = "node_modules/"
	expressionOr      = " OR "
	expressionAnd     = " AND "
	packageManifest   = "package.json"
	expressionOpening = "("
	expressionClosing = ")"
)

var ErrNoPackages = errors.New("the lock file lists no packages")

type lockFile struct {
	Packages map[string]lockedPackage `json:"packages"`
}

type lockedPackage struct {
	Version string `json:"version"`
	Dev     bool   `json:"dev"`
	Link    bool   `json:"link"`
}

type manifest struct {
	License json.RawMessage `json:"license"`
}

func Findings(tree fs.FS, allowed []string) ([]string, error) {
	content, err := fs.ReadFile(tree, LockFileName)
	if err != nil {
		return nil, fmt.Errorf("read the lock file: %w", err)
	}
	var lock lockFile
	if err := json.Unmarshal(content, &lock); err != nil {
		return nil, fmt.Errorf("parse the lock file: %w", err)
	}
	if len(lock.Packages) == 0 {
		return nil, ErrNoPackages
	}
	var findings []string
	for location, locked := range lock.Packages {
		if location == "" || locked.Dev || locked.Link {
			continue
		}
		label := packageName(location) + " " + locked.Version
		license, installed, err := statedLicense(tree, location)
		switch {
		case err != nil:
			return nil, err
		case !installed:
			findings = append(findings, label+": not installed, run npm ci")
		case license == "":
			findings = append(findings, label+": no identifiable licence")
		case !expressionAllowed(license, allowed):
			findings = append(findings, fmt.Sprintf("%s: licence %q is not allowed", label, license))
		}
	}
	sort.Strings(findings)
	return findings, nil
}

func packageName(location string) string {
	return location[strings.LastIndex(location, modulesDirectory)+len(modulesDirectory):]
}

func statedLicense(tree fs.FS, location string) (license string, installed bool, err error) {
	content, err := fs.ReadFile(tree, path.Join(location, packageManifest))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read the manifest of %s: %w", location, err)
	}
	var stated manifest
	if err := json.Unmarshal(content, &stated); err != nil {
		return "", false, fmt.Errorf("parse the manifest of %s: %w", location, err)
	}
	if json.Unmarshal(stated.License, &license) != nil {
		return "", true, nil
	}
	return strings.TrimSpace(license), true, nil
}

func expressionAllowed(expression string, allowed []string) bool {
	expression = strings.TrimSpace(expression)
	if strings.HasPrefix(expression, expressionOpening) && strings.HasSuffix(expression, expressionClosing) {
		expression = expression[1 : len(expression)-1]
	}
	if strings.ContainsAny(expression, expressionOpening+expressionClosing) {
		return false
	}
	return slices.ContainsFunc(strings.Split(expression, expressionOr), func(choice string) bool {
		for _, part := range strings.Split(choice, expressionAnd) {
			if !slices.Contains(allowed, strings.TrimSpace(part)) {
				return false
			}
		}
		return true
	})
}
