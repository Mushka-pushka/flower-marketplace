# Flower Marketplace — онлайн-маркетплейс цветочной продукции

Дипломный проект: маркетплейс цветов и букетов с поиском по тегам и асинхронной обработкой заказов и платежей.

## Технологии

- **Backend:** Go, микросервисы (auth, catalog, order, payment) и API gateway
- **Frontend:** React 19 + TypeScript, Vite, Tailwind CSS 4, React Router, Axios
- **База данных:** PostgreSQL 16 (одна база `flower_marketplace`)
- **Поиск:** SereneDB (BM25 + русский стеммер + векторные эмбеддинги `multilingual-e5-small`)
- **LLM:** Ollama (`qwen2.5:3b`) для RAG-ассистента
- **Кэш:** Valkey (кэш результатов поиска, 60 минут)
- **Брокер сообщений:** RabbitMQ
- **Хранилище файлов:** S3-совместимое (Silo/MinIO)
- **Документация API:** Swagger у каждого сервиса (`/swagger/`)
- **Тесты API:** коллекция Postman (E2E через gateway)

## Архитектура

| Компонент | Порт | Назначение |
|---|---|---|
| gateway | 8080 | единая точка входа, маршрутизация и CORS |
| auth-service | 8081 | регистрация, вход, JWT, профиль, администрирование |
| catalog-service | 8082 | товары, категории, поиск, корзина, избранное, отзывы, адреса, ассистент |
| order-service | 8083 | заказы, статусы, отмена, аналитика продавца (Postgres и OLAP на SereneDB) |
| payment-service | 8084 | платежи (sandbox), возвраты |
| embedder | 8090 | сервис эмбеддингов (`multilingual-e5-small`) |
| ollama | 11434 | локальная LLM (`qwen2.5:3b`) для ассистента |
| SereneDB | 7890 | полнотекстовый и векторный индекс |
| frontend (Vite) | 5173 | веб-интерфейс |

Gateway проксирует запросы по префиксу `/api/v1/...`. Токены проверяют сами сервисы. Заголовки `X-User-ID` и `X-User-Role`, присланные клиентом, gateway отбрасывает. Маршруты `/api/v1/internal/*` наружу не публикуются.

## Асинхронная обработка

Заказ и платёж обмениваются событиями через RabbitMQ:

- после оплаты платёжный сервис публикует событие, и заказ переходит из `pending` в `paid`;
- при отмене заказа публикуется событие, по которому заказ получает статус `cancelled`;
- при создании заказа и смене статусов формируются уведомления (отправка писем сейчас эмулируется записью в лог).

Остатки товара и цены запрашиваются по HTTP из catalog-service.

События заказов пишутся в outbox (`outbox_events`) в той же транзакции, что и изменение заказа, и публикуются фоновым релеем; при недоступности RabbitMQ события накапливаются и уходят после восстановления.

### Поиск

Полнотекстовый и семантический поиск работает через SereneDB (BM25 + русский стеммер + векторные эмбеддинги `multilingual-e5-small`). Индекс синхронизируется с PostgreSQL через таблицу `search_changes` и триггеры; при недоступности SereneDB поиск автоматически переходит на PostgreSQL. Города магазинов доступны через `GET /api/v1/catalog/cities`.

### Ассистент (RAG)

`POST /api/v1/catalog/assistant/ask` отвечает на вопросы покупателей и продавцов по базе знаний (`faq_chunks` в SereneDB, исходные тексты в `internal/assistant/faq.json`). Гибридный поиск (BM25 + вектор) находит релевантные фрагменты, затем `ai_generate` (через SereneDB и Ollama) формирует ответ. Если локальная модель недоступна, возвращается найденный текст. Фрагмент считается подходящим, если его векторное расстояние меньше `ASSISTANT_MAX_DISTANCE` (0.17) или если оно меньше более мягкого предела 0.25 и в фрагменте есть слова из вопроса. Остальные вопросы не по теме получают отказ без вызова модели, а промпт защищён от инъекций. Ответ содержит `mode` (`generated`/`fallback`/`declined`) и `sources` с расстояниями. Секрет `llm` для `ai_generate` создаёт `scripts/setup.sh`, поэтому после пересоздания томов SereneDB скрипт нужно запустить снова, иначе ассистент вернёт `fallback`.

