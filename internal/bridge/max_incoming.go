package bridge

import (
	"context"
	"fmt"
	"log"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/appservice"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

// handleIncomingMAXLocation bridges a MAX geolocation attachment into a Matrix m.location event.
func handleIncomingMAXLocation(ctx context.Context, roomID id.RoomID, lat, lon float64, msgID int64, intent *appservice.IntentAPI, ts int64) {
	geoURI := fmt.Sprintf("geo:%.6f,%.6f", lat, lon)
	content := map[string]interface{}{
		"msgtype": "m.location",
		"body":    fmt.Sprintf("Location: %.6f, %.6f", lat, lon),
		"geo_uri": geoURI,
		"org.matrix.msc3488.location": map[string]interface{}{
			"uri": geoURI,
		},
		relayedMarkerKey: true,
	}
	var resp *mautrix.RespSendEvent
	var err error
	if ts != 0 {
		resp, err = intent.SendMassagedMessageEvent(ctx, roomID, event.EventMessage, content, ts)
	} else {
		resp, err = intent.SendMessageEvent(ctx, roomID, event.EventMessage, content)
	}
	if err != nil {
		log.Printf("[MAX -> Matrix Location ERROR] %v", err)
	} else if resp != nil {
		selfRelayedEventIDs.Store(resp.EventID, true)
		if msgID != 0 {
			storeMsgIDMapping(resp.EventID, msgID)
		}
		log.Printf("[MAX -> Matrix Location SUCCESS] Sent location (lat=%.6f, lon=%.6f) to room %s (EventID=%s)", lat, lon, roomID, resp.EventID)
	}
}
