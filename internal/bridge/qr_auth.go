package bridge

import (
	"context"
	"fmt"
	"html"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/papaklim/mautrix-max/pkg/maxgo"
	qrcode "github.com/skip2/go-qrcode"
	"maunium.net/go/mautrix/id"
)

type qrLoginSession struct {
	cancel   context.CancelFunc
	password chan string
}

var (
	qrSessionsMu sync.Mutex
	qrSessions   = make(map[id.UserID]*qrLoginSession)
)

func startQRSession(mxid id.UserID, cancel context.CancelFunc) *qrLoginSession {
	qrSessionsMu.Lock()
	defer qrSessionsMu.Unlock()
	if prev, ok := qrSessions[mxid]; ok && prev != nil && prev.cancel != nil {
		prev.cancel()
	}
	sess := &qrLoginSession{
		cancel:   cancel,
		password: make(chan string, 1),
	}
	qrSessions[mxid] = sess
	return sess
}

func finishQRSession(mxid id.UserID, sess *qrLoginSession) {
	qrSessionsMu.Lock()
	if cur, ok := qrSessions[mxid]; ok && cur == sess {
		delete(qrSessions, mxid)
	}
	qrSessionsMu.Unlock()
}

// CancelQRLogin cancels an active QR login flow for mxid.
func CancelQRLogin(mxid id.UserID) bool {
	qrSessionsMu.Lock()
	sess, ok := qrSessions[mxid]
	if ok {
		delete(qrSessions, mxid)
	}
	qrSessionsMu.Unlock()
	if ok && sess != nil && sess.cancel != nil {
		sess.cancel()
		return true
	}
	return false
}

// SetPendingQRPassword delivers a 2FA cloud password to an active QR login session.
func SetPendingQRPassword(mxid id.UserID, pwd string) bool {
	qrSessionsMu.Lock()
	sess := qrSessions[mxid]
	qrSessionsMu.Unlock()
	if sess == nil {
		return false
	}
	select {
	case sess.password <- strings.TrimSpace(pwd):
		return true
	default:
		return false
	}
}

