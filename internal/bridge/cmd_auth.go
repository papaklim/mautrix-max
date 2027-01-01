package bridge

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/id"
)

func handleAuthCommands(c *commandContext) bool {
	ctx, u, client, evt, cmdClean := c.ctx, c.u, c.client, c.evt, c.cmdClean
	switch {
	case cmdClean == "верификация" || cmdClean == "verify":
		if verifHelper != nil {
			txnID, err := verifHelper.StartVerification(ctx, evt.Sender)
			if err != nil {
				sendEncryptedNotice(ctx, evt.RoomID, fmt.Sprintf("Ошибка запуска верификации: %v", err))
			} else {
				sendEncryptedNotice(ctx, evt.RoomID, fmt.Sprintf("Запрос на верификацию отправлен на ваше устройство (ID: %s). Проверьте уведомления в Element X.", txnID))
			}
			return true
		}
		sendEncryptedNotice(ctx, evt.RoomID, "Движок верификации не инициализирован.")
		return true

	case cmdClean == "отмена" || cmdClean == "нет":
		canceled := CancelLogin(evt.Sender)
		if CancelQRLogin(evt.Sender) {
			canceled = true
		}
		if canceled {
			sendEncryptedNotice(ctx, evt.RoomID, "Процесс авторизации прерван.")
			return true
		}
		hadPending := getUserPendingSearch(u) != nil
		clearUserPendingSearch(u)
		if hadPending {
			sendEncryptedNotice(ctx, evt.RoomID, "Создание комнаты отменено.")
		} else {
			sendEncryptedNotice(ctx, evt.RoomID, "Нет активного процесса или запроса для отмены.")
		}
		return true

	case cmdClean == "вход-qr":
		go RunQRLogin(ctx, u)
		return true

	case strings.HasPrefix(cmdClean, "вход "):
		phone := strings.TrimSpace(strings.TrimPrefix(cmdClean, "вход"))
		if phone != "" {
			go RunChromedpLogin(ctx, u, phone)
		}
		return true

	case strings.HasPrefix(cmdClean, "регистрация "):
		phone := strings.TrimSpace(strings.TrimPrefix(cmdClean, "регистрация"))
		if phone != "" {
			go RunChromedpRegister(ctx, u, phone)
		}
		return true

	case strings.HasPrefix(cmdClean, "имя "):
		nameArg := strings.TrimSpace(strings.TrimPrefix(cmdClean, "имя"))
		if nameArg != "" {
			SetPendingRegistrationName(evt.Sender, nameArg)
		}
		return true

	case cmdClean == "пропустить" || cmdClean == "skip":
		if SkipPendingRegistrationAvatar(evt.Sender) {
			sendEncryptedNotice(ctx, evt.RoomID, "Шаг загрузки фото профиля пропущен.")
		} else {
			sendEncryptedNotice(ctx, evt.RoomID, "Нет активного шага добавления фото.")
		}
		return true

	case strings.HasPrefix(cmdClean, "код "):
		code := strings.TrimSpace(strings.TrimPrefix(cmdClean, "код"))
		SetPendingSMSCode(evt.Sender, code)
		go func(roomID id.RoomID, eventID id.EventID) {
			time.Sleep(1 * time.Second)
			_, _ = as.BotIntent().RedactEvent(context.Background(), roomID, eventID, mautrix.ReqRedact{
				Reason: "Автоматическое удаление чувствительного SMS-кода",
			})
		}(evt.RoomID, evt.ID)
		return true
	case strings.HasPrefix(cmdClean, "пароль ") || strings.HasPrefix(cmdClean, "password "):
		var pwd string
		if strings.HasPrefix(cmdClean, "пароль ") {
			pwd = strings.TrimSpace(strings.TrimPrefix(cmdClean, "пароль"))
		} else {
			pwd = strings.TrimSpace(strings.TrimPrefix(cmdClean, "password"))
		}
		if !SetPendingQRPassword(evt.Sender, pwd) {
			SetPending2FAPassword(evt.Sender, pwd)
		}
		go func(roomID id.RoomID, eventID id.EventID) {
			time.Sleep(1 * time.Second)
			_, _ = as.BotIntent().RedactEvent(context.Background(), roomID, eventID, mautrix.ReqRedact{
				Reason: "Автоматическое удаление пароля",
			})
		}(evt.RoomID, evt.ID)
		return true

	case cmdClean == "выход":
		if u != nil {
			u.mu.Lock()
			u.Token = ""
			u.IsAuthed = false
			u.mu.Unlock()
			_ = u.SaveToDB()
		}

		log.Printf("[Logout Command] User issued logout. Session token cleared.")
		sendEncryptedNotice(ctx, evt.RoomID, "Выход из аккаунта выполнен. Сессия сброшена. Для нового входа введите: <code>вход &lt;номер&gt;</code>")
		return true

	case cmdClean == "синхронизация":
		authed := u != nil && u.IsAuthed
		if !authed {
			sendEncryptedNotice(ctx, evt.RoomID, "Вы не авторизованы в MAX.<br/>Сначала выполните вход: <code>вход &lt;номер_телефона&gt;</code>")
			return true
		}
		sendEncryptedNotice(ctx, evt.RoomID, "Запуск синхронизации порталов и рассылки приглашений...")
		go ensureSpaceAndPortalsForUser(context.Background(), u, true)
		return true

	case cmdClean == "переподключить":
		if !HasPermission(evt.Sender, PermissionAdmin) {
			sendEncryptedNotice(ctx, evt.RoomID, "<b>Доступ запрещен:</b> переподключение шлюза доступно только администратору.")
			return true
		}
		if client == nil {
			sendEncryptedNotice(ctx, evt.RoomID, "Ошибка: клиент MAX не инициализирован.")
			return true
		}
		sendEncryptedNotice(ctx, evt.RoomID, "Переподключение к MAX WebSocket...")
		go func() {
			if err := client.Reconnect(); err != nil {
				sendEncryptedNotice(context.Background(), evt.RoomID, fmt.Sprintf("Ошибка переподключения: %v", err))
			} else {
				sendEncryptedNotice(context.Background(), evt.RoomID, "Успешно переподключено к MAX.")
			}
		}()
		return true

	case cmdClean == "статус":
		userAuthed := false
		roomsCount := 0
		if u != nil {
			u.mu.RLock()
			userAuthed = u.IsAuthed
			if userAuthed {
				for _, rID := range u.PortalRooms {
					if rID != "" {
						roomsCount++
					}
				}
			}
			u.mu.RUnlock()
		}
		authIcon := "🔴"
		authText := "Требуется вход"
		if userAuthed {
			authIcon = "🟢"
			authText = "Подключен"
		}
		wsIcon := "🔴"
		wsText := "Офлайн"
		if client != nil && client.IsConnected() {
			wsIcon = "🟢"
			wsText = "Онлайн"
		}
		roomsIcon := "🔴"
		if roomsCount > 0 {
			roomsIcon = "🟢"
		}
		e2eeRoomIcon := "🔴"
		e2eeRoomText := "Выкл"
		if isRoomEncrypted(ctx, evt.RoomID) {
			e2eeRoomIcon = "🟢"
			e2eeRoomText = "E2EE"
		}
		e2eePortalsIcon := "🔴"
		e2eePortalsText := "Выкл"
		if AppConfig.Bridge.Encryption.Default {
			e2eePortalsIcon = "🟢"
			e2eePortalsText = "E2EE"
		}
		sendEncryptedNotice(ctx, evt.RoomID, fmt.Sprintf("<b>Статус:</b><br/>"+
			"%s Соединение: %s<br/>"+
			"%s Авторизация: %s<br/>"+
			"%s Активных комнат: %d<br/>"+
			"%s Шифрование чата: %s<br/>"+
			"%s Шифрование порталов: %s",
			wsIcon, wsText,
			authIcon, authText,
			roomsIcon, roomsCount,
			e2eeRoomIcon, e2eeRoomText,
			e2eePortalsIcon, e2eePortalsText))
		return true

	}
	return false
}
