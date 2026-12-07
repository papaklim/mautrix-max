package bridge

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"go.mau.fi/util/jsonbytes"
	"golang.org/x/crypto/hkdf"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/crypto/verificationhelper"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

var (
	verifHelper *verificationhelper.VerificationHelper
	verifStore  *threadSafeStore

	sasPendingMu sync.Mutex
	sasPending   = make(map[id.VerificationTransactionID]chan struct{})

	lastVerifiedMu   sync.Mutex
	lastVerifiedUser = make(map[id.VerificationTransactionID]id.UserID)
	lastVerifiedRoom = make(map[id.VerificationTransactionID]id.RoomID)

	verifCompletedMu   sync.Mutex
	verifCompletedTxns = make(map[id.VerificationTransactionID]bool)
)

type threadSafeStore struct {
	sync.RWMutex
	*verificationhelper.InMemoryVerificationStore
	onMACReceived func(txnID id.VerificationTransactionID)
	aliases       map[id.VerificationTransactionID]id.VerificationTransactionID
}

func newThreadSafeStore() *threadSafeStore {
	return &threadSafeStore{
		InMemoryVerificationStore: verificationhelper.NewInMemoryVerificationStore(),
		aliases:                   make(map[id.VerificationTransactionID]id.VerificationTransactionID),
	}
}

func (s *threadSafeStore) SetAlias(from, to id.VerificationTransactionID) {
	s.Lock()
	defer s.Unlock()
	s.aliases[from] = to
}

func (s *threadSafeStore) SaveVerificationTransaction(ctx context.Context, txn verificationhelper.VerificationTransaction) error {
	s.Lock()
	err := s.InMemoryVerificationStore.SaveVerificationTransaction(ctx, txn)
	notifyMAC := txn.ReceivedTheirMAC && !txn.SentOurMAC && s.onMACReceived != nil
	txnID := txn.TransactionID
	s.Unlock()

	if notifyMAC {
		s.onMACReceived(txnID)
	}
	return err
}

func (s *threadSafeStore) GetVerificationTransaction(ctx context.Context, txnID id.VerificationTransactionID) (verificationhelper.VerificationTransaction, error) {
	s.RLock()
	txn, err := s.InMemoryVerificationStore.GetVerificationTransaction(ctx, txnID)
	if err == nil {
		s.RUnlock()
		return txn, nil
	}
	if rootID, ok := s.aliases[txnID]; ok {
		txn, err = s.InMemoryVerificationStore.GetVerificationTransaction(ctx, rootID)
		if err == nil {
			s.RUnlock()
			return txn, nil
		}
	}
	txns, _ := s.InMemoryVerificationStore.GetAllVerificationTransactions(ctx)
	s.RUnlock()

	for _, t := range txns {
		if t.TransactionID == txnID {
			return t, nil
		}
	}
	return txn, err
}

func (s *threadSafeStore) DeleteVerification(ctx context.Context, txnID id.VerificationTransactionID) error {
	s.Lock()
	defer s.Unlock()
	return s.InMemoryVerificationStore.DeleteVerification(ctx, txnID)
}

func (s *threadSafeStore) FindVerificationTransactionForUserDevice(ctx context.Context, userID id.UserID, deviceID id.DeviceID) (verificationhelper.VerificationTransaction, error) {
	s.RLock()
	defer s.RUnlock()
	return s.InMemoryVerificationStore.FindVerificationTransactionForUserDevice(ctx, userID, deviceID)
}

func (s *threadSafeStore) GetAllVerificationTransactions(ctx context.Context) ([]verificationhelper.VerificationTransaction, error) {
	s.RLock()
	defer s.RUnlock()
	return s.InMemoryVerificationStore.GetAllVerificationTransactions(ctx)
}

type botVerificationCallbacks struct{}

func (b *botVerificationCallbacks) VerificationRequested(ctx context.Context, txnID id.VerificationTransactionID, from id.UserID, fromDevice id.DeviceID) {
	log.Printf("[Verification] Request from %s (%s)! Automatically accepting with Ready...", from, fromDevice)
	go func() {
		if err := verifHelper.AcceptVerification(context.Background(), txnID); err != nil {
			log.Printf("[Verification Error] AcceptVerification failed: %v", err)
		}
	}()
}

