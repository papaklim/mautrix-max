# Спецификация бинарного WebSocket протокола MAX (`web.max.ru`)

## 1. Подключение и параметры

- **WebSocket URL**: `wss://api.oneme.ru/websocket` (настраивается в `max.ws_url`)
- **Origin**: `https://web.max.ru`
- **App Key (публичный ключ веб-клиента)**: `D9QQOhewNKDgudTuGUOjQpuapcJI6ZwXf8IavpN8uVM1` (настраивается в `max.app_key`)
- **App Version**: `26.7.15` (значение по умолчанию в `pkg/maxgo.DefaultAppVersion`, переопределяется через `max.app_version`)
- **App ID**: `17098`
- **Device ID**: уникальный UUID v4, генерируемый динамически для каждого пользователя при первой авторизации/подключении и сохраняемый в БД (`users.device_id`) для стабильной сессии между перезапусками
- **Cookie авторизации**: `__oneme_auth={"token":"...","viewerId":...}` (URL-encoded)

---

## 2. Формат бинарного кадра (Frame Binary Layout)

Каждый фрейм, передаваемый через WebSocket, имеет 10-байтовый заголовок в формате Big-Endian, за которым следует payload:

```
+--------------+----------+-----------------+-------------------+-------------------+---------------------+-------------------------+
| Version (1B) | Cmd (1B) | Sequence (2B)   | Opcode (2B)       | LZ4 Flags (1B)    | Payload Length (3B) | Payload Data (N Bytes)  |
| 0x0A (10)    | uint8    | int16BE         | int16BE           | uint8             | uint24BE            | MessagePack / LZ4       |
+--------------+----------+-----------------+-------------------+-------------------+---------------------+-------------------------+
```

### Детали полей:
1. `Version` (`uint8`): Константа `10` (`0x0A`).
2. `Cmd` (`uint8`): `0` — клиентские запросы, `1` — успешные ответы сервера, `3` — ошибки сервера.
3. `Sequence` (`int16BE`): Инкрементальный счетчик пакета (`seq`).
4. `Opcode` (`int16BE`): Код операции.
5. `LZ4 Flags` (`uint8`): Если `flags > 0`, payload сжат алгоритмом **LZ4 Block Compression**. Размер исходных несжатых данных рассчитывается как `Payload Length * Flags`.
6. `Payload Length` (`uint24BE`): Длина данных в байтах (3 байта: `byte[7] << 16 | byte[8] << 8 | byte[9]`).
7. `Payload Data`: Содержимое пакета, сериализованное через **MessagePack**.

### Особенности MessagePack типов:
- **`MaxExtValue` (MsgPack Extension Type 1)**: Используется для идентификаторов сообщений, временных меток (`time`), системных меток (`mark`), и ID пользователей (`sender`). Данные внутри Ext 1 — это запакованный int32/int64 msgpack-целое.
- **`chatId`**: Общение в чате «Избранное» передается как плоское целое число `chatId = 0` (обычный MsgPack integer).

---

## 3. Таблица ключевых оперкодов (Opcodes)

