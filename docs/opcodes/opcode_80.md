# Opcode 80 — Request Photo Upload URL (Запрос URL загрузки изображений)

## Статус проверки
 **Проверено на практике**

---

## Описание
Запрашивает у сервера MAX одноразовый HTTP POST URL (`uploadImage`) для выгрузки изображения на CDN-сервер `su.oneme.ru` или `iu.oneme.ru`.

---

## Формат запроса
- **Cmd**: `0`
- **Opcode**: `80`
- **Payload**:
  - `count`: `int` (обычно 1)

```json
{
  "cmd": 0,
  "seq": 3,
  "opcode": 80,
  "payload": {
    "count": 1
  }
}
```

---

## Формат ответа
- **Cmd**: `1`
- **Opcode**: `80`
- **Payload**:
  - `url`: `https://su.oneme.ru/uploadImage?apiToken=...&photoIds=<photoID>`

```json
{
  "cmd": 1,
  "seq": 3,
  "opcode": 80,
  "payload": {
    "url": "https://su.oneme.ru/uploadImage?apiToken=rqPSy9...&photoIds=WggYnm8gg8WuFS%2BEFNfnDoa0wxmDCB3POKCVTgzpjBT8ULGQA3Rsbg%3D%3D"
  }
}
```

---

## Последующая загрузка по HTTP POST
1. Вызывается **Opcode 65** (`chatId`, `type: "PHOTO"`).
2. Выполняется `HTTP POST` на полученный `url` с `multipart/form-data`:
   - Имя поля формы должно быть строго **`name="file"`** (`Content-Type: image/jpeg` или `image/png`).
3. Сервер возвращает JSON вида:
```json
{
  "photos": {
    "WggYnm8gg8WuFS+EFNfnDoa0wxmDCB3POKCVTgzpjBT8ULGQA3Rsbg==": {
      "token": "LZttMMMXOWoUZYy/9MWB7q..."
    }
  }
}
```

---

## Нюансы и подводные камни
- ️ **Сопоставление photoId**: Ключ в мапе `photos` содержит неэкранированную строку `photoId` (URL-decoded). При извлечении параметра `photoIds` из query-строки его необходимо URL-декодировать (`Query().Get("photoIds")`), чтобы ключи совпали 1 в 1.
- Использование случайной итерации мапы `range res.Photos` приводит к взятию старых файлов из кэша.
