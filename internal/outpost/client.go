package outpost

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"runtime"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/version"
	"github.com/sspross/customcode-go/internal/wire"
)

const (
	backoffInitialSeconds  = 1
	backoffMaxSeconds      = 30
	supersededDelaySeconds = 30
	connectTimeoutSeconds  = 10
	helloTimeoutSeconds    = 10
	maxInboundFrameBytes   = 1 << 20
)

type Handler func(ctx context.Context, session *Session, message wire.Message) error

type FrameHandler func(ctx context.Context, session *Session, terminalID uint32, payload []byte) error

type ConnectHook func(ctx context.Context, session *Session)

type Options struct {
	Hostname     string
	Version      string
	BinarySHA256 string
	ConfigPath   string
	Terminals    func() wire.HelloTerminals
	Config       func() wire.ConfigStates
	Sleep        func(ctx context.Context, delay time.Duration) error
	Jitter       func(low, high time.Duration) time.Duration
	Logger       *slog.Logger
}

type Client struct {
	dialing      dialing
	credential   string
	configPath   string
	hostname     string
	version      string
	binarySHA256 string
	terminals    func() wire.HelloTerminals
	config       func() wire.ConfigStates
	sleep        func(ctx context.Context, delay time.Duration) error
	jitter       func(low, high time.Duration) time.Duration
	logger       *slog.Logger
	handlers     map[string]Handler
	frameHandler FrameHandler
	connectHooks []ConnectHook
	stopHooks    []func()

	activeEndpointLock sync.Mutex
	activeEndpoint     endpoint
}

type dialing struct {
	bases     []string
	endpoints []endpoint
}

type endpoint struct {
	base       string
	socketURL  string
	httpClient *http.Client
}

type dialOutcome int

const (
	allEndpointsFailed dialOutcome = iota
	served
	superseded
)

func New(config Config, options Options) (*Client, error) {
	dialingTheConfig, err := newDialing(config.Endpoints)
	if err != nil {
		return nil, err
	}
	client := &Client{
		dialing:      dialingTheConfig,
		credential:   config.Credential,
		configPath:   options.ConfigPath,
		hostname:     options.Hostname,
		version:      options.Version,
		binarySHA256: options.BinarySHA256,
		terminals:    options.Terminals,
		config:       options.Config,
		sleep:        options.Sleep,
		jitter:       options.Jitter,
		logger:       options.Logger,
		handlers:     map[string]Handler{},
	}
	if client.version == "" {
		client.version = version.Version
	}
	if client.config == nil {
		client.config = func() wire.ConfigStates { return nil }
	}
	if client.terminals == nil {
		client.terminals = func() wire.HelloTerminals { return nil }
	}
	if client.sleep == nil {
		client.sleep = sleepFor
	}
	if client.jitter == nil {
		client.jitter = uniformBetween
	}
	if client.logger == nil {
		client.logger = slog.New(slog.DiscardHandler)
	}
	client.Handle(wire.Ping{}.Type(), answerPing)
	return client, nil
}

func sleepFor(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func uniformBetween(low, high time.Duration) time.Duration {
	return low + rand.N(high-low+1) //nolint:gosec // reconnect jitter, not a secret
}

func answerPing(ctx context.Context, session *Session, message wire.Message) error {
	ping, isPing := message.(wire.Ping)
	if !isPing {
		return fmt.Errorf("outpost: ping handler got a %q message", message.Type())
	}
	return session.Send(ctx, wire.Pong(ping))
}

func (client *Client) Handle(typeName string, handler Handler) {
	client.handlers[typeName] = handler
}

func (client *Client) HandleFrames(handler FrameHandler) {
	client.frameHandler = handler
}

func (client *Client) OnConnect(hook ConnectHook) {
	client.connectHooks = append(client.connectHooks, hook)
}

func (client *Client) ActiveEndpoint() string {
	client.activeEndpointLock.Lock()
	defer client.activeEndpointLock.Unlock()
	return client.activeEndpoint.base
}

func (client *Client) activeConnection() (base string, httpClient *http.Client) {
	client.activeEndpointLock.Lock()
	defer client.activeEndpointLock.Unlock()
	return client.activeEndpoint.base, client.activeEndpoint.httpClient
}

func (client *Client) setActiveEndpoint(active endpoint) {
	client.activeEndpointLock.Lock()
	defer client.activeEndpointLock.Unlock()
	client.activeEndpoint = active
}

func (client *Client) Run(ctx context.Context) error {
	defer client.stopFeatures()
	backoff := backoffInitialSeconds * time.Second
	for {
		outcome := client.dialCycleSurvivingACrash(ctx)
		if err := ctx.Err(); err != nil {
			return err
		}
		var delay time.Duration
		if outcome == superseded {
			client.logger.Error("superseded: another Outpost took over this Machine", "redial_in_seconds", supersededDelaySeconds)
			delay = supersededDelaySeconds * time.Second
			backoff = backoffInitialSeconds * time.Second
		} else {
			if outcome == served {
				backoff = backoffInitialSeconds * time.Second
			}
			delay = client.jitter(backoff/2, backoff)
			backoff = min(backoff*2, backoffMaxSeconds*time.Second)
		}
		client.logger.Info("reconnect", "in", delay.String())
		if err := client.sleep(ctx, delay); err != nil {
			return err
		}
	}
}

func (client *Client) dialCycleSurvivingACrash(ctx context.Context) (outcome dialOutcome) {
	defer func() {
		if crash := recover(); crash != nil {
			client.logger.Error("dial cycle crashed; redialing", "panic", fmt.Sprint(crash))
			outcome = allEndpointsFailed
		}
	}()
	return client.dialCycle(ctx)
}

func (client *Client) dialCycle(ctx context.Context) dialOutcome {
	for _, candidate := range client.dialing.endpoints {
		if ctx.Err() != nil {
			return allEndpointsFailed
		}
		conn, err := client.connect(ctx, candidate)
		if err != nil {
			client.logger.Info("endpoint failed", "endpoint", candidate.base, "error", err.Error())
			continue
		}
		return client.serveUntilClosed(ctx, conn, candidate)
	}
	return allEndpointsFailed
}

func (client *Client) serveUntilClosed(ctx context.Context, conn *websocket.Conn, active endpoint) dialOutcome {
	defer func() { _ = conn.CloseNow() }()
	client.setActiveEndpoint(active)
	closeCode := client.serve(ctx, conn)
	client.logger.Info("disconnected", "close_code", int(closeCode))
	if closeCode == wire.CloseSuperseded {
		return superseded
	}
	return served
}

func (client *Client) connect(ctx context.Context, candidate endpoint) (*websocket.Conn, error) {
	dialCtx, cancelDial := context.WithTimeout(ctx, connectTimeoutSeconds*time.Second)
	defer cancelDial()
	conn, _, err := websocket.Dial(dialCtx, candidate.socketURL, &websocket.DialOptions{HTTPClient: candidate.httpClient}) //nolint:bodyclose // the library closes the handshake body
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}
	conn.SetReadLimit(maxInboundFrameBytes)
	helloOK, err := client.handshake(ctx, conn)
	if err != nil {
		_ = conn.CloseNow()
		return nil, fmt.Errorf("handshake: %w", err)
	}
	client.logger.Info("hello_ok", "machine", helloOK.Name, "endpoint", candidate.base, "server_version", helloOK.ServerVersion)
	client.adoptEndpointList(helloOK.Endpoints)
	return conn, nil
}

