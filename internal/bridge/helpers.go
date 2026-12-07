package bridge

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"fmt"
	"log"
	mrand "math/rand"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/papaklim/mautrix-max/internal/cache"
	maxgo "github.com/papaklim/mautrix-max/pkg/maxgo"
	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/appservice"
	"maunium.net/go/mautrix/id"
)

//go:embed bot_avatar.png
var defaultBotAvatarBytes []byte

var (
	as          *appservice.AppService
	isDebugMode = os.Getenv("DEBUG") == "true" || os.Getenv("LOG_LEVEL") == "debug"
	// sentCIDs хранит CID пакетов, отправленных нами в MAX.
	// Когда MAX возвращает эхо с тем же CID — мы создаём портал, но не дублируем текст в Matrix.
	sentCIDs = cache.NewTTLCache[int64, bool](10000, 15*time.Minute)
	// processedMsgIDs предотвращает дублирование сообщений при backfill.
	processedMsgIDs = cache.NewTTLCache[string, bool](50000, 24*time.Hour)
	lastEditedTexts = cache.NewTTLCache[int64, string](20000, 24*time.Hour)
	sentPhotoTokens = cache.NewTTLCache[string, bool](5000, 15*time.Minute)
	sentFileTokens  = cache.NewTTLCache[string, bool](5000, 15*time.Minute)
	// contactNames: chatID (int64) -> имя контакта (string)
	contactNames sync.Map
	// chatToUserID: dialog chatID (int64) -> реальный account userID (int64) из message.sender.
	// ВАЖНО: в MAX chatId (ID диалога) ≠ userId (ID аккаунта собеседника).
	// chatId из Opcode 128 — это ID диалога.
	// message.sender из входящего сообщения — это настоящий userID контакта.
	// Только userID подходит для запросов Opcode 32 (GetContacts).
	chatToUserID sync.Map
	botClient    *mautrix.Client
)

func debugLog(format string, v ...any) {
	if isDebugMode {
		log.Printf(format, v...)
	}
}

// getKnownContactTitleForUser возвращает имя контакта для конкретного пользователя u
func getKnownContactTitleForUser(u *User, chatID int64) (string, bool) {
	if u != nil {
		if title := u.GetPortalTitle(chatID); title != "" && !strings.HasPrefix(title, "Пользователь ") && !strings.HasPrefix(title, "Чат ") {
			return title, true
		}
		if chatID < 0 {
			if title := u.GetPortalTitle(-chatID); title != "" && !strings.HasPrefix(title, "Пользователь ") && !strings.HasPrefix(title, "Чат ") {
				return title, true
			}
		}

		// Вычисляем partnerID для 1-on-1 диалога строго по сессии u
		var partnerID int64
		if mappedUID, ok := u.ChatToUserID.Load(chatID); ok {
			if uid, okUID := mappedUID.(int64); okUID && uid > 0 {
				partnerID = uid
			}
		}
		if partnerID == 0 && u.MaxViewerID != 0 && chatID > 0 {
			partnerID = u.MaxViewerID ^ chatID
		}

		if partnerID != 0 {
			if name, ok := contactNames.Load(partnerID); ok && name.(string) != "" {
				if !strings.HasPrefix(name.(string), "Пользователь ") {
					return name.(string), true
				}
			}
			if globalDB != nil {
				if name, _, err := globalDB.GetContact(partnerID); err == nil && name != "" {
					contactNames.Store(partnerID, name)
					return name, true
				}
			}
		}
	}

	// Поиск прямого контакта по chatID (публичные каналы/боты или direct UID)
	if name, ok := contactNames.Load(chatID); ok && name.(string) != "" {
		if !strings.HasPrefix(name.(string), "Пользователь ") {
			return name.(string), true
		}
	}
	if chatID < 0 {
		if name, ok := contactNames.Load(-chatID); ok && name.(string) != "" {
			if !strings.HasPrefix(name.(string), "Пользователь ") {
				return name.(string), true
			}
		}
	}
	if globalDB != nil && chatID > 0 {
		if name, _, err := globalDB.GetContact(chatID); err == nil && name != "" {
			contactNames.Store(chatID, name)
			return name, true
		}
	}

	return "", false
}

