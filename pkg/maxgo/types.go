package maxgo

// Protocol opcode constants.
const (
	OpcodePing                 = 1
	OpcodeStartSession         = 2
	OpcodeNavAnalytics         = 5
	OpcodeInit                 = 6
	OpcodeGetProfilesBatch     = 16
	OpcodeRequestSMS           = 17
	OpcodeVerifySMS            = 18
	OpcodeLoginToken           = 19
	OpcodeSessionAuth          = 23
	OpcodeGetPresetAvatars     = 25
	OpcodeStickerSync          = 26
	OpcodeStickerData          = 27
	OpcodeAnimojiAndStickerGet = 28
	OpcodeGetChats             = 32
	OpcodeGetMessages          = 49
	OpcodeContactAdd           = 34
	OpcodeSearchByPhone        = 46
	OpcodeGetChat              = 49
	OpcodeReadMessage          = 50
	OpcodeGetMedia             = 51
	OpcodeDeleteChat           = 52
	OpcodeGetChatsPaged        = 53
	OpcodeClearChat            = 54
	OpcodePinMessage           = 55
	OpcodeJoinChatByLink       = 57
	OpcodeLeaveChat            = 58
	OpcodeMsgSearchGlobal      = 60
	OpcodeGetChatInfo          = 61
	OpcodeSearchLiveStreams    = 62
	OpcodeSendMessage          = 64
	OpcodeUploadTyping         = 65
	OpcodeDeleteMessage        = 66
	OpcodeEditMessage          = 67
	OpcodeCallEdit             = 69
	OpcodeForwardMessage       = 70
	OpcodeGetMessage           = 71
	OpcodeSearchMessages       = 73
	OpcodeChatAction           = 77
	OpcodeCallStart            = 78
	OpcodeCallHistory          = 79
	OpcodeGetUploadURL         = 80
	OpcodeConfirmPhoto         = 81
	OpcodeGetVideoUploadURL    = 82
	OpcodeChatSubscribe        = 85
	OpcodeChatShow             = 86
	OpcodeGetFileUploadURL     = 87
	OpcodeGetFileDownloadURL   = 88
	OpcodeResolveLink          = 89
	OpcodeChatActivity         = 92
	OpcodeReadMessageMark      = 96
	OpcodeConfig               = 101
	OpcodeCheckPassword        = 115
	OpcodeRecvMessage          = 128
	OpcodeNotifTyping          = 129
	OpcodeNotifRead            = 130
	OpcodeNotifContactUpdate   = 131
	OpcodeNotifPresence        = 132
	OpcodeNotifChatUpdate      = 135
	OpcodeNotifIncomingCall    = 137
	OpcodeEmojiRecentSync      = 150
	OpcodeNotifReaction        = 156
	OpcodeMobileLogin          = 158
	OpcodeCallToken            = 158
	OpcodeMsgReactSet          = 178
	OpcodeMsgReactRemove       = 179
	OpcodeGetReactionsBulk     = 180
	OpcodeServerTime           = 200
	OpcodeAuth                 = 224
	OpcodeCaptchaRequest       = 224
	OpcodeGetFolders           = 272
	OpcodeQRAuthRequest        = 288
	OpcodeQRAuthPoll           = 289
	OpcodeQRAuthLogin          = 291
	OpcodeGetFolderChatsSuggestion = 300
	OpcodeGetBanners           = 302
	OpcodeVotePoll             = 304
	OpcodeGetPollVoters        = 305
	OpcodeGetPollUpdates       = 306
)

// Poll settings bitmask flags.
const (
	PollSettingAnonymous              = 1  // Hide voter identities
	PollSettingMultiselect            = 2  // Allow multiple answers
	PollSettingRevote                 = 4  // Allow changing or retracting votes
	PollSettingClosed                 = 8  // Poll is closed
	PollSettingQuiz                   = 16 // Quiz mode with a correct answer
	PollSettingOnlySubscribersCanVote = 32 // Restrict voting to channel subscribers
)

// Poll option bitmask flags.
const (
	PollOptionVoted = 1 // Current user voted for this option
)

// SessionAuthPayload is the payload for session token authentication.
type SessionAuthPayload struct {
	Token     string `msgpack:"token"`
	TokenType string `msgpack:"tokenType"`
}

// UserAgentPayload is the client device metadata sent during the initial handshake (Opcode 6).
type UserAgentPayload struct {
	UserAgent struct {
		DeviceType      string `msgpack:"deviceType"`
		PushDeviceType  string `msgpack:"pushDeviceType,omitempty"`
		Locale          string `msgpack:"locale"`
		DeviceLocale    string `msgpack:"deviceLocale"`
		OSVersion       string `msgpack:"osVersion"`
		DeviceName      string `msgpack:"deviceName,omitempty"`
		HeaderUserAgent string `msgpack:"headerUserAgent"`
		IsPWA           bool   `msgpack:"isPWA"`
		AppVersion      string `msgpack:"appVersion"`
		Screen          string `msgpack:"screen"`
		Timezone        string `msgpack:"timezone"`
	} `msgpack:"userAgent"`
	DeviceID string `msgpack:"deviceId"`
}

