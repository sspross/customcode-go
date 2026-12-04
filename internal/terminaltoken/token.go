package terminaltoken

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"

	"github.com/sspross/customcode-go/internal/store"
)

const (
	EnvironmentVariable = "CUSTOMCODE_TERMINAL_ID"
	Header              = "X-Customcode-Terminal"
	Placeholder         = "<terminal-token>"

	tokenPurpose = "terminal-token:"
)

var errNoServerSecret = errors.New("the database holds no server secret")

func Of(ctx context.Context, opened *store.Store, terminalID int) (string, error) {
	secret, found, err := opened.Setting(ctx, store.SettingServerSecret)
	if err != nil {
		return "", fmt.Errorf("read server secret: %w", err)
	}
	if !found || secret == "" {
		return "", errNoServerSecret
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(tokenPurpose + strconv.Itoa(terminalID)))
	return hex.EncodeToString(mac.Sum(nil)), nil
}
