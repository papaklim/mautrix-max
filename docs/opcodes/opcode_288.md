# Opcodes 288, 289, 291, 115 — Native QR Login & 2FA Password

## Статус проверки
**Проверено** (по материалам `PyMax` и `maksimkurb/mautrix-max`)

---

## Описание
Нативный вход в MAX по QR-коду через WebSocket без Headless Chromium и капчи VK ID, с поддержкой облачного 2FA-пароля.

---

## Последовательность опкодов

1. **`Opcode 288` (`OpcodeQRAuthRequest`)** — запрос QR-ссылки:
   - Запрос: `{}`
   - Ответ: `trackId` (string), `qrLink` (string), `ttl` (ms), `pollingInterval` (ms).

2. **`Opcode 289` (`OpcodeQRAuthPoll`)** — опрос статуса подтверждения:
   - Запрос: `{"trackId": "<trackId>"}`
   - Ответ: `{"status": {"loginAvailable": true|false}}`.

3. **`Opcode 291` (`OpcodeQRAuthLogin`)** — обмен подтвержденного `trackId` на токен:
   - Запрос: `{"trackId": "<trackId>"}`
   - Ответ: либо `tokenAttrs.LOGIN.token`, либо `passwordChallenge` (`trackId`, `hint`).

4. **`Opcode 115` (`OpcodeCheckPassword`)** — проверка 2FA-пароля (если пришел `passwordChallenge`):
   - Запрос: `{"trackId": "<challenge_trackId>", "password": "<password>"}`
   - Ответ: `tokenAttrs.LOGIN.token` (или `error`).