func (client *Client) handshake(ctx context.Context, conn *websocket.Conn) (wire.HelloOK, error) {
	helloCtx, cancelHello := context.WithTimeout(ctx, helloTimeoutSeconds*time.Second)
	defer cancelHello()
	hello, err := wire.Encode(wire.Hello{
		Credential: client.credential,
		Hostname:   client.hostname,
		Terminals:  client.terminals(),
		Version:    client.version,
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		SHA256:     client.binarySHA256,
		Config:     client.config(),
	})
	if err != nil {
		return wire.HelloOK{}, err
	}
	if err := conn.Write(helloCtx, websocket.MessageText, hello); err != nil {
		return wire.HelloOK{}, err
	}
	messageType, reply, err := conn.Read(helloCtx)
	if err != nil {
		return wire.HelloOK{}, err
	}
	if messageType != websocket.MessageText {
		return wire.HelloOK{}, errors.New("expected hello_ok, got a binary frame")
	}
	message, err := wire.Decode(reply)
	if err != nil {
		return wire.HelloOK{}, err
	}
	helloOK, isHelloOK := message.(wire.HelloOK)
	if !isHelloOK {
		return wire.HelloOK{}, fmt.Errorf("expected hello_ok, got %q", message.Type())
	}
	return helloOK, nil
}

func (client *Client) serve(ctx context.Context, conn *websocket.Conn) websocket.StatusCode {
	sessionCtx, endSession := context.WithCancel(ctx)
	session := newSession()
	var writer sync.WaitGroup
	writer.Go(func() {
		if err := session.writeFrames(sessionCtx, conn); err != nil && sessionCtx.Err() == nil {
			client.logger.Info("write failed", "error", err.Error())
			endSession()
		}
	})
	defer func() {
		close(session.ended)
		endSession()
		writer.Wait()
	}()
	for _, hook := range client.connectHooks {
		if err := callSurvivingAPanic(func() error { hook(sessionCtx, session); return nil }); err != nil {
			client.logger.Error("connect hook failed", "error", err.Error())
		}
	}
	for {
		messageType, frame, err := conn.Read(sessionCtx)
		if err != nil {
			client.logger.Info("connection lost", "error", err.Error())
			return websocket.CloseStatus(err)
		}
		if messageType == websocket.MessageBinary {
			client.dispatchFrame(sessionCtx, session, frame)
			continue
		}
		message, err := wire.Decode(frame)
		switch {
		case errors.Is(err, wire.ErrInvalidMessage):
			client.logger.Warn("control message does not fit its type", "error", err.Error())
		case err != nil:
			client.logger.Warn("malformed control frame; closing connection")
			_ = conn.Close(websocket.StatusUnsupportedData, "malformed control frame")
			return websocket.StatusUnsupportedData
		default:
			client.dispatch(sessionCtx, session, message)
		}
	}
}

func (client *Client) dispatch(ctx context.Context, session *Session, message wire.Message) {
	handler, handled := client.handlers[message.Type()]
	if !handled {
		client.logger.Debug("ignoring control message", "type", message.Type())
		return
	}
	if err := callSurvivingAPanic(func() error { return handler(ctx, session, message) }); err != nil {
		client.logger.Error("control message failed", "type", message.Type(), "error", err.Error())
	}
}

func (client *Client) dispatchFrame(ctx context.Context, session *Session, frame []byte) {
	terminalID, payload, err := wire.DecodeFrame(frame)
	if err != nil || client.frameHandler == nil {
		return
	}
	if err := callSurvivingAPanic(func() error { return client.frameHandler(ctx, session, terminalID, payload) }); err != nil {
		client.logger.Error("binary frame failed", "terminal_id", terminalID, "error", err.Error())
	}
}

func callSurvivingAPanic(call func() error) (err error) {
	defer func() {
		if crash := recover(); crash != nil {
			err = fmt.Errorf("panic: %v", crash)
		}
	}()
	return call()
}