| Опкод | Название | Направление | Описание и структура payload |
|---|---|:---:|---|
| `0 / 6` | **Handshake / Init** | Out | `{ userAgent: { deviceType: "WEB", appVersion: "26.7.15", ... }, deviceId }` |
| `1` | **Ping / Pong** | Both | `null` (Heartbeat) |
| `16` | **GetProfilesBatch** | Out | `{ count: 50, userIds: [...] }` |
| `17` | **Request SMS / Auth** | Out | `{ phone: "7...", type: "START_AUTH", language: "ru", captchaToken: "..." }` |
| `18` | **Verify SMS Code** | Out | `{ token: "...", verifyCode: "12345", authTokenType: "CHECK_CODE" }` |
| `19` | **Login Token** | Out | `{ token: "...", interactive: true, chatsCount: 40 }` |
| `32` | **GetChats / Contacts**| Out | `{ count: 50, contactIds: [...] }` -> Ответ: `{ contacts: [...], chats: [...] }` |
| `33` | **GetMessages (History)**| Out| `{ chatId: id, from: msgId, count: 50, forward: 0, backward: 50 }` |
| `34` | **ContactAdd** | Out | `{ contactId: id, action: "ADD" }` |
| `46` | **SearchByPhone** | Out | `{ phone: "+79991234567" }` -> Ответ: `{ contact: {...} }` |
| `49` | **FocusChat / GetChat** | Out | `{ chatId: id, forward: 0, backward: 30, getMessages: true }` |
| `50 / 96` | **ReadMessage / Mark**| Out | `{ chatId: id, mark: msgId }` |
| `52` | **DeleteChat** | Out | `{ chatId: id }` (удаление 1-on-1 диалога) |
| `57` | **JoinChatByLink** | Out | `{ link: "..." }` -> Ответ: `{ chat: {...} }` |
| `58` | **LeaveChat** | Out | `{ chatId: id }` (выход из группы или канала) |
| `60` | **SearchGlobal** | Out | `{ query: "...", count: 30, type: "ALL" }` -> Ответ: `{ items: [...] }` |
| `64` | **Send Message / Create Chat** | Out | `{ chatId: id, message: { text: "...", cid: Ext1(cid), link: {...}, attaches: [...] } }`. Создание группы/канала: вложение `{ _type: "CONTROL", event: "new", chatType: "CHAT"|"CHANNEL", title: "...", userIds: [...] }` |
| `65 / 129`| **Typing Indicator** | Both | `{ chatId: id, type: "TEXT" }` |
| `66` | **DeleteMessage** | Out | `{ chatId: id, messageIds: [id1, id2] }` |
| `67` | **EditMessage** | Out | `{ chatId: id, messageId: id, text: "..." }` |
| `77` | **ChatAction** | Out | `{ chatId: id, userIds: [...], operation: "add" }` |
| `80` | **GetUploadURL (Photo)**| Out | `{ count: 1 }` -> Ответ: `{ url: "https://iu.oneme.ru/uploadImage..." }` |
| `81` | **ConfirmPhoto** | Out | `{ photoToken: "..." }` |
| `82` | **GetUploadURL (Video)**| Out | `{ count: 1 }` -> Ответ: `{ url: "https://iu.oneme.ru/uploadVideo..." }` |
| `83` | **GetVideoDownloadURL**| Out | `{ videoId: id }` -> Ответ: `{ url: "https://..." }` |
| `85` | **ChatSubscribe** | Out | `{ chatId: id }` |
| `87` | **GetUploadURL (File)** | Out | `{ count: 1 }` -> Ответ: `{ url: "https://iu.oneme.ru/uploadFile..." }` |
| `88` | **GetFileDownloadURL** | Out | `{ fileId: id, token: "...", itemType: "REGULAR"|"VIDEO" }` (скачивание файлов/видео) / `{ count: 1 }` (запрос upload URL аудио) |
| `89` | **ResolveLink** | Out | `{ link: "..." }` (получение метаданных инвайт-ссылки) |
| `128` | **Recv Message (Push)** | In | `{ chatId, message: { text, sender, id, cid, time, type, attaches }, mark, unread }` |
| `130` | **Read Receipt (Push)** | In | `{ chatId, mark, userId, setAsUnread, unread }` |
| `131` | **ContactUpdate (Push)**| In | `{ contact: { id, names, baseUrl, baseRawUrl, photoId } }` |
| `132` | **Presence Update (Push)**| In | `{ userId, presence: { seen: unix_ts, status: int } }` |
| `135` | **ChatUpdate (Push)** | In | `{ chat: { id, title, description, baseIconUrl } }` |
| `150` | **Emoji / Recent Sync** | In | `{ emojiList, type, updateType }` |
| `155 / 156`| **Reaction Push** | In | `{ chatId, messageId, counters, totalCount }` |
| `178` | **SendReaction** | Out/In | `{ chatId, messageId, reaction: { reactionType: "EMOJI", id: "thumbs_up" } }` -> `{ reactionInfo }` |
| `179` | **RemoveReaction** | Out/In | `{ chatId, messageId }` |
| `300` | **GetFolderChatsSuggestion** | Out | `{ folderId: "chat.channel.folder", userChatIds: [] }` -> Ответ: `{ chats: [...] }` |
| `304` | **VotePoll** | Out | `{ chatId: id, messageId: id, pollId: id, answersIds: [1, 2] }` |
| `305` | **GetPollVoters** | Out | `{ chatId: id, messageId: id, pollId: id, answerId: 1, count: 30 }` |
| `306` | **GetPollUpdates** | Out | `{ chatId: id, polls: [{ pollId: id, messageId: id }] }` |
| `307` | **PollUpdate (Push)** | In | `{ polls: [{ pollId, title, answers, state: { result, total } }] }` |