### Аналитика на SereneDB (OLAP)

Помимо существующих Postgres-эндпоинтов (`/analytics/seller`, `/analytics/popular`, `/analytics/statuses`, `/analytics/dynamics`), добавлены отчёты через `CREATE SERVER` (postgres_fdw) и OLAP-возможности SereneDB. Они доступны, если у order-service задан `SERENEDB_URL`:

- `GET /api/v1/analytics/seller/trend?days=30` — динамика с накопительной суммой и 7-дневным скользящим средним (оконные функции);
- `GET /api/v1/analytics/seller/status-days?days=30` — заказы по дням и статусам (`PIVOT`);
- `GET /api/v1/analytics/admin/sales-by-city?days=30` — выручка по городам и категориям с подытогами (`GROUP BY ROLLUP`, только для администратора).

### Роль для AI-агентов

Read-only роль `agent_catalog` в SereneDB для доступа к поисковому индексу без персональных данных (без `views_count`, без DML). Роль создаёт `scripts/setup.sh`; вручную её можно задать так:

```bash
docker compose exec -T postgres env PGPASSWORD="change_me" psql -h serenedb -p 7890 -U postgres \
  -v agent_password='<пароль>' -f - < scripts/serenedb_agent_role.sql
```

## Возможности

- **Покупатель:** каталог и поиск по названию, описанию, тегам и категориям, фильтры и сортировка; корзина; избранное; адреса доставки; оформление и оплата заказа картой; история заказов с временной шкалой статусов; отмена заказа; отзывы на доставленные товары; вопрос ассистенту.
- **Продавец:** управление товарами и фотографиями; список заказов магазина; смена статусов по цепочке `confirmed → preparing → packing → delivery → delivered`; отмена заказа; ответы на отзывы; аналитика (выручка, популярные товары, динамика продаж, тренд).
- **Администратор:** категории; подтверждение магазинов продавцов; управление пользователями; общая статистика; отчёт по городам и категориям.
- **Фильтр по городу:** покупатель может выбрать город магазина в каталоге (`GET /api/v1/catalog/cities` возвращает города верифицированных магазинов с количеством товаров). Город указывается продавцом при регистрации и меняется в настройках магазина (`PUT /api/v1/admin/shop`).

Статусы заказа: `pending`, `paid`, `confirmed`, `preparing`, `packing`, `delivery`, `delivered`, `cancelled`. Покупатель может отменить заказ в `pending` и `paid`, продавец — до начала сборки. При отмене оплаченного заказа платёж возвращается (`refunded`), а товар возвращается на склад. Комиссия платформы по умолчанию 10 % (`PLATFORM_COMMISSION`).

## Запуск

### Первый запуск

1. `cp .env.example .env` и заполните значения. `JWT_SECRET` и `INTERNAL_API_TOKEN` должны быть разными (например, `openssl rand -hex 32`).
2. `docker compose up -d --build` поднимает инфраструктуру. Контейнер `migrate` применяет goose-миграции PostgreSQL и завершается; результат смотрите командой `docker compose logs migrate`.
3. `bash scripts/setup.sh`. Скрипт скачивает модель `qwen2.5:3b`, создаёт в PostgreSQL роль `analytics_reader`, а в SereneDB: схему поискового индекса (`products_search` с городом, эмбеддингами и HNSW-индексом), внешний сервер `shop`, секрет `llm` и роль `agent_catalog`. Его можно запускать повторно; пароли в нём только для локальной разработки.
4. Запустите сервисы (раздел «Backend»). При старте catalog-service создаёт таблицы ассистента и загружает базу знаний.
5. Запустите фронтенд (раздел «Frontend»).

Если индексатор пишет в лог `does not have a column with name "city"`, значит, `products_search` создана старой схемой. Удалите таблицу в SereneDB, снова выполните `bash scripts/setup.sh` и сбросьте кэш поиска: `docker compose exec valkey valkey-cli FLUSHALL`.

### Backend

