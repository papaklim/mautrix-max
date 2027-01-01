package bridge

import (
	"context"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/papaklim/mautrix-max/pkg/maxgo"
	"maunium.net/go/mautrix/id"
)

// sessionRejected returns true only when MAX explicitly reports a revoked or invalid login token.
// Transient network errors, proto.state, or non-auth opcodes must never wipe a saved login.
func sessionRejected(pkt *maxgo.Packet) bool {
	if pkt == nil || pkt.Cmd != 3 {
		return false
	}
	payload, _ := pkt.Payload.(map[string]interface{})
	code, _ := payload["error"].(string)
	msg, _ := payload["message"].(string)
	if code == "auth.token-invalid" {
		return true
	}
	switch pkt.Opcode {
	case maxgo.OpcodeLoginToken, maxgo.OpcodeAuth, maxgo.OpcodeSessionAuth:
		return code == "login.token" ||
			code == "login.token-invalid" ||
			code == "login.token-expired" ||
			code == "FAIL_LOGIN_TOKEN" ||
			msg == "FAIL_LOGIN_TOKEN" ||
			strings.HasPrefix(msg, "FAIL_LOGIN_TOKEN:")
	}
	return false
}

// ExpireSession clears the rejected MAX token while preserving MaxViewerID, Phone, and portal links
// so the user can re-authenticate in place without losing existing bindings.
func (u *User) ExpireSession() {
	if u == nil {
		return
	}
	u.StopClient()
	u.mu.Lock()
	u.Token = ""
	u.IsAuthed = false
	_ = u.saveToDBLocked()
	u.mu.Unlock()
	log.Printf("[User %s] Session expired (token cleared, viewer/portals preserved).", u.MXID)
}

type catchupMsg struct {
	id  int64
	ts  int64
	raw map[string]interface{}
}

func filterMissedHistoryMessages(payloadMap map[string]interface{}, lastKnownMsgID int64, roomID id.RoomID) []catchupMsg {
	if payloadMap == nil || lastKnownMsgID <= 0 {
		return nil
	}
	var rawList []interface{}
	for _, key := range []string{"messages", "history", "items", "msgs"} {
		if list, ok := payloadMap[key].([]interface{}); ok {
			rawList = list
			break
		}
	}
	if len(rawList) == 0 {
		return nil
	}

	seen := make(map[int64]bool, len(rawList))
	missed := make([]catchupMsg, 0, len(rawList))
	for _, item := range rawList {
		mMap, ok := item.(map[string]interface{})
		if !ok || mMap == nil {
			continue
		}
		mid := parseMaxInt64(mMap["id"])
		if mid <= lastKnownMsgID || seen[mid] {
			continue
		}
		if roomID != "" && getEventIDForMaxMsgID(mid, roomID) != "" {
			continue
		}
		ts := parseMaxInt64(mMap["time"])
		if ts == 0 {
			ts = parseMaxInt64(mMap["date"])
		}
		seen[mid] = true
		missed = append(missed, catchupMsg{id: mid, ts: ts, raw: mMap})
	}

	sort.Slice(missed, func(i, j int) bool {
		if missed[i].ts != missed[j].ts {
			return missed[i].ts < missed[j].ts
		}
		return missed[i].id < missed[j].id
	})
	return missed
}

// CatchUpMissedMessages fetches recent messages for active portals after reconnect/restart
// and delivers any messages newer than the portal's last known MAX message ID.
func (u *User) CatchUpMissedMessages(ctx context.Context) {
	if u == nil {
		return
	}
	type target struct {
		chatID      int64
		roomID      id.RoomID
		lastKnownID int64
	}

	u.mu.RLock()
	client := u.MaxClient
	authed := u.IsAuthed
	targets := make([]target, 0, len(u.PortalRooms))
	for cid, rid := range u.PortalRooms {
		if cid == 0 || rid == "" || u.PortalIgnored[cid] {
			continue
		}
		lastID := u.PortalLastMsgID[cid]
		if lastID > 0 {
			targets = append(targets, target{chatID: cid, roomID: rid, lastKnownID: lastID})
		}
	}
	u.mu.RUnlock()

	if !authed || client == nil || !client.IsConnected() || len(targets) == 0 {
		return
	}

	const catchupPageSize = 30
	for _, t := range targets {
		if ctx.Err() != nil || !client.IsConnected() {
			return
		}
		fetchCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		pkt, err := client.GetMessagesSync(fetchCtx, t.chatID, 0, 0, catchupPageSize)
		cancel()
		if err != nil {
			log.Printf("[CatchUp WARN] Failed to fetch recent messages for ChatID=%d: %v", t.chatID, err)
			continue
		}
		payloadMap, _ := pkt.Payload.(map[string]interface{})
		missed := filterMissedHistoryMessages(payloadMap, t.lastKnownID, t.roomID)
		if len(missed) == 0 {
			continue
		}
		log.Printf("[CatchUp] Delivering %d missed message(s) for ChatID=%d (room=%s)", len(missed), t.chatID, t.roomID)
		unlock := lockUserChat(u, t.chatID)
		for _, item := range missed {
			if ctx.Err() != nil {
				break
			}
			handleOpcodeMessage(ctx, u, &maxgo.Packet{
				Opcode: maxgo.OpcodeRecvMessage,
				Cmd:    1,
				Payload: map[string]interface{}{
					"chatId":  t.chatID,
					"message": item.raw,
				},
			})
		}
		unlock()
	}
}
