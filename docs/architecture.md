# Архитектура `mautrix-max`

Документ описывает актуальное устройство моста `mautrix-max` (`github.com/papaklim/mautrix-max`), потоки обработки событий, схему базы данных и модель сквозного шифрования (E2EE).

---

## 1. Компонентная схема

```mermaid
flowchart TB
    classDef client fill:#1f2937,stroke:#6b7280,color:#f9fafb
    classDef synapse fill:#1e293b,stroke:#64748b,color:#f8fafc
    classDef bridge fill:#172554,stroke:#3b82f6,color:#eff6ff
    classDef db fill:#052e16,stroke:#22c55e,color:#f0fdf4
    classDef max fill:#2e1065,stroke:#a855f7,color:#faf5ff

    subgraph Clients["Клиенты"]
        MatrixClient["Matrix Client<br/>Element / Element X / FluffyChat"]:::client
        MaxClient["MAX App<br/>Mobile / Web"]:::max
    end

    subgraph Homeserver["Matrix Homeserver (Synapse)"]
        Synapse["Synapse CS/AS API<br/>:8008"]:::synapse
        MediaStore["Authenticated Media Store<br/>MSC3916"]:::synapse
    end

    subgraph Bridge["mautrix-max (:29318)"]
        CLI["cmd/mautrix-max<br/>CLI, -g/-c/-r, flock"]:::bridge
        Core["internal/bridge<br/>Bridge, UserManager, User"]:::bridge
        RouterMX["Matrix Router &amp;<br/>Command Registry"]:::bridge
        RouterMAX["MAX Opcode Router<br/>Dispatch Table"]:::bridge
        E2EE["E2EE Engine<br/>Megolm/Olm, SAS, Cross-Signing"]:::bridge
        Media["Media Pipeline<br/>JPEG/EXIF, ffmpeg, Waveform, Badges"]:::bridge
        CDP["Per-User Headless Chromium<br/>CDP Auth"]:::bridge
        Caches["internal/cache<br/>Bounded TTLCache"]:::bridge
        Fmt["internal/formatting<br/>MAX UTF-16 -&gt; Matrix HTML"]:::bridge
        Log["internal/logging<br/>Unified zerolog"]:::bridge
        SDK["pkg/maxgo<br/>Binary WebSocket / MsgPack / LZ4"]:::bridge
    end

    DB[("PostgreSQL / SQLite<br/>users, portals, message_mappings,<br/>contacts, active_polls, crypto_*")]:::db

    MatrixClient <--> Synapse
    Synapse <--> MediaStore
    Synapse <-- "AppService Transactions<br/>MSC2409 / MSC3202" --> RouterMX
    CLI --> Core
    Core --> RouterMX
    Core --> RouterMAX
    Core --> E2EE
    Core --> Media
    Core --> CDP
    Core --> Caches
    Core --> Fmt
    Core --> Log
    Core --> DB
    Core <--> SDK
    SDK <-- "wss://api.oneme.ru/websocket" --> MaxClient
```

### Поток сообщений (Matrix E2EE <-> MAX)

```mermaid
sequenceDiagram
    autonumber
    actor User as Пользователь (Element X)
    participant Synapse as Matrix Synapse
    participant Bridge as mautrix-max
    participant MAX as MAX WebSocket

    User->>Synapse: m.room.encrypted (Megolm)
    Synapse->>Bridge: AppService Transaction (events + MSC3202 to_device)
    Bridge->>Bridge: Decrypt Megolm + проверка relayed marker
    Bridge->>Bridge: Pre-register CID в sentCIDs (TTLCache)
    Bridge->>MAX: Opcode 64 SendMessage (cid, chatId, text)
    MAX-->>Bridge: Opcode 128 Echo (тот же cid)
    Bridge->>Bridge: CID найден в sentCIDs -> эхо подавлено

    MAX-->>Bridge: Opcode 128 Входящее сообщение от контакта
    Bridge->>Bridge: Per-(mxid, chatID) lock + UTF-16 -> HTML
    Bridge->>Synapse: SendMessageEvent от @max_<id> (с net.mautrix.max.relayed=true)
    Synapse->>User: Отображение в портальной комнате
```

### Поток браузерного входа (CDP) и SAS-верификации