В каждом сервисе и в gateway (с `ENV_FILE=../../.env`):

```bash
cd backend/auth-service && ENV_FILE=../../.env go run ./cmd
cd backend/catalog-service && ENV_FILE=../../.env go run ./cmd
cd backend/order-service && ENV_FILE=../../.env go run ./cmd
cd backend/payment-service && ENV_FILE=../../.env go run ./cmd
cd backend/api-gateway && ENV_FILE=../../.env go run .
```

### Frontend

```bash
cd frontend
npm install
npm run dev
```

Адрес API по умолчанию `http://localhost:8080/api/v1`, его можно изменить через `VITE_API_URL`.

## Переменные окружения

Значения по умолчанию указаны в скобках.

- `PORT`, `DB_HOST` (`127.0.0.1`), `DB_PORT` (`5432`), `DB_USER`, `DB_PASSWORD`, `DB_NAME` (`flower_marketplace`), `DB_SSLMODE`
- `JWT_SECRET`, `INTERNAL_API_TOKEN`
- `RABBITMQ_URL` (`amqp://guest:guest@localhost:5672/`)
- `VALKEY_HOST` (`localhost`), `VALKEY_PORT` (`6379`)
- `SERENEDB_URL` — строка подключения к SereneDB (catalog-service, order-service). Пусто: поиск идёт через PostgreSQL, ассистент отключён, а отчёты аналитики на SereneDB возвращают 404
- `EMBEDDER_URL` — адрес сервиса эмбеддингов (пусто = без векторного поиска)
- `SEARCH_VECTOR_MAX_DISTANCE` — порог косинусного расстояния для товаров (`0.19`)
- `ASSISTANT_MAX_DISTANCE` — строгий порог расстояния для ассистента (`0.17`); фрагменты со словами из вопроса принимаются до фиксированного предела 0.25 (`lexicalMaxDistance` в `store.go`)
- `ASSISTANT_LLM_SECRET` — имя секрета SereneDB для `ai_generate` (`llm`)
- `TRUSTED_GATEWAY`, `TRUSTED_PROXIES` — доверенные адреса для `X-Forwarded-For` (CIDR или адреса через запятую; слово `cloudflare` добавляет диапазоны Cloudflare, если сайт стоит за его прокси)
- `S3_ENDPOINT`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`, `S3_BUCKET`, `S3_USE_SSL`, `STORAGE_DRIVER` — хранилище файлов
- gateway: `GATEWAY_PORT`, `UPSTREAM_AUTH_URL`, `UPSTREAM_CATALOG_URL`, `UPSTREAM_ORDER_URL`, `UPSTREAM_PAYMENT_URL`, `CORS_ALLOWED_ORIGINS` (`http://localhost:5173,http://localhost:3000`)

## Документация API

Swagger каждого сервиса: `http://localhost:<порт сервиса>/swagger/index.html`

## Тестирование

Коллекция Postman `Flower-Marketplace-E2E.postman_collection.json` и окружение `Flower Marketplace (local).postman_environment.json` проверяют работу через gateway. Запросы разбиты на папки:

- авторизация и подготовка данных;
- полный путь заказа от создания до доставки;
- отмена и возврат (покупателем и продавцом);
- безопасность, разграничение ролей и CORS;
- ограничение размера тела запроса (413);
- город магазина и поиск (папки 9–10);
- регистрация продавца с городом;
- аналитика продавца и администратора (тренд, статусы по дням, отчёт по городам, папка 11).

В окружении перед запуском заполните `sellerEmail`, `sellerPassword`, `adminEmail` и `adminPassword` (продавец должен иметь подтверждённый магазин). Папки запускаются по порядку 0–11 в Collection Runner.

**Известное ограничение.** Тест 11.05 (тренд за текущий день) может падать ночью, с 00:00 до 03:00 по Москве: приложение пишет `created_at` в местном времени, а SQL-отчёты считают «сегодня» по UTC.

Тестовые карты платёжного sandbox:

- `4242 4242 4242 4242` — успешная оплата;
- `4000 0000 0000 0002` — отказ банка;
- `4000 0000 0000 9995` — недостаточно средств.
