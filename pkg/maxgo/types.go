package maxgo

// Константы заголовка пакета и опкодов протокола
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
	OpcodeGetMessages          = 49 // GET_HISTORY / GET_CHAT (Opcode 49)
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
	OpcodeRecvMessage          = 128
	OpcodeNotifTyping          = 129
	OpcodeNotifRead            = 130
	OpcodeNotifContactUpdate   = 131 // Push об изменении профиля контакта (имя, аватарка)
	OpcodeNotifPresence        = 132
	OpcodeNotifChatUpdate      = 135 // Push об изменении группового чата (название, иконка, описание)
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
	OpcodeGetFolderChatsSuggestion = 300
	OpcodeGetBanners           = 302
	OpcodeVotePoll             = 304
	OpcodeGetPollVoters        = 305
	OpcodeGetPollUpdates       = 306
)

// Флаги настроек опроса (битовая маска)
const (
	PollSettingAnonymous              = 1  // Скрывать имена проголосовавших
	PollSettingMultiselect            = 2  // Разрешен выбор нескольких вариантов
	PollSettingRevote                 = 4  // Разрешено менять/отзывать голос
	PollSettingClosed                 = 8  // Опрос закрыт / голосование завершено
	PollSettingQuiz                   = 16 // Викторина (с правильным ответом)
	PollSettingOnlySubscribersCanVote = 32 // Голосовать могут только подписчики
)

// Флаги вариантов ответа в опросе (битовая маска)
const (
	PollOptionVoted = 1 // Голос текущего пользователя отдан за этот вариант
)

type SessionAuthPayload struct {
	Token     string `msgpack:"token"`
	TokenType string `msgpack:"tokenType"`
}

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

type AuthPayload struct {
	Source     string `msgpack:"source"`
	Identifier string `msgpack:"identifier"`
	Token      string `msgpack:"token"`
	AppKey     string `msgpack:"appKey"`
}

type LoginTokenPayload struct {
	Token        string `msgpack:"token"`
	ChatsCount   int    `msgpack:"chatsCount"`
	Interactive  bool   `msgpack:"interactive"`
	ChatsSync    int64  `msgpack:"chatsSync"`
	ContactsSync int64  `msgpack:"contactsSync"`
	PresenceSync int64  `msgpack:"presenceSync"`
	DraftsSync   int64  `msgpack:"draftsSync"`
}

type GetMessagesPayload struct {
	ChatID      *MaxExtValue `msgpack:"chatId"`
	From        *MaxExtValue `msgpack:"from,omitempty"`
	Forward     int          `msgpack:"forward"`
	Backward    int          `msgpack:"backward"`
	GetMessages bool         `msgpack:"getMessages"`
}

type MobileLoginPayload struct {
	UserID int64  `msgpack:"userId"`
	Value  string `msgpack:"value"`
}

type RequestSMSPayload struct {
	Phone        string `msgpack:"phone"`
	Type         string `msgpack:"type"`
	Language     string `msgpack:"language"`
	CaptchaToken string `msgpack:"captchaToken,omitempty"`
}

type VerifySMSPayload struct {
	Token         string `msgpack:"token"`
	VerifyCode    string `msgpack:"verifyCode"`
	AuthTokenType string `msgpack:"authTokenType"`
}

type MessageBody struct {
	Text     string                   `msgpack:"text,omitempty"`
	CID      *MaxExtValue             `msgpack:"cid"`
	Attaches []map[string]interface{} `msgpack:"attaches,omitempty"`
	Link     map[string]interface{}   `msgpack:"link,omitempty"`
}

type SendMessagePayload struct {
	ChatID  int64       `msgpack:"chatId"`
	Message MessageBody `msgpack:"message"`
}

type GetChatsPayload struct {
	Count      int     `msgpack:"count"`
	ContactIDs []int64 `msgpack:"contactIds,omitempty"`
}

type GlobalSearchPayload struct {
	Query string `msgpack:"query"`
	Count int    `msgpack:"count"`
	Type  string `msgpack:"type"`
}

type GlobalSearchChat struct {
	ID                int64  `json:"id" msgpack:"id"`
	Title             string `json:"title" msgpack:"title"`
	Type              string `json:"type" msgpack:"type"` // "CHANNEL", "CHAT", "DIALOG"
	Description       string `json:"description,omitempty" msgpack:"description,omitempty"`
	ParticipantsCount int    `json:"participantsCount,omitempty" msgpack:"participantsCount,omitempty"`
	Link              string `json:"link,omitempty" msgpack:"link,omitempty"`
	BaseIconURL       string `json:"baseIconUrl,omitempty" msgpack:"baseIconUrl,omitempty"`
	Access            string `json:"access,omitempty" msgpack:"access,omitempty"`
}

type GlobalSearchResultItem struct {
	Chat       *GlobalSearchChat      `json:"chat,omitempty" msgpack:"chat,omitempty"`
	Contact    map[string]interface{} `json:"contact,omitempty" msgpack:"contact,omitempty"`
	Highlights map[string]interface{} `json:"highlights,omitempty" msgpack:"highlights,omitempty"`
}

type FolderChatsSuggestionPayload struct {
	FolderID    string  `msgpack:"folderId"`
	UserChatIDs []int64 `msgpack:"userChatIds"`
}

type ForwardMessagePayload struct {
	ChatID     int64   `msgpack:"chatId"`
	MessageIDs []int64 `msgpack:"messageIds"`
}

type IncomingCallPayload struct {
	CallID   string `msgpack:"callId"`
	ChatID   int64  `msgpack:"chatId"`
	CallerID int64  `msgpack:"callerId"`
	Video    bool   `msgpack:"video"`
	Time     int64  `msgpack:"time"`
}

