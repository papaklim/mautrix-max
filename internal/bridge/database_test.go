package bridge

import (
	"path/filepath"
	"testing"
	"time"

	"maunium.net/go/mautrix/id"
)

func TestDatabaseSQLiteCRUD(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := InitDatabase("sqlite:" + dbPath)
	if err != nil {
		t.Fatalf("InitDatabase failed: %v", err)
	}
	defer func() { _ = db.Close() }()

	// 1. Users CRUD
	mxid := id.UserID("@alice:example.com")
	if err := db.SaveUser(&DBUser{
		MXID:          mxid,
		MaxViewerID:   123456,
		Phone:         "+79990001122",
		Token:         "tok-secret",
		DeviceID:      "dev-1",
		ControlRoomID: id.RoomID("!ctrl:example.com"),
		SpaceRoomID:   id.RoomID("!space:example.com"),
		IsAuthed:      true,
	}); err != nil {
		t.Fatalf("SaveUser failed: %v", err)
	}

	gotUser, err := db.GetUser(mxid)
	if err != nil || gotUser == nil {
		t.Fatalf("GetUser failed: %v", err)
	}
	if gotUser.MaxViewerID != 123456 || !gotUser.IsAuthed || gotUser.ControlRoomID != "!ctrl:example.com" {
		t.Fatalf("unexpected user data: %+v", gotUser)
	}

	authed, err := db.GetAllAuthedUsers()
	if err != nil || len(authed) != 1 {
		t.Fatalf("expected 1 authed user, got %d (err=%v)", len(authed), err)
	}

	// 2. Portals CRUD (including avatar_hash)
	portal := &DBPortal{
		ChatID:       777,
		ReceiverMXID: mxid,
		RoomID:       id.RoomID("!portal777:example.com"),
		Title:        "Test Dialog",
		Avatar:       "https://i.oneme.ru/i?r=abc",
		BadgedAvatar: "mxc://example.com/badged",
		AvatarHash:   "deadbeef0123456789",
		Topic:        "Topic",
		ChatType:     "DIALOG",
		FirstMsgID:   10,
		LastMsgID:    20,
		Ignored:      false,
	}
	if err := db.SavePortal(portal); err != nil {
		t.Fatalf("SavePortal failed: %v", err)
	}

	gotPortal, err := db.GetPortal(777, mxid)
	if err != nil || gotPortal == nil {
		t.Fatalf("GetPortal failed: %v", err)
	}
	if gotPortal.AvatarHash != "deadbeef0123456789" || gotPortal.BadgedAvatar != "mxc://example.com/badged" {
		t.Fatalf("portal avatar fields mismatch: %+v", gotPortal)
	}

	byRoom, err := db.GetPortalByRoomID("!portal777:example.com")
	if err != nil || byRoom == nil || byRoom.ChatID != 777 || byRoom.AvatarHash != "deadbeef0123456789" {
		t.Fatalf("GetPortalByRoomID mismatch: %+v (err=%v)", byRoom, err)
	}

	// 3. Message mappings
	if err := db.SaveMessageMapping(5001, "!portal777:example.com", "$evt5001", 777, mxid); err != nil {
		t.Fatalf("SaveMessageMapping failed: %v", err)
	}
	gotEvt, err := db.GetEventIDForMaxMsgID(5001, "!portal777:example.com")
	if err != nil || gotEvt != "$evt5001" {
		t.Fatalf("expected $evt5001, got %q (err=%v)", gotEvt, err)
	}
	gotMaxID, err := db.GetMaxMsgIDForEventID("$evt5001")
	if err != nil || gotMaxID != 5001 {
		t.Fatalf("expected 5001, got %d (err=%v)", gotMaxID, err)
	}

	// 4. Contacts + presence
	if err := db.SaveContactFull(9001, "Ivan Petrov", "https://i.oneme.ru/i?r=p1", "mxc://example.com/ivan"); err != nil {
		t.Fatalf("SaveContactFull failed: %v", err)
	}
	cName, cAv, err := db.GetContact(9001)
	if err != nil || cName != "Ivan Petrov" || cAv != "https://i.oneme.ru/i?r=p1" {
		t.Fatalf("GetContact mismatch: name=%q av=%q err=%v", cName, cAv, err)
	}
	cMXC, err := db.GetContactAvatarMXC(9001)
	if err != nil || cMXC != "mxc://example.com/ivan" {
		t.Fatalf("GetContactAvatarMXC mismatch: %q (err=%v)", cMXC, err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	if err := db.SaveContactPresence(9001, 1, now, now); err != nil {
		t.Fatalf("SaveContactPresence failed: %v", err)
	}
	st, _, _, err := db.GetContactPresence(9001)
	if err != nil || st != 1 {
		t.Fatalf("GetContactPresence mismatch: st=%d err=%v", st, err)
	}

	// 5. Active polls
	poll := ActivePollItem{
		ChatID:    777,
		MessageID: 8888,
		PollID:    9999,
		SenderID:  123456,
		EventID:   "$poll8888",
		LastSeen:  time.Now().UTC(),
	}
	if err := db.SaveActivePoll(poll); err != nil {
		t.Fatalf("SaveActivePoll failed: %v", err)
	}
	polls, err := db.GetAllActivePolls()
	if err != nil || len(polls) != 1 || polls[0].MessageID != 8888 {
		t.Fatalf("GetAllActivePolls mismatch: %+v (err=%v)", polls, err)
	}
	if err := db.DeleteActivePoll(8888); err != nil {
		t.Fatalf("DeleteActivePoll failed: %v", err)
	}

	// 6. Delete portal
	if err := db.DeletePortal(777, mxid); err != nil {
		t.Fatalf("DeletePortal failed: %v", err)
	}
	if p, _ := db.GetPortal(777, mxid); p != nil {
		t.Fatalf("expected portal to be deleted, got %+v", p)
	}
}