func (b *botVerificationCallbacks) VerificationReady(ctx context.Context, txnID id.VerificationTransactionID, otherDeviceID id.DeviceID, supportsSAS, supportsScanQRCode bool, qrCode *verificationhelper.QRCode) {
	log.Printf("[Verification] Ready with device %s! supportsSAS=%v. Starting SAS asynchronously...", otherDeviceID, supportsSAS)
	if supportsSAS {
		go func() {
			if err := verifHelper.StartSAS(context.Background(), txnID); err != nil {
				log.Printf("[Verification Error] StartSAS failed: %v", err)
			}
		}()
	}
}

func (b *botVerificationCallbacks) VerificationCancelled(ctx context.Context, txnID id.VerificationTransactionID, code event.VerificationCancelCode, reason string) {
	log.Printf("[Verification] Cancelled for txn %s: %s (%s)", txnID, code, reason)
	sasPendingMu.Lock()
	if ch, ok := sasPending[txnID]; ok {
		close(ch)
		delete(sasPending, txnID)
	}
	sasPendingMu.Unlock()

	lastVerifiedMu.Lock()
	delete(lastVerifiedUser, txnID)
	delete(lastVerifiedRoom, txnID)
	lastVerifiedMu.Unlock()
}

func (b *botVerificationCallbacks) VerificationDone(ctx context.Context, txnID id.VerificationTransactionID, method event.VerificationMethod) {
	log.Printf("[Verification SUCCESS] Verification DONE with device via %s! Device is now TRUSTED.", method)
	sasPendingMu.Lock()
	delete(sasPending, txnID)
	sasPendingMu.Unlock()

	lastVerifiedMu.Lock()
	userID := lastVerifiedUser[txnID]
	roomID := lastVerifiedRoom[txnID]
	lastVerifiedMu.Unlock()

	go finishVerification(context.Background(), txnID, userID, roomID)
}

func (b *botVerificationCallbacks) ShowSAS(ctx context.Context, txnID id.VerificationTransactionID, emojis []rune, emojiDescriptions []string, decimals []int) {
	log.Printf("[Verification] ==================== SAS VERIFICATION ====================")
	log.Printf("[Verification] Descriptions: %v", emojiDescriptions)
	log.Printf("[Verification] Decimals: %v", decimals)
	log.Printf("[Verification] Waiting for user confirmation on mobile device (up to 60s)...")
	log.Printf("[Verification] ==========================================================")

	if verifStore != nil {
		if txn, err := verifStore.GetVerificationTransaction(ctx, txnID); err == nil {
			lastVerifiedMu.Lock()
			if txn.TheirUserID != "" {
				lastVerifiedUser[txnID] = txn.TheirUserID
			}
			if txn.RoomID != "" {
				lastVerifiedRoom[txnID] = txn.RoomID
			}
			lastVerifiedMu.Unlock()

			if txn.RoomID != "" {
				sendEncryptedNotice(ctx, txn.RoomID, "<b>Код подтверждения сформирован.</b> Пожалуйста, подтвердите его на мобильном устройстве (нажмите «Они совпадают»).")
			}
		}
	}

	macReceivedChan := make(chan struct{}, 1)
	sasPendingMu.Lock()
	sasPending[txnID] = macReceivedChan
	sasPendingMu.Unlock()

	// Проверяем, не был ли MAC уже получен до вызова ShowSAS
	if verifStore != nil {
		if txn, err := verifStore.GetVerificationTransaction(ctx, txnID); err == nil && txn.ReceivedTheirMAC {
			log.Printf("[Verification] MAC was already received before ShowSAS, confirming immediately...")
			go func() {
				if err := customConfirmSAS(context.Background(), txnID); err != nil {
					log.Printf("[Verification Error] customConfirmSAS failed: %v", err)
				}
			}()
			return
		}
	}

	go func() {
		select {
		case <-macReceivedChan:
			log.Printf("[Verification] Element X confirmed SAS and sent MAC! Confirming from bot side now...")
			if err := customConfirmSAS(context.Background(), txnID); err != nil {
				log.Printf("[Verification Error] customConfirmSAS failed: %v", err)
			}
		case <-time.After(60 * time.Second):
			log.Printf("[Verification Timeout] User did not confirm SAS within 60s for txn %s", txnID)
			sasPendingMu.Lock()
			delete(sasPending, txnID)
			sasPendingMu.Unlock()
			_ = verifHelper.CancelVerification(context.Background(), txnID, event.VerificationCancelCodeTimeout, "timeout waiting for user confirmation")
		}
	}()
}

