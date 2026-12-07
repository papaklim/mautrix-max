# Документация Опкодов Протокола MAX

В данной директории находится подробная спецификация каждого опкода WebSocket-протокола MAX (`wss://api.oneme.ru/websocket`), выявленного в ходе реверс-инжиниринга веб-клиента `web.max.ru` (бандл `Diu478fp.js`), репозитория `vkmax` (`nsdkinx/vkmax`) и практических захватов сетевого трафика.

## Статусы проверки:
- **[Проверено]** — опкод полностью протестирован, его поведение и структура данных подтверждены в продакшене/мосте.
- **[Частично]** — базовый функционал работает, но отдельные флаги или редкие сценарии требуют дальнейшей проверки.
- **[Исследуется]** — опкод найден в бандле JS-клиента или репозитории `vkmax`, зафиксирован в типах.
- **[Отключен]** — устаревший или неподдерживаемый сервером протокол.

---

## Полный реестр опкодов MAX Protocol

| Опкод | Имя / Назначение | Источник | Статус в мосте | Файл / Описание |
|---|---|---|---|---|
| **0 / 6** | `InitHandshake` / UserAgent | JS Bundle / Трафик | [Проверено] | Отправляет параметры устройства, OS, версию клиента `26.7.15`, UUID `DeviceID` |
| **1** | `Heartbeat` (Ping / Pong) | Трафик / vkmax | [Проверено] | [opcode_01.md](opcode_01.md) — поддержание WS соединения |
| **2** | `StartSession` | JS Bundle | [Частично] | Инициализация сессии |
| **16** | `GetProfilesBatch` | JS Bundle | [Проверено] | [opcode_16.md](opcode_16.md) — пакетный запрос профилей |
| **17** | `RequestSMS` / Auth Check | Трафик / vkmax | [Проверено] | [opcode_17.md](opcode_17.md) — запрос СМС / VK ID Captcha |
| **18** | `VerifySMS` | Трафик / vkmax | [Проверено] | [opcode_18.md](opcode_18.md) — валидация кода подтверждения |
| **19** | `LoginToken` / Session Resume | Трафик / vkmax | [Проверено] | Вход по токену (`interactive: true`, `chatsCount: 40`) |
| **23 / 224** | `SessionAuth` / `Auth` | JS Bundle | [Частично] | Альтернативные типы аутентификации |
| **32** | `GetChats` / `GetContacts` | Трафик / vkmax | [Проверено] | [opcode_32.md](opcode_32.md) — список контактов и диалогов |
| **33** | `GetMessages` (Deprecated) | TamTam legacy | [Отключен] | [opcode_33.md](opcode_33.md) — устаревший опкод (заменён на Opcode 49) |
| **34** | `ContactAdd` | `nsdkinx/vkmax` | [Проверено] | Добавление контакта в адресную книгу (`action: "ADD"`) |
| **46** | `SearchByPhone` | Трафик / JS Bundle | [Проверено] | Поиск пользователей по номеру телефона (`phone: "+7..."`) |
| **49** | `GetHistory` / `FocusChat` | Трафик / vkmax | [Проверено] | [opcode_49.md](opcode_49.md) — получение истории сообщений и фокус чата |
| **50 / 96** | `ReadMessage` / Mark Read | Трафик / JS Bundle | [Проверено] | [opcode_96.md](opcode_96.md) — отметка прочтения сообщений |
| **52** | `DeleteChat` | Трафик / JS Bundle | [Проверено] | [opcode_52.md](opcode_52.md) — удаление чата/диалога в MAX |
| **54** | `ClearChat` | Трафик / JS Bundle | [Проверено] | [opcode_54.md](opcode_54.md) — очистка истории сообщений в MAX |
| **57** | `JoinChatByLink` | Трафик / JS Bundle | [Проверено] | [opcode_57.md](opcode_57.md) — вступление в группу по ссылке |
| **58** | `LeaveChat` | Трафик / JS Bundle | [Проверено] | [opcode_58.md](opcode_58.md) — выход из группы в MAX |
| **60** | `MsgSearchGlobal` | JS Bundle / Трафик | [Проверено] | [opcode_60.md](opcode_60.md) — глобальный поиск каналов, групп и ботов |
| **64** | `SendMessage` | Трафик / vkmax | [Проверено] | [opcode_64.md](opcode_64.md) — отправка текста, ответов (link), фото, файлов |
| **65 / 129** | `UploadTyping` / `NotifTyping` | Трафик / JS Bundle | [Проверено] | [opcode_65.md](opcode_65.md) — отправка и прием набора текста |
| **66** | `DeleteMessage` | Трафик / JS Bundle | [Проверено] | Удаление сообщений по списку ID (`messageIds`) |
| **67** | `EditMessage` | JS Bundle | [Проверено] | Редактирование текста сообщения |
| **77** | `ChatAction` | `nsdkinx/vkmax` | [Проверено] | Добавление/удаление участников в групповой чат |
| **80** | `GetUploadURL` (`uploadImage`) | Трафик / JS Bundle | [Проверено] | [opcode_80.md](opcode_80.md) — получение URL загрузки фото в CDN |
| **81** | `ConfirmPhoto` / `SetAvatar` | JS Bundle / vkmax | [Частично] | [opcode_81.md](opcode_81.md) — установка фото профиля (`photoToken`) |
| **82** | `GetUploadURL` (`uploadVideo`) | JS Bundle / vkmax | [Исследуется] | [opcode_82.md](opcode_82.md) — запрос URL загрузки видео в CDN |
| **85** | `ChatSubscribe` | JS Bundle | [Частично] | Подписка на обновления каналов и публичных чатов |
| **87** | `GetUploadURL` (`uploadFile`) | Трафик / JS Bundle | [Проверено] | [opcode_87.md](opcode_87.md) — загрузка произвольных документов/файлов |
| **88** | `GetFileDownloadURL` / Voice | Трафик / JS Bundle | [Частично] | [opcode_88.md](opcode_88.md) — URL скачивания файлов и голосовых |
| **89** | `ResolveLink` | Трафик / JS Bundle | [Проверено] | [opcode_89.md](opcode_89.md) — резолвинг ссылок приглашения |
| **128** | `RecvMessage` (Push) | Трафик | [Проверено] | Входящие сообщения, вложения, системные события |
| **130** | `NotifRead` (Push) | Трафик | [Проверено] | Входящее уведомление о прочтении собеседником |
| **131** | `NotifContactUpdate` (Push) | JS Bundle / Трафик | [Проверено] | Пуш об изменении профиля/аватарки контакта |
| **132** | `NotifPresence` (Push) | Трафик | [Проверено] | [opcode_132.md](opcode_132.md) — онлайн-статусы пользователей (`seen`, `m.presence`) |
| **135** | `NotifChatUpdate` (Push) | JS Bundle / Трафик | [Проверено] | [opcode_135.md](opcode_135.md) — пуш об изменении параметров чата или закрытии группы (`status: CLOSED`) |
| **150** | `EmojiRecentSync` | JS Bundle | [Частично] | Синхронизация недавних эмодзи/стикеров |
| **155 / 156** | `NotifReaction` (Push) | Трафик | [Проверено] | [opcode_155.md](opcode_155.md) — пуш реакций в чатах и личных диалогах |
| **178** | `SendReaction` | Трафик / JS Bundle | [Проверено] | [opcode_178.md](opcode_178.md) — установка и замена эмодзи-реакции на сообщении |
| **179** | `RemoveReaction` | Трафик / JS Bundle | [Проверено] | [opcode_179.md](opcode_179.md) — снятие активной реакции с сообщения |
| **158** | `MobileLogin` | JS Bundle | [Частично] | Авторизация мобильных клиентов |
| **300** | `GetFolderChatsSuggestion` | JS Bundle / Трафик | [Проверено] | [opcode_300.md](opcode_300.md) — рекомендации каналов платформы MAX |
| **304** | `VotePoll` | JS Bundle / Трафик | [Проверено] | Голосование и отзыв голоса в опросах |
| **305** | `GetPollVoters` | JS Bundle / Трафик | [Проверено] | Получение списка проголосовавших пользователей |
| **306** | `GetPollUpdates` | JS Bundle / Трафик | [Проверено] | Запрос статистики и live-обновлений результатов опроса |
| **307** | `NotifPollUpdate` (Push) | JS Bundle / Трафик | [Проверено] | [opcode_307.md](opcode_307.md) — пуш обновления результатов опроса |
