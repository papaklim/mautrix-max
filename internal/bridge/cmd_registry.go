package bridge

import (
	"context"
	"log"
	"strings"

	maxgo "github.com/papaklim/mautrix-max/pkg/maxgo"
	"maunium.net/go/mautrix/event"
)

type commandContext struct {
	ctx      context.Context
	u        *User
	client   *maxgo.Client
	evt      *event.Event
	cmdClean string
}

type commandGroup struct {
	name    string
	handler func(c *commandContext) bool
}

var controlCommandGroups = []commandGroup{
	{name: "auth", handler: handleAuthCommands},
	{name: "admin", handler: handleAdminCommands},
	{name: "portals", handler: handlePortalCommands},
}

// handleControlRoomCommands обрабатывает команды управления ботом в служебной/DM комнате управления или сервисные команды из порталов.
func handleControlRoomCommands(ctx context.Context, u *User, evt *event.Event, body string) bool {
	if !HasPermission(evt.Sender, PermissionUser) {
		log.Printf("[Permissions] Ignored unauthorized command attempt from %s", evt.Sender)
		sendEncryptedNotice(ctx, evt.RoomID, "<b>Доступ запрещен</b>: у вашего аккаунта нет прав на использование моста.")
		return true
	}

	if u == nil {
		u = globalUserManager.GetUserByMXID(evt.Sender, true)
	}

	var client *maxgo.Client
	if u != nil && u.MaxClient != nil && u.MaxClient.IsConnected() {
		client = u.MaxClient
	}

	cmdClean := strings.TrimSpace(body)
	cmdClean = strings.TrimPrefix(cmdClean, "!")
	cmdClean = strings.TrimPrefix(cmdClean, "/")
	cmdClean = strings.TrimSpace(cmdClean)

	c := &commandContext{
		ctx:      ctx,
		u:        u,
		client:   client,
		evt:      evt,
		cmdClean: cmdClean,
	}

	for _, group := range controlCommandGroups {
		if group.handler(c) {
			return true
		}
	}
	return false
}