func calculateMACHKDF(
	txn verificationhelper.VerificationTransaction,
	senderUser id.UserID,
	senderDevice id.DeviceID,
	receivingUser id.UserID,
	receivingDevice id.DeviceID,
	keyID string,
	key string,
) (jsonbytes.UnpaddedBytes, error) {
	sharedSecret, err := txn.EphemeralKey.ECDH(txn.OtherPublicKey.PublicKey)
	if err != nil {
		return nil, err
	}

	var infoBuf bytes.Buffer
	infoBuf.WriteString("MATRIX_KEY_VERIFICATION_MAC")
	infoBuf.WriteString(senderUser.String())
	infoBuf.WriteString(senderDevice.String())
	infoBuf.WriteString(receivingUser.String())
	infoBuf.WriteString(receivingDevice.String())
	infoBuf.WriteString(txn.TransactionID.String())
	infoBuf.WriteString(keyID)

	reader := hkdf.New(sha256.New, sharedSecret, nil, infoBuf.Bytes())
	macKey := make([]byte, 32)
	_, err = reader.Read(macKey)
	if err != nil {
		return nil, err
	}

	hash := hmac.New(sha256.New, macKey)
	hash.Write([]byte(key))
	sum := hash.Sum(nil)
	if txn.MACMethod == event.MACMethodHKDFHMACSHA256 {
		sum, err = base64.RawStdEncoding.DecodeString(verificationhelper.BrokenB64Encode(sum))
		if err != nil {
			return nil, err
		}
	}
	log.Printf("[MAC DEBUG] keyID=%s info=%q input=%q macKeyPrefix=%x mac=%s", keyID, infoBuf.String(), key, macKey[:6], base64.RawStdEncoding.EncodeToString(sum))
	return jsonbytes.UnpaddedBytes(sum), nil
}