// RunQRLogin executes native MAX QR-code authentication (Opcodes 288 -> 289 -> 291 -> optional 115)
// without launching Headless Chromium.
func RunQRLogin(parentCtx context.Context, u *User) {
	if u == nil {
		return
	}
	ctrlRoom := u.EnsureControlRoom(parentCtx)
	if ctrlRoom == "" {
		return
	}

	// Stop any conflicting browser login first.
	CancelLogin(u.MXID)

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	sess := startQRSession(u.MXID, cancel)
	defer func() {
		cancel()
		finishQRSession(u.MXID, sess)
	}()

	wsURL := AppConfig.MAX.WSURL
	if wsURL == "" {
		wsURL = maxgo.DefaultWSURL
	}
	appKey := AppConfig.MAX.AppKey
	if appKey == "" {
		appKey = maxgo.DefaultAppKey
	}

	u.mu.RLock()
	deviceID := u.DeviceID
	u.mu.RUnlock()

	client := maxgo.NewClient(wsURL, appKey)
	if AppConfig.MAX.AppVersion != "" {
		client.SetAppVersion(AppConfig.MAX.AppVersion)
	}
	if deviceID != "" {
		client.SetMaxDeviceID(deviceID)
	}
	defer client.Close()

	sendEncryptedNotice(ctx, ctrlRoom, "Подключаюсь к MAX для генерации QR-кода...")
	if err := client.Connect(ctx); err != nil {
		log.Printf("[QR Auth %s] Connect failed: %v", u.MXID, err)
		sendEncryptedNotice(ctx, ctrlRoom, fmt.Sprintf("Не удалось подключиться к MAX для QR-входа: %v", err))
		return
	}

	var approvedQR *maxgo.QRLogin
	const maxQRAttempts = 3
	for attempt := 1; attempt <= maxQRAttempts; attempt++ {
		qr, err := client.RequestQR(ctx)
		if err != nil {
			log.Printf("[QR Auth %s] RequestQR failed: %v", u.MXID, err)
			sendEncryptedNotice(ctx, ctrlRoom, fmt.Sprintf("Не удалось получить QR-код от MAX: %v", err))
			return
		}

		pngBytes, err := qrcode.Encode(qr.Link, qrcode.Medium, 320)
		if err != nil {
			log.Printf("[QR Auth %s] QR PNG encode failed: %v", u.MXID, err)
			sendEncryptedNotice(ctx, ctrlRoom, fmt.Sprintf("Ошибка генерации изображения QR-кода: %v", err))
			return
		}

		caption := fmt.Sprintf("QR-код для входа в MAX (попытка %d/%d). Отсканируйте в приложении MAX: Настройки -> Устройства -> Войти по QR-коду.", attempt, maxQRAttempts)
		sendEncryptedImage(ctx, ctrlRoom, pngBytes, caption)
		sendEncryptedNotice(ctx, ctrlRoom, "Отсканируйте QR-код выше в приложении MAX (Настройки -> Устройства -> Войти по QR-коду). Для отмены отправьте <code>отмена</code>.")

		ticker := time.NewTicker(qr.Interval)
		expired := false
		for !expired {
			select {
			case <-ctx.Done():
				ticker.Stop()
				return
			case <-ticker.C:
				if time.Now().After(qr.Expires) {
					expired = true
					break
				}
				ok, pollErr := client.CheckQR(ctx, qr)
				if pollErr != nil {
					log.Printf("[QR Auth %s] CheckQR warning: %v", u.MXID, pollErr)
					continue
				}
				if ok {
					approvedQR = qr
					expired = true
				}
			}
		}
		ticker.Stop()

		if approvedQR != nil {
			break
		}
		if attempt < maxQRAttempts {
			sendEncryptedNotice(ctx, ctrlRoom, "Срок действия QR-кода истек. Генерирую новый...")
		}
	}

	if approvedQR == nil {
		sendEncryptedNotice(ctx, ctrlRoom, "Время ожидания сканирования QR-кода истекло. Повторите команду <code>вход-qr</code>.")
		return
	}

	sendEncryptedNotice(ctx, ctrlRoom, "QR-код подтвержден! Завершаю авторизацию...")
	authRes, err := client.FinishQR(ctx, approvedQR)
	if err != nil {
		log.Printf("[QR Auth %s] FinishQR failed: %v", u.MXID, err)
		sendEncryptedNotice(ctx, ctrlRoom, fmt.Sprintf("Ошибка завершения QR-входа: %v", err))
		return
	}

	for authRes.Token == "" && authRes.PasswordID != "" {
		hintMsg := ""
		if authRes.PasswordHint != "" {
			hintMsg = fmt.Sprintf("<br/>Подсказка: <i>%s</i>", html.EscapeString(authRes.PasswordHint))
		}
		sendEncryptedNotice(ctx, ctrlRoom, "На аккаунте включен облачный пароль (2FA)."+hintMsg+"<br/>Отправьте: <code>пароль &lt;ваш_пароль&gt;</code> (сообщение будет автоматически удалено).")

		select {
		case <-ctx.Done():
			return
		case pwd := <-sess.password:
			if pwd == "" {
				continue
			}
			nextRes, pwdErr := client.CheckPassword(ctx, authRes.PasswordID, pwd)
			if pwdErr != nil {
				log.Printf("[QR Auth %s] CheckPassword failed: %v", u.MXID, pwdErr)
				sendEncryptedNotice(ctx, ctrlRoom, "Неверный облачный пароль. Попробуйте еще раз: <code>пароль &lt;ваш_пароль&gt;</code> (или <code>отмена</code>).")
				continue
			}
			authRes = nextRes
		}
	}

	if authRes.Token == "" {
		sendEncryptedNotice(ctx, ctrlRoom, "MAX не вернул токен авторизации. Повторите <code>вход-qr</code>.")
		return
	}

	u.mu.Lock()
	u.Token = authRes.Token
	u.IsAuthed = true
	if u.DeviceID == "" {
		u.DeviceID = client.GetMaxDeviceID()
	}
	u.mu.Unlock()
	if err := u.SaveToDB(); err != nil {
		log.Printf("[QR Auth %s] SaveToDB failed: %v", u.MXID, err)
		sendEncryptedNotice(ctx, ctrlRoom, fmt.Sprintf("Не удалось сохранить сессию в БД: %v", err))
		return
	}

	u.StopClient()
	if err := u.StartClient(context.Background()); err != nil {
		log.Printf("[QR Auth %s] StartClient failed: %v", u.MXID, err)
		sendEncryptedNotice(ctx, ctrlRoom, fmt.Sprintf("Сессия сохранена, но не удалось подключить шлюз MAX: %v", err))
		return
	}

	sendEncryptedNotice(ctx, ctrlRoom, "<b>Вход по QR-коду выполнен!</b> Мост подключается к MAX.")
}