// AuthPayload is the request payload for initiating captcha or account authentication (Opcode 224).
type AuthPayload struct {
	Source     string `msgpack:"source"`
	Identifier string `msgpack:"identifier"`
	Token      string `msgpack:"token"`
	AppKey     string `msgpack:"appKey"`
}

// LoginTokenPayload is the request payload for token-based login (Opcode 19).
type LoginTokenPayload struct {
	Token        string `msgpack:"token"`
	ChatsCount   int    `msgpack:"chatsCount"`
	Interactive  bool   `msgpack:"interactive"`
	ChatsSync    int64  `msgpack:"chatsSync"`
	ContactsSync int64  `msgpack:"contactsSync"`
	PresenceSync int64  `msgpack:"presenceSync"`
	DraftsSync   int64  `msgpack:"draftsSync"`
}

// GetMessagesPayload is the request payload for fetching chat message history (Opcode 49).
type GetMessagesPayload struct {
	ChatID      *MaxExtValue `msgpack:"chatId"`
	From        *MaxExtValue `msgpack:"from,omitempty"`
	Forward     int          `msgpack:"forward"`
	Backward    int          `msgpack:"backward"`
	GetMessages bool         `msgpack:"getMessages"`
}

// MobileLoginPayload is the payload for mobile login verification (Opcode 158).
type MobileLoginPayload struct {
	UserID int64  `msgpack:"userId"`
	Value  string `msgpack:"value"`
}

// RequestSMSPayload is an alternate payload for requesting an SMS code.
type RequestSMSPayload struct {
	Phone        string `msgpack:"phone"`
	Type         string `msgpack:"type"`
	Language     string `msgpack:"language"`
	CaptchaToken string `msgpack:"captchaToken,omitempty"`
}

// VerifySMSPayload is the request payload for verifying an SMS code (Opcode 18).
type VerifySMSPayload struct {
	Token         string `msgpack:"token"`
	VerifyCode    string `msgpack:"verifyCode"`
	AuthTokenType string `msgpack:"authTokenType"`
}

// MessageBody represents the content of an outgoing MAX message.
type MessageBody struct {
	Text     string                   `msgpack:"text,omitempty"`
	CID      *MaxExtValue             `msgpack:"cid"`
	Attaches []map[string]interface{} `msgpack:"attaches,omitempty"`
	Link     map[string]interface{}   `msgpack:"link,omitempty"`
}

// SendMessagePayload is the request payload for sending a message (Opcode 64).
type SendMessagePayload struct {
	ChatID  int64       `msgpack:"chatId"`
	Message MessageBody `msgpack:"message"`
}

// GetChatsPayload is the request payload for fetching chats or contact profiles (Opcode 32).
type GetChatsPayload struct {
	Count      int     `msgpack:"count"`
	ContactIDs []int64 `msgpack:"contactIds,omitempty"`
}

// GlobalSearchPayload is the request payload for global search (Opcode 60).
type GlobalSearchPayload struct {
	Query string `msgpack:"query"`
	Count int    `msgpack:"count"`
	Type  string `msgpack:"type"`
}

// GlobalSearchChat describes a chat, group, or channel returned by global search or suggestions.
type GlobalSearchChat struct {
	ID                int64  `json:"id" msgpack:"id"`
	Title             string `json:"title" msgpack:"title"`
	Type              string `json:"type" msgpack:"type"` // "CHANNEL", "CHAT", or "DIALOG"
	Description       string `json:"description,omitempty" msgpack:"description,omitempty"`
	ParticipantsCount int    `json:"participantsCount,omitempty" msgpack:"participantsCount,omitempty"`
	Link              string `json:"link,omitempty" msgpack:"link,omitempty"`
	BaseIconURL       string `json:"baseIconUrl,omitempty" msgpack:"baseIconUrl,omitempty"`
	Access            string `json:"access,omitempty" msgpack:"access,omitempty"`
}

// GlobalSearchResultItem represents a single hit from global search.
type GlobalSearchResultItem struct {
	Chat       *GlobalSearchChat      `json:"chat,omitempty" msgpack:"chat,omitempty"`
	Contact    map[string]interface{} `json:"contact,omitempty" msgpack:"contact,omitempty"`
	Highlights map[string]interface{} `json:"highlights,omitempty" msgpack:"highlights,omitempty"`
}

// FolderChatsSuggestionPayload is the request payload for channel/folder suggestions (Opcode 300).
type FolderChatsSuggestionPayload struct {
	FolderID    string  `msgpack:"folderId"`
	UserChatIDs []int64 `msgpack:"userChatIds"`
}

// ForwardMessagePayload is the request payload for forwarding messages (Opcode 70).
type ForwardMessagePayload struct {
	ChatID     int64   `msgpack:"chatId"`
	MessageIDs []int64 `msgpack:"messageIds"`
}

// IncomingCallPayload represents an incoming call notification (Opcode 137).
type IncomingCallPayload struct {
	CallID   string `msgpack:"callId"`
	ChatID   int64  `msgpack:"chatId"`
	CallerID int64  `msgpack:"callerId"`
	Video    bool   `msgpack:"video"`
	Time     int64  `msgpack:"time"`
}

