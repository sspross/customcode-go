package repostatus

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/sspross/customcode-go/internal/harnessprobe"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	messageType = "repo_status"

	gitBinary = "git"
	ghBinary  = "gh"

	gitTimeoutSeconds = 5
	ghTimeoutSeconds  = 15
	pipeDrainSeconds  = 1
	outputCapBytes    = 64000

	githubURLPrefix = "https://github.com/"
	pathVariable    = "PATH"
)

var (
	errNoDirectory       = errors.New("the request names no directory")
	errDirectoryRelative = errors.New("the directory is not an absolute path")
)

type Options struct {
	HomeDirectory string
	Environ       func() []string
	LoginPath     func(ctx context.Context) string
	GitTimeout    time.Duration
	GitHubTimeout time.Duration
	Logger        *slog.Logger
}

type Collector struct {
	options Options
}

func New(options Options) *Collector {
	if options.Environ == nil {
		options.Environ = os.Environ
	}
	if options.GitTimeout <= 0 {
		options.GitTimeout = gitTimeoutSeconds * time.Second
	}
	if options.GitHubTimeout <= 0 {
		options.GitHubTimeout = ghTimeoutSeconds * time.Second
	}
	if options.Logger == nil {
		options.Logger = slog.New(slog.DiscardHandler)
	}
	return &Collector{options: options}
}

func (collector *Collector) Register(client *outpost.Client) {
	client.Handle(messageType, func(ctx context.Context, session *outpost.Session, message wire.Message) error {
		request, isRequest := message.(wire.RepoStatus)
		if !isRequest {
			return nil
		}
		go func() {
			if err := session.Send(ctx, collector.Answer(ctx, request)); err != nil {
				collector.options.Logger.Info("repo status not sent", "error", err.Error())
			}
		}()
		return nil
	})
}

func (collector *Collector) Answer(ctx context.Context, request wire.RepoStatus) wire.RepoStatusResult {
	directory, err := collector.absoluteDirectory(request.Dir)
	if err != nil {
		collector.options.Logger.Warn("repo status refused", "error", err.Error())
		return wire.RepoStatusResult{RequestID: request.RequestID, Error: err.Error()}
	}
	run := collector.runnerIn(ctx, directory)
	git := run.gitStatus()
	result := wire.RepoStatusResult{RequestID: request.RequestID, OK: true, AbsoluteDir: directory, Git: &git}
	if request.IncludeGitHub && git.IsRepo && git.GitHubRepo != nil {
		result.GitHub = new(run.githubStatus(*git.GitHubRepo))
	}
	return result
}

func (collector *Collector) absoluteDirectory(requested string) (string, error) {
	if requested == "" {
		return "", errNoDirectory
	}
	directory := requested
	if requested == "~" {
		directory = collector.options.HomeDirectory
	} else if rest, underHome := strings.CutPrefix(requested, "~/"); underHome {
		directory = filepath.Join(collector.options.HomeDirectory, rest)
	}
	if !filepath.IsAbs(directory) {
		return "", errDirectoryRelative
	}
	return directory, nil
}

type runner struct {
	ctx           context.Context
	directory     string
	path          string
	environment   []string
	gitTimeout    time.Duration
	githubTimeout time.Duration
}

func (collector *Collector) runnerIn(ctx context.Context, directory string) runner {
	environment := collector.options.Environ()
	path := valueOf(environment, pathVariable)
	if collector.options.LoginPath != nil {
		path = collector.options.LoginPath(ctx)
	}
	return runner{
		ctx:           ctx,
		directory:     directory,
		path:          path,
		environment:   harnessprobe.EnvironmentWithPath(environment, path),
		gitTimeout:    collector.options.GitTimeout,
		githubTimeout: collector.options.GitHubTimeout,
	}
}

func valueOf(environment []string, name string) string {
	value := ""
	for _, entry := range environment {
		if entryName, entryValue, _ := strings.Cut(entry, "="); entryName == name {
			value = entryValue
		}
	}
	return value
}

type finished struct {
	started  bool
	exitCode int
	stdout   string
	stderr   string
}

func (finished finished) succeeded() bool {
	return finished.started && finished.exitCode == 0
}

func (run runner) execute(binary string, timeout time.Duration, workingDirectory string, arguments ...string) finished {
	ctx, cancel := context.WithTimeout(run.ctx, timeout)
	defer cancel()
	command := exec.CommandContext(ctx, binary, arguments...)
	command.Env = run.environment
	command.Dir = workingDirectory
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = pipeDrainSeconds * time.Second
	stdout, stderr := &cappedBuffer{}, &cappedBuffer{}
	command.Stdout, command.Stderr = stdout, stderr
	err := command.Run()
	if ctx.Err() != nil {
		return finished{}
	}
	var exited *exec.ExitError
	if err != nil && !errors.As(err, &exited) {
		return finished{}
	}
	return finished{started: true, exitCode: command.ProcessState.ExitCode(), stdout: stdout.text(), stderr: stderr.text()}
}