func customConfirmSAS(ctx context.Context, txnID id.VerificationTransactionID) error {
	txn, err := verifStore.GetVerificationTransaction(ctx, txnID)
	if err != nil {
		return fmt.Errorf("failed to get transaction %s: %w", txnID, err)
	}

	lastVerifiedMu.Lock()
	if txn.TheirUserID != "" {
		lastVerifiedUser[txnID] = txn.TheirUserID
	}
	if txn.RoomID != "" {
		lastVerifiedRoom[txnID] = txn.RoomID
	}
	lastVerifiedMu.Unlock()

	if _, ecdhErr := txn.EphemeralKey.ECDH(txn.OtherPublicKey.PublicKey); ecdhErr != nil {
		log.Printf("[Verification ERROR] txnID=%s ECDH failed: %v", txn.TransactionID, ecdhErr)
	}

	// Диагностика: вычисляем ожидаемые значения Element X для проверки совместимости формулы
	theirDevice, devErr := cryptoHelper.Machine().GetOrFetchDevice(ctx, txn.TheirUserID, txn.TheirDeviceID)
	theirPubkeys, pkErr := cryptoHelper.Machine().GetCrossSigningPublicKeys(ctx, txn.TheirUserID)
	if devErr == nil && theirDevice != nil {
		diagDevMAC, _ := calculateMACHKDF(txn, txn.TheirUserID, txn.TheirDeviceID, botClient.UserID, botClient.DeviceID, "ed25519:"+txn.TheirDeviceID.String(), theirDevice.SigningKey.String())
		log.Printf("[DIAGNOSTIC] Expected Element X device MAC: %s", base64.RawStdEncoding.EncodeToString(diagDevMAC))
	}
	if pkErr == nil && theirPubkeys != nil && theirPubkeys.MasterKey != "" {
		diagMasterMAC, _ := calculateMACHKDF(txn, txn.TheirUserID, txn.TheirDeviceID, botClient.UserID, botClient.DeviceID, "ed25519:"+theirPubkeys.MasterKey.String(), theirPubkeys.MasterKey.String())
		log.Printf("[DIAGNOSTIC] Expected Element X master MAC: %s", base64.RawStdEncoding.EncodeToString(diagMasterMAC))
		if devErr == nil && theirDevice != nil {
			xKeyIDs := []string{"ed25519:" + txn.TheirDeviceID.String(), "ed25519:" + theirPubkeys.MasterKey.String()}
			slices.Sort(xKeyIDs)
			diagKeyIDsMAC, _ := calculateMACHKDF(txn, txn.TheirUserID, txn.TheirDeviceID, botClient.UserID, botClient.DeviceID, "KEY_IDS", strings.Join(xKeyIDs, ","))
			log.Printf("[DIAGNOSTIC] Expected Element X KEY_IDS MAC: %s", base64.RawStdEncoding.EncodeToString(diagKeyIDsMAC))
		}
	}

	// 1. Вычисляем MAC ключа устройства (device key MAC)
	myDevice := cryptoHelper.Machine().OwnIdentity()
	myDeviceKeyID := id.NewKeyID(id.KeyAlgorithmEd25519, myDevice.DeviceID.String())

	deviceMAC, err := calculateMACHKDF(txn, botClient.UserID, botClient.DeviceID, txn.TheirUserID, txn.TheirDeviceID, myDeviceKeyID.String(), myDevice.SigningKey.String())
	if err != nil {
		return fmt.Errorf("failed to calculate device MAC: %w", err)
	}

	keys := map[id.KeyID]jsonbytes.UnpaddedBytes{
		myDeviceKeyID: deviceMAC,
	}

	// 2. Включаем мастер-ключ кросс-подписи бота (Master Key MAC) для подтверждения личности пользователя
	crossSigningKeys, err := cryptoHelper.Machine().GetOwnCrossSigningPublicKeys(ctx)
	if err != nil {
		log.Printf("[Verification Warning] Failed to get own cross-signing keys: %v", err)
	} else if crossSigningKeys != nil && crossSigningKeys.MasterKey != "" {
		masterKey := crossSigningKeys.MasterKey.String()
		masterKeyID := id.NewKeyID(id.KeyAlgorithmEd25519, masterKey)
		masterMAC, err := calculateMACHKDF(txn, botClient.UserID, botClient.DeviceID, txn.TheirUserID, txn.TheirDeviceID, masterKeyID.String(), masterKey)
		if err != nil {
			return fmt.Errorf("failed to calculate master key MAC: %w", err)
		}
		keys[masterKeyID] = masterMAC
		log.Printf("[Verification] Included master key %s in MAC event", masterKeyID)
	}

	// 3. Вычисляем MAC списка идентификаторов ключей KEY_IDS (отсортированный по алфавиту список через запятую)
	var keyIDs []string
	for keyID := range keys {
		keyIDs = append(keyIDs, keyID.String())
	}
	slices.Sort(keyIDs)
	keyIDsInput := strings.Join(keyIDs, ",")

	keyIDsMAC, err := calculateMACHKDF(txn, botClient.UserID, botClient.DeviceID, txn.TheirUserID, txn.TheirDeviceID, "KEY_IDS", keyIDsInput)
	if err != nil {
		return fmt.Errorf("failed to calculate KEY_IDS MAC: %w", err)
	}

	// 4. Отправляем событие m.key.verification.mac в Element X
	macContent := &event.VerificationMACEventContent{
		Keys: keyIDsMAC,
		MAC:  keys,
	}
	if txn.RoomID != "" {
		macContent.SetRelatesTo(&event.RelatesTo{Type: event.RelReference, EventID: id.EventID(txn.TransactionID)})
		if _, err := botClient.SendMessageEvent(ctx, txn.RoomID, event.InRoomVerificationMAC, &event.Content{Parsed: macContent}); err != nil {
			return fmt.Errorf("failed to send in-room MAC event: %w", err)
		}
		log.Printf("[Verification] Sent in-room MAC event with %d keys to room %s (txn %s)", len(keys), txn.RoomID, txn.TransactionID)
	} else {
		macContent.SetTransactionID(txn.TransactionID)
		req := mautrix.ReqSendToDevice{Messages: map[id.UserID]map[id.DeviceID]*event.Content{
			txn.TheirUserID: {
				txn.TheirDeviceID: &event.Content{Parsed: macContent},
			},
		}}
		if _, err := botClient.SendToDevice(ctx, event.ToDeviceVerificationMAC, &req); err != nil {
			return fmt.Errorf("failed to send MAC event: %w", err)
		}
		log.Printf("[Verification] Sent To-Device MAC event with %d keys to %s (%s)", len(keys), txn.TheirUserID, txn.TheirDeviceID)
	}

	txn.SentOurMAC = true

	// 5. Если мы уже получили их MAC: помечаем их устройство доверенным
	if txn.ReceivedTheirMAC {
		theirDevice, err := cryptoHelper.Machine().GetOrFetchDevice(ctx, txn.TheirUserID, txn.TheirDeviceID)
		if err != nil {
			return fmt.Errorf("failed to fetch their device: %w", err)
		}
		theirDevice.Trust = id.TrustStateVerified
		if err := cryptoHelper.Machine().CryptoStore.PutDevice(ctx, txn.TheirUserID, theirDevice); err != nil {
			return fmt.Errorf("failed to trust device: %w", err)
		}
		log.Printf("[Verification SUCCESS] Device %s (%s) marked as id.TrustStateVerified!", txn.TheirUserID, txn.TheirDeviceID)
		if theirPubkeys != nil && theirPubkeys.MasterKey != "" {
			if err := cryptoHelper.Machine().SignUser(ctx, txn.TheirUserID, theirPubkeys.MasterKey); err != nil {
				log.Printf("[Verification Warning] Failed to sign %s's master key: %v", txn.TheirUserID, err)
			} else {
				log.Printf("[Verification SUCCESS] Signed %s's master key %s with bot user-signing key!", txn.TheirUserID, theirPubkeys.MasterKey)
			}
		}
		txn.VerificationState = verificationhelper.VerificationStateSASMACExchanged

		// Отправляем m.key.verification.done для завершения процесса верификации
		doneContent := &event.VerificationDoneEventContent{}
		if txn.RoomID != "" {
			doneContent.SetRelatesTo(&event.RelatesTo{Type: event.RelReference, EventID: id.EventID(txn.TransactionID)})
			if _, err := botClient.SendMessageEvent(ctx, txn.RoomID, event.InRoomVerificationDone, &event.Content{Parsed: doneContent}); err != nil {
				log.Printf("[Verification] Warning: failed to send in-room done event: %v", err)
			} else {
				log.Printf("[Verification] Sent in-room m.key.verification.done to room %s (txn %s)", txn.RoomID, txn.TransactionID)
			}
		} else {
			doneContent.SetTransactionID(txn.TransactionID)
			doneReq := mautrix.ReqSendToDevice{Messages: map[id.UserID]map[id.DeviceID]*event.Content{
				txn.TheirUserID: {
					txn.TheirDeviceID: &event.Content{Parsed: doneContent},
				},
			}}
			if _, err := botClient.SendToDevice(ctx, event.ToDeviceVerificationDone, &doneReq); err != nil {
				log.Printf("[Verification] Warning: failed to send done event: %v", err)
			} else {
				log.Printf("[Verification] Sent m.key.verification.done to %s (%s)", txn.TheirUserID, txn.TheirDeviceID)
			}
		}
		txn.SentOurDone = true

		if txn.ReceivedTheirDone {
			go finishVerification(context.Background(), txn.TransactionID, txn.TheirUserID, txn.RoomID)
		} else {
			go func(tID id.VerificationTransactionID, uID id.UserID, rID id.RoomID) {
				time.Sleep(3 * time.Second)
				finishVerification(context.Background(), tID, uID, rID)
			}(txn.TransactionID, txn.TheirUserID, txn.RoomID)
		}
	}

	return verifStore.SaveVerificationTransaction(ctx, txn)
}