---

## 4. Пример Handshake пакета (Opcode 6)

```json
{
  "userAgent": {
    "deviceType": "WEB",
    "pushDeviceType": "WEBPUSH",
    "locale": "ru",
    "deviceLocale": "ru",
    "osVersion": "macOS",
    "headerUserAgent": "Mozilla/5.0 ...",
    "isPwa": false,
    "appVersion": "26.7.15",
    "screen": "982x1512 1.0x",
    "timezone": "Europe/Moscow"
  },
  "deviceId": "00000000-0000-4000-8000-000000000001"
}
```

---

## 5. Структура входящего сообщения (Opcode 128)

Полный пакет Opcode 128 (RecvMessage):

```
{
  chatId:         Ext1(int64),      // ID диалога / чата
  message: {
    text:         string,           // Текст сообщения
    sender:       Ext1(int64),      // ID пользователя (см. "Семантика sender")
    id:           Ext1(int64),      // ID сообщения на сервере
    cid:          Ext1(int64),      // Client ID — уникальный ID от отправителя (для дедупликации)
    time:         Ext1(int64),      // Время отправки (unix timestamp)
    type:         string,           // "USER" (обычное), "SYSTEM" и т.д.
    attaches:     []                // Вложения (PHOTO, FILE)
  },
  mark:           Ext1(int64),      // Серверная метка прочтения
  prevMessageId:  Ext1(int64),      // ID предыдущего сообщения
  ttl:            bool,             // Самоуничтожающееся сообщение
  unread:         int               // Количество непрочитанных
}
```

### Семантика поля `sender`

> **ВАЖНО**: В 1:1 диалогах (DIALOG) поле `message.sender` **ВСЕГДА** содержит **viewerID** (ID залогиненного пользователя), независимо от того, кто написал сообщение.
> Это подтверждено тестированием: `SenderID=100000001 == ViewerID=100000001` при входящем сообщении от собеседника.
>
> **Вывод**: `message.sender` в DIALOG чатах бесполезен для определения автора.
> ID собеседника = `chatId`. Ghost-пользователей (puppets) нужно создавать по `chatId`, а не по `sender`.
>
> Определение self-echo: по `cid` через `sentCIDs` sync.Map (не по sender).

### Вложения (attaches)

```
// Фото
{ _type: "PHOTO", baseUrl: "https://...", width: int, height: int }

// Файл
{ _type: "FILE", fileId: Ext1(int64), name: string, size: int }
```

---

## 6. Особенности протокола

### 6.1. GetChats (Opcode 32) — пустой ответ

При отправке Opcode 32 с `{ count: 50, contactIds: [] }` сервер возвращает `{ contacts: [] }` — **пустой список**.
Список чатов, по всей видимости, загружается при авторизации (Opcode 19 с `chatsCount: 40`), а не через отдельный Opcode 32.
Ответ на Opcode 19 содержит настройки пользователя (`user` map с токеном и конфигурацией), но чаты в ответе на данный момент **не обнаружены**.

### 6.2. Дедупликация исходящих сообщений (Self-Echo через CID)

При отправке сообщения из Matrix → MAX:
1. `SendMessage` возвращает `cid` (client ID), сохраняемый в `sentCIDs` (sync.Map)
2. MAX-сервер эхоит сообщение назад через Opcode 128
3. Мост проверяет `message.cid` — если найден в `sentCIDs`, это self-echo
4. Self-echo создаёт портальную комнату (если не существует), но **не дублирует текст** в Matrix

