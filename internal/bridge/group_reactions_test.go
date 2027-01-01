package bridge

import (
	"testing"

	"maunium.net/go/mautrix/id"
)

func TestGetRecentMaxMsgIDsForRoom(t *testing.T) {
	db := initTestDB(t)
	const room id.RoomID = "!group:example.test"
	for _, mid := range []int64{10, 30, 20, 40} {
		if err := db.SaveMessageMapping(mid, room, id.EventID("$evt_"+string(rune('a'+mid%20))), -55, "@max_1:example.test"); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SaveMessageMapping(99, "!other:example.test", "$other", -66, "@max_1:example.test"); err != nil {
		t.Fatal(err)
	}

	got, err := db.GetRecentMaxMsgIDsForRoom(room, 3)
	if err != nil {
		t.Fatalf("GetRecentMaxMsgIDsForRoom failed: %v", err)
	}
	want := []int64{40, 30, 20}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %d, want %d (full: %v)", i, got[i], want[i], got)
		}
	}
}
