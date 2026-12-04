package commentban

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
)

type Finding struct {
	File string
	Line int
	Text string
}

func (finding Finding) String() string {
	return fmt.Sprintf("%s:%d: comment %q", finding.File, finding.Line, finding.Text)
}

var allowedComment = regexp.MustCompile(`^//(go:[a-z]+\b.*|nolint:[a-z]+(,[a-z]+)* // \S.*)$`)

var generatedCodeHeader = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

var directoriesWithoutRepositorySource = map[string]bool{
	".git":         true,
	"node_modules": true,
	"bin":          true,
	"dist":         true,
}

func Check(file string, source []byte) ([]Finding, error) {
	fileSet := token.NewFileSet()
	parsed, err := parser.ParseFile(fileSet, file, source, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for _, group := range parsed.Comments {
		for _, comment := range group.List {
			if allowedComment.MatchString(comment.Text) {
				continue
			}
			if fileSet.Position(comment.Pos()).Offset == 0 && generatedCodeHeader.MatchString(comment.Text) {
				continue
			}
			firstLine, _, _ := strings.Cut(comment.Text, "\n")
			findings = append(findings, Finding{
				File: file,
				Line: fileSet.Position(comment.Pos()).Line,
				Text: strings.TrimRight(firstLine, "\r"),
			})
		}
	}
	return findings, nil
}

func CheckTree(root string) ([]Finding, error) {
	tree := os.DirFS(root)
	var findings []Finding
	err := fs.WalkDir(tree, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if directoriesWithoutRepositorySource[entry.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		if path.Ext(file) != ".go" {
			return nil
		}
		source, err := fs.ReadFile(tree, file)
		if err != nil {
			return err
		}
		fileFindings, err := Check(file, source)
		if err != nil {
			return err
		}
		findings = append(findings, fileFindings...)
		return nil
	})
	return findings, err
}