// getContactTitleForUser возвращает имя контакта для пользователя с корректным fallback
func getContactTitleForUser(u *User, chatID int64) string {
	if name, ok := getKnownContactTitleForUser(u, chatID); ok && name != "" {
		return name
	}
	if u != nil && chatID > 0 && u.MaxViewerID != 0 {
		partnerID := u.MaxViewerID ^ chatID
		if partnerID != 0 {
			return fmt.Sprintf("Пользователь %d", partnerID)
		}
	}
	if chatID > 0 {
		return fmt.Sprintf("Пользователь %d", chatID)
	}
	return fmt.Sprintf("Чат %d", -chatID)
}

// getKnownContactTitle возвращает имя контакта из глобального кэша без подмешивания чужих сессий
func getKnownContactTitle(chatID int64) (string, bool) {
	if uidVal, ok := chatToUserID.Load(chatID); ok {
		if uid, ok := uidVal.(int64); ok && uid != 0 {
			if name, ok := contactNames.Load(uid); ok && name.(string) != "" {
				if !strings.HasPrefix(name.(string), "Пользователь ") {
					return name.(string), true
				}
			}
			if globalDB != nil {
				if name, _, err := globalDB.GetContact(uid); err == nil && name != "" {
					contactNames.Store(uid, name)
					return name, true
				}
			}
		}
	}
	if name, ok := contactNames.Load(chatID); ok && name.(string) != "" {
		if !strings.HasPrefix(name.(string), "Пользователь ") {
			return name.(string), true
		}
	}
	if chatID < 0 {
		if name, ok := contactNames.Load(-chatID); ok && name.(string) != "" {
			if !strings.HasPrefix(name.(string), "Пользователь ") {
				return name.(string), true
			}
		}
	}
	if globalDB != nil && chatID > 0 {
		if name, _, err := globalDB.GetContact(chatID); err == nil && name != "" {
			contactNames.Store(chatID, name)
			return name, true
		}
	}
	return "", false
}

// getContactTitle возвращает имя контакта из кэша или по умолчанию — "Пользователь {ID}" / "Чат {ID}"
func getContactTitle(chatID int64) string {
	if name, ok := getKnownContactTitle(chatID); ok {
		return name
	}
	if chatID > 0 {
		return fmt.Sprintf("Пользователь %d", chatID)
	}
	return fmt.Sprintf("Чат %d", -chatID)
}

func parseMaxInt64(v interface{}) int64 {
	if v == nil {
		return 0
	}
	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	case float64:
		return int64(val)
	case uint64:
		return int64(val)
	case string:
		var n int64
		fmt.Sscanf(val, "%d", &n)
		return n
	case *maxgo.MaxExtValue:
		if val != nil {
			return val.Value
		}
	case maxgo.MaxExtValue:
		return val.Value
	case map[string]interface{}:
		if innerVal, ok := val["Value"]; ok {
			return parseMaxInt64(innerVal)
		}
	default:
		str := fmt.Sprintf("%v", v)
		var n int64
		fmt.Sscanf(str, "%d", &n)
		return n
	}
	return 0
}


func parseMaxString(v interface{}) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case []byte:
		return string(val)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func ptr[T any](v T) *T { return &v }

func resolveHomeserverURL() string {
	if hs := os.Getenv("HOMESERVER_URL"); hs != "" {
		return hs
	}
	if as != nil && as.BotIntent() != nil && as.BotIntent().Client != nil && as.BotIntent().Client.HomeserverURL != nil {
		if hsStr := as.BotIntent().Client.HomeserverURL.String(); hsStr != "" {
			return hsStr
		}
	}
	if AppConfig.Homeserver.Address != "" {
		return AppConfig.Homeserver.Address
	}
	return DefaultHomeserverURL
}

func getOrRegisterDynamicDeviceID(ctx context.Context, cli *mautrix.Client) id.DeviceID {
	if AppConfig.Appservice.BotDeviceID != "" {
		return id.DeviceID(AppConfig.Appservice.BotDeviceID)
	}
	return id.DeviceID("MAX_BRIDGE_BOT")
}