type cappedBuffer struct {
	kept bytes.Buffer
}

func (buffer *cappedBuffer) Write(output []byte) (int, error) {
	if room := outputCapBytes - buffer.kept.Len(); room > 0 {
		buffer.kept.Write(output[:min(room, len(output))])
	}
	return len(output), nil
}

func (buffer *cappedBuffer) text() string {
	return strings.ToValidUTF8(buffer.kept.String(), "")
}

func (run runner) git(arguments ...string) (string, bool) {
	binary, found := harnessprobe.FindOnPath(gitBinary, run.path)
	if !found {
		return "", false
	}
	fixed := []string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "diff.autoRefreshIndex=false", "-C", run.directory}
	done := run.execute(binary, run.gitTimeout, "", append(fixed, arguments...)...)
	return done.stdout, done.succeeded()
}

func (run runner) gitLine(arguments ...string) *string {
	printed, ok := run.git(arguments...)
	if line := strings.TrimSpace(printed); ok && line != "" {
		return &line
	}
	return nil
}

func (run runner) gitStatus() wire.RepoGit {
	if inside := run.gitLine("rev-parse", "--is-inside-work-tree"); inside == nil || *inside != "true" {
		return wire.RepoGit{}
	}
	status := wire.RepoGit{
		IsRepo:      true,
		Branch:      run.gitLine("symbolic-ref", "--quiet", "--short", "HEAD"),
		Head:        run.gitLine("rev-parse", "--short", "HEAD"),
		RemoteURL:   run.gitLine("remote", "get-url", "origin"),
		Uncommitted: new(run.uncommitted()),
	}
	if status.RemoteURL != nil {
		if repo, isGitHub := parseGitHubRepo(*status.RemoteURL); isGitHub {
			status.GitHubRepo = &repo
		}
	}
	if ref := run.gitLine("symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); ref != nil {
		if name := strings.TrimPrefix(*ref, remoteNamePrefix); name != "" {
			status.DefaultBranch = &name
			status.VsDefault = run.vsDefault(name)
		}
	}
	return status
}

func (run runner) uncommitted() wire.RepoUncommitted {
	var uncommitted wire.RepoUncommitted
	if diff, ok := run.git("diff", "HEAD", "--numstat"); ok {
		sum := sumNumstat(diff)
		uncommitted.Files, uncommitted.Additions, uncommitted.Deletions = sum.files, sum.additions, sum.deletions
	}
	if porcelain, ok := run.git("status", "--porcelain"); ok {
		uncommitted.Untracked = countUntracked(porcelain)
	}
	return uncommitted
}

func (run runner) vsDefault(defaultBranch string) *wire.RepoVsDefault {
	revisions := remoteNamePrefix + defaultBranch + "...HEAD"
	diff, diffOK := run.git("diff", "--numstat", revisions)
	counts, countsOK := run.git("rev-list", "--left-right", "--count", revisions)
	if !diffOK || !countsOK {
		return nil
	}
	sum := sumNumstat(diff)
	behind, ahead := parseBehindAndAhead(counts)
	return &wire.RepoVsDefault{Files: sum.files, Additions: sum.additions, Deletions: sum.deletions, Ahead: ahead, Behind: behind}
}

func (run runner) githubStatus(githubRepo string) wire.RepoGitHub {
	status := wire.RepoGitHub{State: wire.RepoGitHubOK, RepoURL: githubURLPrefix + githubRepo}
	binary, found := harnessprobe.FindOnPath(ghBinary, run.path)
	if !found {
		status.State = wire.RepoGitHubMissing
		return status
	}
	gh := func(arguments ...string) finished {
		return run.execute(binary, run.githubTimeout, run.directory, arguments...)
	}
	if !gh("auth", "status").succeeded() {
		status.State = wire.RepoGitHubUnauthenticated
		return status
	}
	if view := gh("pr", "view", "--json", "number,title,state,url,statusCheckRollup"); view.succeeded() {
		status.PR = parsePullRequest(view.stdout)
	}
	for _, counted := range []struct {
		kind  string
		count **int
	}{{"pr", &status.OpenPRs}, {"issue", &status.OpenIssues}} {
		kind, count := counted.kind, counted.count
		search := gh("api", "-X", "GET", "search/issues", "-f", "q=repo:"+githubRepo+" type:"+kind+" state:open", "-F", "per_page=1")
		if search.succeeded() {
			*count = parseTotalCount(search.stdout)
			continue
		}
		status.State = wire.RepoGitHubError
		status.Error = searchFailure(search, kind)
	}
	return status
}

func searchFailure(search finished, kind string) string {
	if !search.started {
		return "gh api search/issues (type:" + kind + ") failed to run"
	}
	for _, printed := range []string{search.stderr, search.stdout} {
		if text := strings.TrimSpace(printed); text != "" {
			return text
		}
	}
	return "gh api search/issues failed"
}
