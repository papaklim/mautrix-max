package maxgo

import (
	"context"
	"crypto/rand"
	"fmt"
	mrand "math/rand"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

func generateRandomUUIDv4() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		r := mrand.New(mrand.NewSource(time.Now().UnixNano()))
		_, _ = r.Read(buf[:])
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16])
}

func (c *Client) buildInitHandshakePayload() UserAgentPayload {
	c.mu.Lock()
	if c.maxDeviceID == "" {
		c.maxDeviceID = generateRandomUUIDv4()
	}
	devID := c.maxDeviceID
	appVer := c.appVersion
	c.mu.Unlock()
	if appVer == "" {
		appVer = DefaultAppVersion
	}

	payload := UserAgentPayload{}
	payload.UserAgent.DeviceType = "WEB"
	payload.UserAgent.PushDeviceType = "WEBPUSH"
	payload.UserAgent.Locale = "ru"
	payload.UserAgent.DeviceLocale = "ru"
	payload.UserAgent.OSVersion = "Mac OS 10.15.7"
	payload.UserAgent.DeviceName = "Macintosh"
	payload.UserAgent.HeaderUserAgent = DefaultUA
	payload.UserAgent.IsPWA = false
	payload.UserAgent.AppVersion = appVer
	payload.UserAgent.Screen = "1920x1080"
	payload.UserAgent.Timezone = "Europe/Moscow"
	payload.DeviceID = devID
	return payload
}

func (c *Client) sendInitHandshakeSync(ctx context.Context, conn *websocket.Conn) error {
	payload := c.buildInitHandshakePayload()
	_, err := c.sendRawPacketWithResponse(ctx, conn, 0, OpcodeInit, payload, false)
	return err
}

// SendInitHandshake sends the initial client metadata handshake (Opcode 6).
func (c *Client) SendInitHandshake() error {
	payload := c.buildInitHandshakePayload()
	return c.SendPacket(0, OpcodeInit, payload)
}

// RequestCaptchaLink requests a captcha verification link for the given phone number.
func (c *Client) RequestCaptchaLink(phone string) error {
	if !strings.HasPrefix(phone, "+") {
		phone = "+" + phone
	}
	payload := AuthPayload{
		Source:     "auth",
		Identifier: phone,
		AppKey:     c.appKey,
	}
	return c.SendPacket(0, OpcodeAuth, payload)
}

// SMSRequestPayload is the request payload for starting SMS authentication (Opcode 17).
type SMSRequestPayload struct {
	Mode  []byte `msgpack:"mode,omitempty"`
	Type  string `msgpack:"type"`
	Phone string `msgpack:"phone"`
	Token string `msgpack:"token,omitempty"`
}

// RequestSMS requests an SMS verification code for phone using an optional captcha token (Opcode 17).
func (c *Client) RequestSMS(phone string, captchaToken string) error {
	if !strings.HasPrefix(phone, "+") {
		phone = "+" + phone
	}

	payload := SMSRequestPayload{
		Mode:  []byte{0x08, 0x01},
		Type:  "START_AUTH",
		Phone: phone,
		Token: captchaToken,
	}
	return c.SendPacket(0, OpcodeRequestSMS, payload)
}

// VerifySMS submits the SMS verification code against the login session token (Opcode 18).
func (c *Client) VerifySMS(token string, code string) error {
	payload := VerifySMSPayload{
		Token:         token,
		VerifyCode:    code,
		AuthTokenType: "CHECK_CODE",
	}
	return c.SendPacket(0, OpcodeVerifySMS, payload)
}

// SendAuth authenticates the WebSocket session using a login token (Opcode 19) and waits for confirmation.
func (c *Client) SendAuth(token string) error {
	readyCh := make(chan struct{})
	c.mu.Lock()
	c.authToken = token
	conn := c.conn
	online := c.isOnline.Load() && !c.isClosed && conn != nil
	if online {
		c.authReady = readyCh
	}
	c.mu.Unlock()

	if !online {
		if err := c.EnsureConnected(); err != nil {
			return err
		}
		if c.IsReady() {
			return nil
		}
		c.mu.Lock()
		conn = c.conn
		if c.conn == nil || !c.isOnline.Load() || c.isClosed {
			c.mu.Unlock()
			return fmt.Errorf("websocket is not connected")
		}
		c.authReady = readyCh
		c.mu.Unlock()
	}

	payload := LoginTokenPayload{
		Token:       token,
		Interactive: true,
		ChatsCount:  40,
	}
	authCtx, cancel := context.WithTimeout(c.lifecycleContext(nil), 15*time.Second)
	defer cancel()
	if _, err := c.sendRawPacketWithResponse(authCtx, conn, 0, OpcodeLoginToken, payload, false); err != nil {
		c.mu.Lock()
		if c.authReady == readyCh {
			c.authReady = nil
		}
		c.mu.Unlock()
		return err
	}
	c.markAuthReady(readyCh)
	return nil
}

// SendSessionAuth authenticates the session using token. It is an alias for SendAuth.
func (c *Client) SendSessionAuth(token string) error {
	return c.SendAuth(token)
}
