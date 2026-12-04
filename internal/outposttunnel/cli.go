package outposttunnel

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/sspross/customcode-go/internal/harnessprobe"
	"github.com/sspross/customcode-go/internal/outpostpath"
)

const (
	cliDirectoryName       = "vscode-cli"
	dataDirectoryName      = "vscode-cli-data"
	cliBinaryName          = "code"
	downloadURLFormat      = "https://update.code.visualstudio.com/latest/cli-%s-%s/stable"
	downloadTimeoutSeconds = 300
	maxArchiveSizeMB       = 128
	maxBinarySizeMB        = 256
	bytesPerMB             = 1 << 20
	zipMagic               = "PK"
	cliDirectoryMode       = 0o755
	cliBinaryMode          = 0o755
	stagingFilePattern     = ".code-download-*"
)

var (
	errNoCodeBinary  = errors.New("the VS Code CLI archive holds no code binary")
	downloadOSNames  = map[string]string{"linux": "linux", "darwin": "darwin"}
	downloadCPUNames = map[string]string{"amd64": "x64", "arm64": "arm64"}
)

type Platform struct {
	OS   string
	Arch string
}

func CLIDirectory(homeDirectory string) string {
	return filepath.Join(outpostpath.Directory(homeDirectory), cliDirectoryName)
}

func DataDirectory(homeDirectory string) string {
	return filepath.Join(outpostpath.Directory(homeDirectory), dataDirectoryName)
}

func FindCLI(homeDirectory, path string) (string, bool) {
	if onPath, found := harnessprobe.FindOnPath(cliBinaryName, path); found {
		return onPath, true
	}
	downloaded := filepath.Join(CLIDirectory(homeDirectory), cliBinaryName)
	if info, err := os.Stat(downloaded); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
		return downloaded, true
	}
	return "", false
}

func downloadURL(platform Platform) (string, error) {
	osName, cpuName := downloadOSNames[platform.OS], downloadCPUNames[platform.Arch]
	if osName == "" || cpuName == "" {
		return "", fmt.Errorf("no VS Code CLI build for %s %s", platform.OS, platform.Arch)
	}
	return fmt.Sprintf(downloadURLFormat, osName, cpuName), nil
}

func DownloadCLI(ctx context.Context, client *http.Client, platform Platform, homeDirectory string) (string, error) {
	url, err := downloadURL(platform)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeoutSeconds*time.Second)
	defer cancel()
	archive, err := fetch(ctx, client, url)
	if err != nil {
		return "", fmt.Errorf("downloading %s failed: %w", url, err)
	}
	binary, err := codeBinaryOf(archive)
	if err != nil {
		return "", err
	}
	return installBinary(binary, CLIDirectory(homeDirectory))
}

func fetch(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the host answered %d", response.StatusCode)
	}
	return readAtMost(response.Body, maxArchiveSizeMB)
}

func readAtMost(source io.Reader, maxSizeMB int64) ([]byte, error) {
	content, err := io.ReadAll(io.LimitReader(source, maxSizeMB*bytesPerMB+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > maxSizeMB*bytesPerMB {
		return nil, fmt.Errorf("larger than %d MB", maxSizeMB)
	}
	return content, nil
}

func codeBinaryOf(archive []byte) ([]byte, error) {
	read := codeBinaryOfTarGzip
	if bytes.HasPrefix(archive, []byte(zipMagic)) {
		read = codeBinaryOfZip
	}
	binary, err := read(archive)
	if err != nil && !errors.Is(err, errNoCodeBinary) {
		return nil, fmt.Errorf("the VS Code CLI archive is unusable: %w", err)
	}
	if err != nil || len(binary) == 0 {
		return nil, errNoCodeBinary
	}
	return binary, nil
}

func codeBinaryOfZip(archive []byte) ([]byte, error) {
	bundle, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	for _, member := range bundle.File {
		if path.Clean(member.Name) != cliBinaryName {
			continue
		}
		content, err := member.Open()
		if err != nil {
			return nil, err
		}
		defer func() { _ = content.Close() }()
		return readAtMost(content, maxBinarySizeMB)
	}
	return nil, errNoCodeBinary
}

func codeBinaryOfTarGzip(archive []byte) ([]byte, error) {
	uncompressed, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	bundle := tar.NewReader(uncompressed)
	for {
		member, err := bundle.Next()
		if errors.Is(err, io.EOF) {
			return nil, errNoCodeBinary
		}
		if err != nil {
			return nil, err
		}
		if member.Typeflag == tar.TypeReg && path.Clean(member.Name) == cliBinaryName {
			return readAtMost(bundle, maxBinarySizeMB)
		}
	}
}

func installBinary(binary []byte, cliDirectory string) (string, error) {
	if err := os.MkdirAll(cliDirectory, cliDirectoryMode); err != nil {
		return "", err
	}
	staging, err := os.CreateTemp(cliDirectory, stagingFilePattern)
	if err != nil {
		return "", err
	}
	target := filepath.Join(cliDirectory, cliBinaryName)
	_, err = staging.Write(binary)
	err = errors.Join(err, staging.Close())
	if err == nil {
		err = os.Chmod(staging.Name(), cliBinaryMode)
	}
	if err == nil {
		err = os.Rename(staging.Name(), target)
	}
	if err != nil {
		_ = os.Remove(staging.Name())
		return "", err
	}
	return target, nil
}