func isVerificationEvent(evt *event.Event) bool {
	if evt == nil {
		return false
	}
	if strings.HasPrefix(evt.Type.Type, "m.key.verification.") {
		return true
	}
	if evt.Type == event.EventMessage || evt.Type.Type == "m.room.message" {
		if msg := evt.Content.AsMessage(); msg != nil && msg.MsgType == event.MsgVerificationRequest {
			return true
		}
		if evt.Content.Raw != nil {
			if msgType, ok := evt.Content.Raw["msgtype"].(string); ok && msgType == string(event.MsgVerificationRequest) {
				return true
			}
		}
	}
	return false
}

func handleInRoomVerificationEvent(ctx context.Context, evt *event.Event) {
	if evt == nil {
		return
	}

	// 1. Нормализуем тип события для mautrix DefaultSyncer
	switch evt.Type.Type {
	case "m.key.verification.ready":
		evt.Type = event.InRoomVerificationReady
	case "m.key.verification.start":
		evt.Type = event.InRoomVerificationStart
	case "m.key.verification.accept":
		evt.Type = event.InRoomVerificationAccept
	case "m.key.verification.key":
		evt.Type = event.InRoomVerificationKey
	case "m.key.verification.mac":
		evt.Type = event.InRoomVerificationMAC
	case "m.key.verification.done":
		evt.Type = event.InRoomVerificationDone
	case "m.key.verification.cancel":
		evt.Type = event.InRoomVerificationCancel
	case "m.key.verification.request":
		evt.Type = event.EventMessage
		if evt.Content.Raw != nil {
			evt.Content.Raw["msgtype"] = string(event.MsgVerificationRequest)
		}
	case "m.room.message":
		evt.Type = event.EventMessage
	}
	evt.Content.ParseRaw(evt.Type)

	// Защита: в DM с ботом гарантируем, что поле To заполнено ID бота
	if evt.Type == event.EventMessage {
		if msg := evt.Content.AsMessage(); msg != nil && msg.To == "" && botClient != nil {
			msg.To = botClient.UserID
		}
	}

	// 2. Если у события есть m.relates_to, привязываем алиас для поиска транзакции в хранилище
	if evt.ID != "" && evt.Content.Raw != nil && verifStore != nil {
		if relatesTo, ok := evt.Content.Raw["m.relates_to"].(map[string]interface{}); ok {
			if relEventID, ok := relatesTo["event_id"].(string); ok && relEventID != "" {
				verifStore.SetAlias(id.VerificationTransactionID(evt.ID), id.VerificationTransactionID(relEventID))
				log.Printf("[In-Room Verification] Registered alias: event %s -> transaction %s", evt.ID, relEventID)
			}
		}
	}

	log.Printf("[In-Room Verification] Processing %s from %s in room %s (EventID: %s)", evt.Type.Type, evt.Sender, evt.RoomID, evt.ID)

	// 3. Отправляем событие в синк-процессор бота, на который подписан verifHelper
	if botClient != nil && botClient.Syncer != nil {
		err := botClient.Syncer.ProcessResponse(ctx, &mautrix.RespSync{
			Rooms: mautrix.RespSyncRooms{
				Join: map[id.RoomID]*mautrix.SyncJoinedRoom{
					evt.RoomID: {
						Timeline: mautrix.SyncTimeline{
							SyncEventsList: mautrix.SyncEventsList{
								Events: []*event.Event{evt},
							},
						},
					},
				},
			},
		}, "")
		if err != nil {
			log.Printf("[In-Room Verification Error] Syncer.ProcessResponse failed: %v", err)
		} else {
			log.Printf("[In-Room Verification SUCCESS] Dispatched %s to verifHelper!", evt.Type.Type)
		}
	}
}