```mermaid
sequenceDiagram
    autonumber
    actor User as Пользователь (Control Room)
    participant Bridge as mautrix-max (cdpLoginSession)
    participant Chrome as Headless Chromium
    participant MAX as web.max.ru / api.oneme.ru

    User->>Bridge: вход +79991234567
    Bridge->>Chrome: Запуск изолированной сессии для mxid
    Chrome->>MAX: Открытие web.max.ru + ввод номера + VK Captcha
    MAX-->>User: SMS / Push-код подтверждения
    User->>Bridge: код 123456
    Bridge->>User: RedactEvent (удаление сообщения с кодом через 1с)
    Bridge->>Chrome: Ввод кода (и при необходимости 2FA пароля)
    Chrome-->>Bridge: localStorage __oneme_auth (token, viewerId)
    Bridge->>Bridge: Генерация UUID v4 DeviceID + SaveToDB()
    Bridge->>MAX: WebSocket Handshake (Opcode 6) + Auth (Opcode 19)
    Bridge-->>User: Запуск SAS-верификации (m.key.verification)
```

---

## 2. Структура репозитория

```text
.
├── cmd/mautrix-max/          # Тонкая точка входа: CLI-флаги, -g генерация registration.yaml, flock, shutdown
├── pkg/maxgo/                # Переиспользуемая Go-библиотека клиентского протокола MAX
│   ├── client.go             # WebSocket-транспорт, reconnect, heartbeat, Send/SendAndWait
│   ├── packet.go, lz4.go     # 10-байтный бинарный заголовок, MsgPack Ext 1, LZ4
│   ├── auth.go               # Handshake, login by token, SMS/2FA RPC
│   ├── messages.go           # Отправка/правка/удаление сообщений, реакции, typing, опросы
│   ├── chats.go              # Диалоги, группы, каналы, история, инвайты
│   ├── contacts_search.go    # Профили, поиск по телефону, глобальный поиск и рекомендации
│   ├── media.go              # Загрузка и получение CDN-ссылок фото/видео/файлов/голосовых
│   └── types.go              # Типы пакетов и константы опкодов
├── internal/
│   ├── cache/                # Потокобезопасный ограниченный TTLCache[K, V]
│   ├── formatting/           # Конвертер UTF-16 элементов разметки MAX в Matrix HTML
│   ├── logging/              # Единая настройка zerolog + адаптер стандартного log
│   └── bridge/               # Ядро Matrix-моста
│       ├── bridge.go         # Фасад Bridge, инициализация AppService, БД, E2EE, UserManager
│       ├── config.go         # Загрузка/сохранение/валидация config.yaml и политика E2EE
│       ├── registration.go   # Генерация Synapse registration.yaml
│       ├── permissions.go    # Матрица прав (admin / user / relay / deny)
│       ├── db_*.go           # Слой БД (PostgreSQL / SQLite): core, users/portals, messages, contacts/polls
│       ├── user_manager.go   # Multi-tenant управление пользователями и их WebSocket-сессиями
│       ├── user.go           # Модель User, изолированные порталы, Outbox, PostAuthSync
│       ├── router.go         # Входящие AppService транзакции (события, ephemeral, to-device)
│       ├── matrix_*.go       # Обработка сообщений, реакций, membership, канальных команд
│       ├── cmd_*.go          # Реестр команд и обработчики (auth, admin, portals)
│       ├── opcode_*.go       # Диспетчер и обработчики опкодов MAX
│       ├── portal*.go        # Жизненный цикл портальных комнат и Matrix Spaces
│       ├── ghost.go          # Виртуальные пользователи (@max_<id>), резолвер контактов (singleflight)
│       ├── media*.go         # Обработка вложений, ffmpeg-постеры, MSC3245 waveform
│       ├── avatar_badge.go   # Генерация аватаров с бейджем MAX и SHA-256 дедупликация
│       ├── crypto*.go        # Megolm/Olm, кросс-подпись, авто-доверие
│       ├── verification.go   # Интерактивная SAS-верификация (m.key.verification.*)
│       └── cdp.go            # Per-user Headless Chromium авторизация и регистрация
└── docs/                     # Документация архитектуры, протокола, опкодов и CDP-входа
```

---

## 3. Мульти-тенантность и изоляция