### 6.4. Опросы (Polls) и Live-Update
- **Опросы (Opcodes 304, 305, 306)**:
  - `Opcode 304`: Голосование / отзыв голоса (`answersIds: []`).
  - `Opcode 305`: Запрос списка проголосовавших по варианту.
  - `Opcode 306`: Запрос актуального состояния опроса (`polls: [{ pollId, messageId }]`).
- **Таймер `poll-ttl`**: Сервер MAX возвращает `poll-ttl` в `config.server` (`map[chat:5000, bigchat:15000, channel:25000]`). Мост запускает фоновый воркер `startPollSyncWorker`, опрашивающий сервер каждые 12 секунд.
- **Персистентность**: Все активные опросы сохраняются в `polls.json` (`ChatID`, `MessageID`, `PollID`, `SenderID`, `EventID`) и переживают перезапуски моста.
- **Приватность до голосования**: Сервер MAX скрывает распределение голосов `state.result` от пользователей, не принявших участие в опросе. Мост выводит `Всего: N (результаты скрыты до голосования)` и автоматически раскрывает проценты и ваш выбор при голосовании.
- **Детерминированный маппинг**: Хранилище `msg_map.json` (`max_to_event` и `event_to_max`) гарантирует попадание `m.replace` редактирований строго в актуальные Matrix-сообщения.

### 6.5. Синхронизация реакций и нормализация эмодзи (Opcodes 155, 178, 179)
- **Модель единой реакции**: В отличие от Matrix (где пользователь может прикрепить несколько реакций одновременно), в MAX пользователь может иметь только 1 активную реакцию на сообщение.
- **Замещение реакций**: При смене реакции в Element мост отзывает (`RedactEvent`) предыдущее событие реакции в Matrix, обеспечивая чистоту интерфейса.
- **Нормализация Unicode**:
  - SMP-эмодзи (`U+1F44D`, `U+1F44E`, `U+1F44C`, `U+1F44F`, `U+1F525`, `U+1F602` с кодовыми точками >= `0x10000`) передаются **без** селектора вариации `\ufe0f`.
  - BMP-символы вроде сердца (`U+2764`) обязательно требуют селектора `\u2764\ufe0f`.
- **Защита от ложных отмен**: При получении redaction-события из Matrix мост проверяет, была ли отмененная реакция замещена более новой; если была, отправка Opcode 179 в MAX пропускается.

### 6.6. Обработка «Избранного» (Saved Messages) и предотвращение лишних State Events
- В MAX «Избранное» передается с `chatId = 0` (внутренний маппинг на `viewerId`).
- Тема (`topic`) и аватар группы не наследуются. Для комнаты «Избранное» используется фирменная аватарка `saved_messages.png` с градиентным бейджем MAX.
- При перезапусках моста `SetBadgedRoomAvatar` выполняет строгую проверку совпадения сохраненного `mxc://` и не спамит повторными `m.room.avatar` State Events в таймлайн.

### 6.7. Закрытие и удаление чатов (Opcode 135 `status: CLOSED`)
- При удалении или закрытии группового чата в приложении MAX сервер рассылает пуш-пакет `Opcode 135` со структурой `{ "chat": { "id": id, "status": "CLOSED", "participants": {} } }`.
- При получении `status: "CLOSED"` или `"DELETED"` мост мгновенно удаляет чат из `portals.json` и Synapse, предотвращая ошибки `chat.denied` («Чат закрыт»).

### 6.8. Жизненный цикл порталов и флаг `Ignored` (Предотвращение спама инвайтами)
- **Новые входящие сообщения**: Для ранее неизвестных контактов мост автоматически создает портальную комнату и отправляет приглашение пользователю в Element.
- **Отклонение / Выход из комнаты**: Если пользователь покидает комнату или отклоняет приглашение в Element, мост помечает чат флагом `Ignored: true` в `portals.json`. Последующие сообщения от этого чата (например, SMS-коды) сохраняются в метаданных без повторного создания комнат и без всплывающих инвайтов.
- **Восстановление чата**: Команда `создать <номер>` снимает флаг `Ignored` и подгружает последние сообщения через `Opcode 49` (`GetMessagesEx`).

