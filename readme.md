# 🗂️ Downloader Service

Простой сервис на Go для управления задачами скачивания файлов.  

## ✨ Возможности
- Создание задач из списка URL
- Очередь скачивания и пул воркеров
- Резюмирование загрузок и атомарная запись на диск
- REST API для управления задачами
- Хранение состояния задач в файловой системе (`data/tasks`)

---

## 🚀 Запуск

```bash
go run ./cmd/main.go
````

или с параметрами:

```bash
go run ./cmd/main.go \
  -addr :8080 \
  -data-dir ./data/tasks \
  -workers 4 \
  -http-timeout 0
```

По умолчанию сервис слушает: **[http://localhost:8080](http://localhost:8080)**
Все данные сохраняются в директории: **./data/tasks**

---

## 🔌 REST API

### Создать задачу

`POST /tasks`

```json
{
  "urls": [
    "https://example.com/file1.zip",
    "https://example.com/file2.jpg"
  ]
}
```

**Ответ:**

```json
{
  "task_id": "20251001t155045-7a9c2b1f"
}
```

---

### Получить задачу

`GET /tasks/{id}`

```json
{
  "id": "20251001t155045-7a9c2b1f",
  "created_at": "2025-10-01T15:50:45Z",
  "status": "running",
  "total": 2,
  "done": 1,
  "failed": 0,
  "items": [
    {
      "url": "https://example.com/file1.zip",
      "file_name": "file1.zip",
      "status": "done",
      "downloaded": 10485760,
      "size": 10485760
    },
    {
      "url": "https://example.com/file2.jpg",
      "file_name": "file2.jpg",
      "status": "downloading",
      "downloaded": 123456,
      "size": 204800
    }
  ]
}
```

---

### Список задач

`GET /tasks`

```json
[
  {
    "id": "20251001t155045-7a9c2b1f",
    "created_at": "2025-10-01T15:50:45Z",
    "status": "running",
    "total": 2,
    "done": 1,
    "failed": 0
  }
]
```

---

## 📌 Примеры cURL

Создать задачу:

```bash
curl -X POST http://localhost:8080/tasks \
  -H "Content-Type: application/json" \
  -d '{"urls":["https://example.com/file1.zip","https://example.com/file2.jpg"]}'
```

Получить задачу:

```bash
curl http://localhost:8080/tasks/<task_id>
```

Список задач:

```bash
curl http://localhost:8080/tasks
```

---

## 🛠️ Архитектура

```
internal/
  domain/     # сущности: Task, Item, статусы
  storage/    # файловое хранилище задач (meta.json)
  queue/      # внутренняя очередь заданий
  usecase/    # бизнес-логика (создание задач, retry, прогресс)
  downloader/ # низкоуровневый клиент HTTP-загрузок
  worker/     # пул воркеров, выполняющих загрузки
  httpapi/    # REST API
cmd/
  main.go     # точка входа
```

---

## 📂 Директория данных

```
data/tasks/<taskID>/
  meta.json   # описание задачи
  <file>.part # временные файлы во время загрузки
  <file>      # готовые файлы после завершения
```

---

## 📝 TODO

* Ограничение скорости скачивания
* Поддержка паузы/отмены задач через API
* Экспорт метрик в Prometheus

