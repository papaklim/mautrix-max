# Opcode 118 — Send Inline Callback (`CALLBACK`)

## Статус проверки
**Проверено**

---

## Описание
Отправляет серверу MAX нажатие интерактивной кнопки типа `CALLBACK` из вложения `INLINE_KEYBOARD`.

---

## Формат запроса
- **Cmd**: `0`
- **Opcode**: `118`
- **Payload**:
  - `callbackId`: `string` (идентификатор клавиатуры из `attaches[].callbackId`)
  - `type`: `"CALLBACK"`
  - `payload`: `string` (непрозрачные данные кнопки из `keyboard.buttons[][].payload`)
  - `timestamp`: `int64` (Unix timestamp в миллисекундах)

```json
{
  "cmd": 0,
  "seq": 42,
  "opcode": 118,
  "payload": {
    "callbackId": "cb-12345",
    "type": "CALLBACK",
    "payload": "menu:confirm",
    "timestamp": 1798837090000
  }
}
```

---

## Формат ответа
- **Cmd**: `1`
- **Opcode**: `118`
- **Payload**:
  - `success`: `bool` (`true` при подтверждении нажатия, `false` при отказе)
  - `message` / `chat` *(опционально)*: обновленное сообщение бота (если бот отредактировал меню в ответ на нажатие).