func initVerificationHelper(ctx context.Context) {
	if botClient == nil || cryptoHelper == nil || cryptoHelper.Machine() == nil {
		log.Printf("[VerificationHelper Init] Skipped: cryptoHelper or botClient is nil")
		return
	}
	botClient.Crypto = cryptoHelper

	verifStore = newThreadSafeStore()
	verifStore.onMACReceived = func(txnID id.VerificationTransactionID) {
		sasPendingMu.Lock()
		if ch, ok := sasPending[txnID]; ok {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
		if verifStore != nil {
			verifStore.RLock()
			for alias, root := range verifStore.aliases {
				if root == txnID {
					if ch, ok := sasPending[alias]; ok {
						select {
						case ch <- struct{}{}:
						default:
						}
					}
				}
			}
			verifStore.RUnlock()
		}
		sasPendingMu.Unlock()
	}

	callbacks := &botVerificationCallbacks{}
	verifHelper = verificationhelper.NewVerificationHelper(
		botClient,
		cryptoHelper.Machine(),
		verifStore,
		callbacks,
		false,
		false,
		true,
	)
	if err := verifHelper.Init(ctx); err != nil {
		log.Printf("[VerificationHelper Init Error] %v", err)
	} else {
		log.Printf("[VerificationHelper Init] Interactive SAS Verification engine initialized!")
	}
}

func rotateOutboundSessionsForUser(ctx context.Context, userID id.UserID, roomID id.RoomID) {
	if cryptoHelper == nil || cryptoHelper.Machine() == nil {
		log.Printf("[Verification] Cannot rotate sessions: cryptoHelper or machine is nil")
		return
	}

	roomsToRotate := make(map[id.RoomID]bool)
	if roomID != "" {
		roomsToRotate[roomID] = true
	}
	if globalUserManager != nil && userID != "" {
		if u := globalUserManager.GetUserByMXID(userID, false); u != nil {
			u.mu.RLock()
			if u.ControlRoomID != "" {
				roomsToRotate[u.ControlRoomID] = true
			}
			for _, portalRoomID := range u.PortalRooms {
				if portalRoomID != "" {
					roomsToRotate[portalRoomID] = true
				}
			}
			u.mu.RUnlock()
		}
	}

	log.Printf("[Verification] Rotating Megolm outbound sessions for %d room(s)...", len(roomsToRotate))
	for r := range roomsToRotate {
		if err := cryptoHelper.Machine().CryptoStore.RemoveOutboundGroupSession(ctx, r); err != nil {
			log.Printf("[Verification Warning] Failed to remove outbound group session for room %s: %v", r, err)
		} else {
			log.Printf("[Verification SUCCESS] Rotated Megolm outbound session for room %s", r)
		}
	}
}

func finishVerification(ctx context.Context, txnID id.VerificationTransactionID, userID id.UserID, roomID id.RoomID) {
	verifCompletedMu.Lock()
	if verifCompletedTxns[txnID] {
		verifCompletedMu.Unlock()
		return
	}
	verifCompletedTxns[txnID] = true
	verifCompletedMu.Unlock()

	log.Printf("[Verification] Finalizing verification for txn %s (user: %s, room: %s)...", txnID, userID, roomID)

	// Задержка 800мс для гарантированной доставки пакетов завершения верификации в сеть
	time.Sleep(800 * time.Millisecond)

	bgCtx := context.Background()
	rotateOutboundSessionsForUser(bgCtx, userID, roomID)

	targetRoom := roomID
	if targetRoom == "" && globalUserManager != nil && userID != "" {
		if u := globalUserManager.GetUserByMXID(userID, false); u != nil {
			targetRoom = u.ControlRoomID
		}
	}
	if targetRoom != "" {
		sendEncryptedNotice(bgCtx, targetRoom, "<b>Верификация успешно завершена.</b> Сессии шифрования обновлены, устройство и бот теперь доверенные.")
	}

	lastVerifiedMu.Lock()
	delete(lastVerifiedUser, txnID)
	delete(lastVerifiedRoom, txnID)
	lastVerifiedMu.Unlock()
}

func maybePromptVerificationForUser(ctx context.Context, roomID id.RoomID, userID id.UserID) {
	if roomID == "" || userID == "" {
		return
	}
	if !isRoomEncrypted(ctx, roomID) {
		log.Printf("[Auto-Verification] Room %s is not encrypted, skipping verification", roomID)
		return
	}
	if cryptoHelper == nil || cryptoHelper.Machine() == nil || verifHelper == nil {
		log.Printf("[Auto-Verification] cryptoHelper or verifHelper is nil, skipping verification")
		return
	}

	_, _ = cryptoHelper.Machine().FetchKeys(ctx, []id.UserID{userID}, true)
	if trusted, err := cryptoHelper.Machine().IsUserTrusted(ctx, userID); err == nil && trusted {
		log.Printf("[Auto-Verification] User %s is already trusted via cross-signing, skipping verification", userID)
		return
	}

	log.Printf("[Auto-Verification] Starting to-device verification for newly authenticated user %s...", userID)
	txnID, err := verifHelper.StartVerification(ctx, userID)
	if err != nil {
		log.Printf("[Auto-Verification Error] StartVerification for %s failed: %v", userID, err)
	} else {
		log.Printf("[Auto-Verification SUCCESS] Sent to-device verification request %s to %s!", txnID, userID)
	}
}

