# Opcode 82 — Request Video Upload URL (Запрос URL загрузки видео)

## Статус проверки
 **Исследуется / Не проверено** (найдено в бандле `Diu478fp.js` и репозитории `vkmax`)

---

## Описание
Запрашивает у сервера MAX одноразовый URL (`uploadVideo`) для выгрузки видеофайлов с чанкованием.

---

## Формат запроса
- **Cmd**: `0`
- **Opcode**: `82`
- **Payload**:
  - `count`: `int` (1)
  - `fileSize`: `int64` (размер видео в байтах)

```json
{
  "cmd": 0,
  "seq": 30,
  "opcode": 82,
  "payload": {
    "count": 1,
    "fileSize": 10485760
  }
}
```

---

## Формат ответа
- **Cmd**: `1`
- **Opcode**: `82`
- **Payload**:
  - `url`: `https://su.oneme.ru/uploadVideo?...`
  - `videoId`: `int64`

---

## Заметки
Перед выгрузкой рекомендуется отправлять Opcode 65 (`type: "VIDEO"`).