// generateMaxDeviceID генерирует новый UUID v4 для MAX.
func generateMaxDeviceID() string {
	var buf [16]byte
	_, err := rand.Read(buf[:])
	if err != nil {
		// В случае временной недоступности криптографической энтропии используем time-based PRNG
		r := mrand.New(mrand.NewSource(time.Now().UnixNano()))
		_, _ = r.Read(buf[:])
	}
	// UUID v4
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16])
}

func ensureDeviceRegistered(ctx context.Context, cli *mautrix.Client, deviceID id.DeviceID) {
	err := cli.SetDeviceInfo(ctx, deviceID, &mautrix.ReqDeviceInfo{
		DisplayName: fmt.Sprintf("%s Device", BotDisplayName),
	})
	if err != nil {
		log.Printf(" [Device Registration Info] %v", err)
	} else {
		log.Printf(" [Device Registered] Successfully ensured DeviceID='%s' on Synapse!", deviceID)
	}
}

func ensureBotProfile(ctx context.Context, cli *mautrix.Client) {
	_ = cli.SetDisplayName(ctx, BotDisplayName)
	avMXC := GetBotAvatarMXC()
	if avMXC == "" {
		prof, err := cli.GetProfile(ctx, as.BotMXID())
		if err == nil && prof != nil && !prof.AvatarURL.IsEmpty() {
			BotAvatarMXC = string(prof.AvatarURL.CUString())
			avMXC = BotAvatarMXC
			log.Printf(" [Bot Profile] Loaded existing bot avatar from Synapse: %s", BotAvatarMXC)
		} else if len(defaultBotAvatarBytes) > 0 {
			resp, errUpload := cli.UploadMedia(ctx, mautrix.ReqUploadMedia{
				Content:       bytes.NewReader(defaultBotAvatarBytes),
				ContentLength: int64(len(defaultBotAvatarBytes)),
				ContentType:   "image/png",
				FileName:      "bot_avatar.png",
			})
			if errUpload == nil && resp != nil && !resp.ContentURI.IsEmpty() {
				BotAvatarMXC = string(resp.ContentURI.CUString())
				avMXC = BotAvatarMXC
				log.Printf(" [Bot Profile] Uploaded embedded bot avatar to Synapse: %s", BotAvatarMXC)
			}
		}
	}
	if avMXC != "" {
		parsedURI, err := id.ParseContentURI(avMXC)
		if err == nil {
			_ = cli.SetAvatarURL(ctx, parsedURI)
		}
	}
	log.Printf(" [Bot Profile Updated] Name='%s', Avatar='%s'", BotDisplayName, avMXC)
}

func autoJoinAllInvitedRooms(ctx context.Context) {
	joined, err := as.BotIntent().JoinedRooms(ctx)
	if err == nil && joined != nil {
		log.Printf("[Bot Joined Rooms] Bot @maxbot is currently joined in %d rooms", len(joined.JoinedRooms))
		for _, roomID := range joined.JoinedRooms {
			disableCallsInRoom(ctx, roomID, "")
		}
	}

	roomToChatID.Range(func(key, value interface{}) bool {
		if roomID, ok := key.(id.RoomID); ok && roomID != "" {
			_ = as.BotIntent().EnsureJoined(ctx, roomID)
			disableCallsInRoom(ctx, roomID, "")
		}
		return true
	})

	if globalUserManager != nil {
		for _, u := range globalUserManager.GetAllUsers() {
			u.mu.RLock()
			for _, pRoomID := range u.PortalRooms {
				if pRoomID != "" {
					disableCallsInRoom(ctx, pRoomID, u.MXID)
				}
			}
			u.mu.RUnlock()
			if ctrlRoom := u.GetControlRoom(); ctrlRoom != "" {
				_ = as.BotIntent().EnsureJoined(ctx, ctrlRoom)
				disableCallsInRoom(ctx, ctrlRoom, u.MXID)
			}
		}
	}
}

// SetDebugMode включает или отключает подробное отладочное логирование в пакете bridge.
func SetDebugMode(enabled bool) {
	isDebugMode = enabled
}