---

## 7. Особенности интерактивной авторизации (SMS & Captcha)

1. **Запрос SMS (`Opcode 17`)**:
   - **Требование к сессии**: Вызов `Opcode 17` при имеющейся активной cookie авторизации приводит к ошибке `Must be NEW session` (`Cmd=3`). Для входа нового номера необходимо предварительно очистить авторизационную cookie `__oneme_auth` и переподключить WebSocket.
   - **Проверка каптчи**: При отсутствии валидного `captchaToken` сервер MAX возвращает отказ `captcha.validation-failed` (`Проверка не пройдена, попробуйте ещё раз`). Для отправки SMS необходимо либо решить Yandex SmartCaptcha на виджете `id.vk.ru`, либо передать полученный `captchaToken` в `Opcode 17`.

2. **Проверка кода SMS (`Opcode 18`)**:
   - Поле `token` принимает токен подтверждения сессии (полученный в ответе на `Opcode 17`) либо сам номер телефона без `+`.
   - Поле `authTokenType` должно содержать константу `"CHECK_CODE"`.
   - При успешном завершении сервер возвращает событие `Opcode 19` (`LoginToken`) с верифицированным сессионным токеном и профилем пользователя.

---

## 8. Подтвержденные результаты исследований

- **Handshake (`Opcode 6`)**:  Успешно (Конфигурация сервера `location: RU`, `phone-auth-enabled: true`).
- **SMS Request (`Opcode 17`) & Verify (`Opcode 18`)**:  Успешно (Авторизация по SMS с поддержкой Captcha).
- **Send Message (`Opcode 64`)**:  Успешно (Текст, форматирование HTML, ответы `m.in_reply_to`, адресация 1-on-1 по XOR DialogID).
- **Recv Message (`Opcode 128`)**:  Успешно (Входящие сообщения, фото, файлы, аудио/видео, стикеры WebP/PNG, реакции, опросы).
- **Polls (`Opcode 304, 305, 306`)**:  Успешно (Отображение, учет приватности, фоновый Live-Update по `poll-ttl`, `polls.json`).
- **Reactions (`Opcode 155, 156, 178, 135, 128` / `Opcode 64`)**: Успешно (Двусторонняя синхронизация `m.reaction` в реальном времени).
- **Read Receipts (`Opcode 50 / 96 / 130`)**:  Успешно (Отметки о прочтении между Matrix и MAX).
- **Online Presence (`Opcode 132`)**:  Успешно (Фокусировка активного чата при переходе пользователя в сеть).
- **Ghost Avatars & Names (`Opcode 32`)**:  Успешно (Генерация 5 фирменных градиентных аватарок MAX с бейджем и автосинхронизация имен).
- **Global Search & Channels (`Opcode 60, 57, 64`)**: Успешно (Глобальный поиск каналов/групп, вступление по ссылке и создание бесед).
- **Voice Messages & Waveforms (`Opcode 88, 128 / MSC3245, MSC1767`)**: Успешно (Транскодирование аудио в Ogg Opus, генерация волновой формы на 64 бара и нативный плеер Element X).
- **Video Attachments & Direct Downloads (`Opcode 82, 83, 88, 128`)**: Успешно (Прямое скачивание видео и файлов по `fileId` и `token` через Opcode 88, извлечение метаданных `preview: VIDEO`, публикация нативных событий `m.video` с превью, конфигурируемые лимиты `max_video_size_mb` и `max_video_duration` с карточкой перехода в MAX).
- **Ghost Puppets Lifecycle & Typing Isolation (`Opcode 129, 131, 32, 128`)**: Успешно (Изоляция индикаторов набора текста от инвайта кукол в комнаты, предварительная установка имени и аватара куклы `prepareGhostProfile` до события `join` без паразитного спама переименований).
- **Reconnect Grace Period**: Успешно (Фильтрация ложных уведомлений о разрыве соединения с помощью настраиваемой задержки `disconnect_notice_delay: 30s`).