- Каждый Matrix-пользователь представлен собственным объектом `User` в `UserManager` с независимым `pkg/maxgo.Client`, собственным `ControlRoomID`, персональным Matrix Space и отдельными порталами `(chat_id, receiver_mxid)`.
- Личные диалоги MAX вычисляются детерминированно: `dialogID = viewerID ^ partnerID`.
- События внутри одного `(mxid, chatID)` сериализуются через per-user/chat блокировки, а создание порталов защищено per-chat lock — это исключает дубли комнат и нарушение порядка сообщений.
- Сессии Headless Chromium (`cdpLoginSession`) изолированы по `id.UserID` и используют уникальные временные файлы через `os.CreateTemp`.

---

## 4. Модель хранения данных

Поддерживаются PostgreSQL (рекомендуется для продакшена) и SQLite (`_foreign_keys=on&_journal_mode=WAL`).

Основные таблицы:
- **`users`**: `mxid` (PK), `max_viewer_id`, `phone`, `token`, `device_id`, `control_room_id`, `space_room_id`, `is_authed`, `created_at`, `updated_at`.
- **`portals`**: `(chat_id, receiver_mxid)` (PK), `room_id`, `title`, `avatar`, `badged_avatar`, `avatar_hash` (SHA-256 исходных байтов для дедупликации ротирующихся `?r=` URL MAX CDN), `topic`, `chat_type`, `first_msg_id`, `last_msg_id`, `ignored`.
- **`message_mappings`**: `(max_msg_id, room_id)` (PK), `matrix_event_id`, `chat_id`, `sender_mxid`, `created_at`.
- **`contacts`**: `user_id` (PK), `display_name`, `avatar_url`, `avatar_mxc`, `presence_status`, `last_seen`, `presence_updated_at`, `updated_at`.
- **`active_polls`**: `message_id` (PK), `chat_id`, `poll_id`, `sender_id`, `event_id`, `last_seen`.
- **`crypto_*`**: таблицы `mautrix-go/crypto/sql_store_upgrade` (хранятся в той же PostgreSQL БД или в `crypto.db` при SQLite).

---

## 5. E2EE (MSC2409 / MSC3202) и верификация

- Мост получает `to_device` события (Olm / `m.room_key` / `m.key.verification.*`) напрямую через AppService-транзакции (MSC2409 + MSC3202), обходя ограничение `/sync` для AppService-пользователей в Synapse.
- Перед передачей зашифрованных `to_device` пакетов в `OlmMachine` выставляется корректный `event.ToDeviceEncrypted` и сбрасывается `evt.Content.Parsed = nil`, что гарантирует прием сессионных ключей от Element X (Matrix Rust SDK).
- Поддерживается интерактивная SAS-верификация (`verification.go`) с двусторонней кросс-подписью (`SignUser`) и автоматической ротацией исходящих Megolm-сессий после подтверждения.
- Политика доверия (`min_trust_level`) и раздача ключей (`allow_key_sharing`, по умолчанию `false`) настраиваются в `config.yaml`.

---

## 6. Защита от эхо-дублей и ограничение памяти

- Исходящие сообщения из Matrix регистрируют `CID` до отправки в WebSocket (`sentCIDs`) и токены медиа (`sentPhotoTokens`, `sentFileTokens`); входящие от MAX помечаются полем `net.mautrix.max.relayed: true` в JSON-контенте.
- Все оперативные кэши дедупликации, закрепленных сообщений, членства гостов и сессий поиска работают через `internal/cache.TTLCache` с ограничением по количеству элементов и TTL, что предотвращает линейный рост потребления RAM.
- Обновление аватарок порталов защищено проверкой SHA-256 байтов исходного фото (`portals.avatar_hash`): смена подписанного параметра `?r=...` на CDN MAX при неизменном изображении не приводит к повторной загрузке в Synapse и спаму событиями `m.room.avatar`.

---

## 7. Дополнительная документация

- [Спецификация бинарного протокола MAX](protocol.md)
- [Подробные заметки по реверс-инжинирингу протокола MAX](reverse-engineering.md)
- [Справочник опкодов MAX](opcodes/README.md)
- [Поток браузерной авторизации и регистрации (CDP)](cdp-auth.md)
