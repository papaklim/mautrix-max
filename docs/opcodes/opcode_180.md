# Opcode 180 — Get Reactions Bulk (`GET_REACTIONS_BULK`)

## Статус проверки
**Проверено**

---

## Описание
Пакетный запрос сводки реакций по списку `messageIds` в чате. Используется для подгрузки чужих реакций в групповых чатах, по которым сервер MAX не отправляет фоновые push-уведомления.

---

## Формат запроса
- **Cmd**: `0`
- **Opcode**: `180`
- **Payload**:
  - `chatId`: `MaxExtValue` (ID чата)
  - `messageIds`: `[]MaxExtValue` (массив ID сообщений MAX)

```json
{
  "cmd": 0,
  "seq": 55,
  "opcode": 180,
  "payload": {
    "chatId": -73130855918956,
    "messageIds": [117832310915153036, 117832310915153040]
  }
}
```

---

## Формат ответа
- **Cmd**: `1`
- **Opcode**: `180`
- **Payload**:
  - `messagesReactions`: объект, где ключ — строковый `msgID`, а значение содержит `yourReaction` (опционально), `totalCount` и массив `counters` (`{"reaction": "<emoji>", "count": <int>}`).
