# Opcode 87 — Request File Upload URL (Запрос URL загрузки произвольного файла)

## Статус проверки
️ **Частично проверено** (загрузка документов и архивов)

---

## Описание
Запрашивает у сервера URL (`uploadFile`) для загрузки документов (PDF, TXT, ZIP, APK и т.д.).

---

## Формат запроса
- **Cmd**: `0`
- **Opcode**: `87`
- **Payload**:
  - `count`: `int` (1)

```json
{
  "cmd": 0,
  "seq": 35,
  "opcode": 87,
  "payload": {
    "count": 1
  }
}
```

---

## Формат ответа
- **Cmd**: `1`
- **Opcode**: `87`
- **Payload**:
  - `url`: `https://su.oneme.ru/uploadFile?...`
  - `fileId`: `int64` / `string`

---

## Нюансы
- Отправка в Opcode 64 производится с полем `_type: "FILE"` и полученным `fileId` / `fileToken`.
- Перед загрузкой по HTTP POST отправляется Opcode 65 (`type: "FILE"`).
