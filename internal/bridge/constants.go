package bridge

import "time"

const (
	// Matrix Network & Identities
	DefaultHomeserverURL    = "http://matrix-synapse:8008"
	DefaultHomeserverDomain = "example.com"
	BotUserID               = "@maxbot:example.com"
	BotDisplayName          = "MAX Бот"
)

var (
	BotAvatarMXC = ""
)

const (

	// MAX Chat ID Constants
	SavedMessagesVirtualChatID int64 = 0
	MaxSystemBotUserID         int64 = 543835

	// UI Titles & Labels
	SavedMessagesTitle = "Избранное"
	MaxSystemBotTitle  = "MAX"
	DefaultSpaceName   = "MAX (%s)"
	ControlRoomAlias   = "maxbot"

	// Timeouts
	OpcodeTimeout             = 10 * time.Second
	GroupReactionSyncLimit    = 25
	GroupReactionSyncCooldown = 60 * time.Second
	MediaUploadTimeout = 30 * time.Second

	// Default Ports
	DefaultHttpPort = 29318
)

func isSavedMessagesChatIDForUser(u *User, chatID int64) bool {
	if chatID == 0 {
		return true
	}
	if u != nil && u.MaxViewerID != 0 {
		return chatID == u.MaxViewerID
	}
	return false
}

func getSavedMessagesChatIDForUser(u *User) int64 {
	if u != nil && u.MaxViewerID != 0 {
		return u.MaxViewerID
	}
	return 0
}

func isMaxSystemBotChatIDForUser(u *User, chatID int64) bool {
	if chatID == MaxSystemBotUserID {
		return true
	}
	if u != nil && u.MaxViewerID != 0 {
		return chatID == (u.MaxViewerID ^ MaxSystemBotUserID)
	}
	if u == nil && globalUserManager != nil {
		globalUserManager.mu.RLock()
		defer globalUserManager.mu.RUnlock()
		for _, existingUser := range globalUserManager.users {
			if existingUser != nil && existingUser.MaxViewerID != 0 {
				if chatID == (existingUser.MaxViewerID ^ MaxSystemBotUserID) {
					return true
				}
			}
		}
	}
	return false
}

func getMaxSystemBotChatIDForUser(u *User) int64 {
	if u != nil && u.MaxViewerID != 0 {
		return u.MaxViewerID ^ MaxSystemBotUserID
	}
	return MaxSystemBotUserID
}


