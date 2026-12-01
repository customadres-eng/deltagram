# RespeGram

RespeGram — маркет для RespeGram: юзернеймы, анонимные номера +888 и
коллекционные подарки. Вход и витрина всегда привязаны к одному серверу
RespeGram; выбор приватки в интерфейсе убран. Пользователи входят по своему
номеру (обычному или анонимному +888) и покупают активы прямо на аккаунт.

Этот каталог — полноценный перенос
[Fragment-for-gramsrv](https://github.com/neptun42/Fragment-for-gramsrv) в
репозиторий gramsrv с ребрендингом под RespeGram.

## Что внутри

```
cmd/respegram/
  main.go                 сборка зависимостей, HTTP-сервер
  bootstrap.go            servers.json + автопривязка RespeGram
  static.go               встроенный собранный фронт (SPA fallback)
  web/                    React 19 + TypeScript + Vite + Tailwind
  internal/
    domain/               сущности, деньги в сотих GRAM, доменные ошибки
    network/              интерфейс приватки и реестр адаптеров
      gramsrv/            Admin API RespeGram / telesrv
      webhook/            подписанные webhook-запросы для других движков
    service/              вход, маркет, аукционы, кошелёк, сервера
    store/postgres/       pgx, транзакции, миграции
    httpapi/              JSON API и авторизация по Bearer-токену
    secret/               AES-GCM для токенов приваток, хэши сессий
  CONNECT.md              как подключить приватку и контракт webhook
```

Фронт собирается в `cmd/respegram/web/dist` и вшивается в Go-бинарник через
`go:embed`. Dockerfile собирает фронт отдельным шагом, поэтому в образе
получается один самодостаточный бинарник.

## Быстрый старт

```bash
cd cmd/respegram/web
npm ci && npm run build
cd ../../..

export RESPEGRAM_SECRET_KEY="$(openssl rand -hex 32)"
export RESPEGRAM_DATABASE_URL="postgres://telesrv:password@127.0.0.1:5432/telesrv?sslmode=disable"
export RESPEGRAM_DEFAULT_SERVER_TOKEN="$TELESRV_ADMIN_API_TOKEN"
go run ./cmd/respegram
```

Откройте `http://127.0.0.1:2700`. Если RespeGram Admin API доступен на
`http://127.0.0.1:2599`, приватка привяжется автоматически при первом запуске
(с повторами, пока Admin API не поднимется). Операторский ключ `dlo_...`
выведется в лог один раз.

### Docker Compose

В `deploy/docker/.env` добавьте:

```env
RESPEGRAM_SECRET_KEY=<случайная строка от 16 символов>
RESPEGRAM_PORT=7000
RESPEGRAM_DEFAULT_SERVER_API_URL=http://127.0.0.1:2599
RESPEGRAM_DEFAULT_SERVER_STARS_PER_GRAM=0
```

`TELESRV_ADMIN_API_TOKEN` уже используется сервером RespeGram, его же RespeGram
берёт для автопривязки. В host-режиме сервис `respegram` ходит в Admin API по
адресу из `RESPEGRAM_DEFAULT_SERVER_API_URL` (по умолчанию loopback). В bridge-
режиме `compose.bridge-network.yaml` переопределяет его на `http://server:2599`,
а базу — на `postgres:5432`; наружу публикуется только порт `RESPEGRAM_PORT`.

## Переменные окружения

| переменная | по умолчанию | смысл |
| --- | --- | --- |
| `RESPEGRAM_ADDR` | `127.0.0.1:2700` | адрес HTTP-сервера |
| `RESPEGRAM_DATABASE_URL` | `RESPEGRAM_POSTGRES_DSN`, затем `TELESRV_POSTGRES_DSN` | PostgreSQL DSN |
| `RESPEGRAM_SECRET_KEY` | — | ключ AES-GCM, минимум 16 символов |
| `RESPEGRAM_ADMIN_TOKEN` | пусто | Bearer для `/api/admin/*` |
| `RESPEGRAM_AUTO_APPROVE` | `true` | сразу включать новые приватки |
| `RESPEGRAM_WELCOME_BONUS` | `0` | бонус новым юзерам в GRAM |
| `RESPEGRAM_CORS_ORIGIN` | пусто | Origin для отдельного фронта |
| `RESPEGRAM_STATIC_DIR` | встроенный фронт | отдать фронт с диска |
| `RESPEGRAM_SERVERS_FILE` | пусто | `servers.json` для привязки |
| `RESPEGRAM_DEFAULT_SERVER_SLUG` | `respegram` | slug автосервера |
| `RESPEGRAM_PRIMARY_SERVER_SLUG` | `respegram` | единственный сервер маркета |
| `RESPEGRAM_DEFAULT_SERVER_NAME` | `RespeGram` | имя на витрине |
| `RESPEGRAM_DEFAULT_SERVER_API_URL` | `http://127.0.0.1:2599` | Admin API |
| `RESPEGRAM_DEFAULT_SERVER_TOKEN` | `TELESRV_ADMIN_API_TOKEN` | токен Admin API |
| `RESPEGRAM_DEFAULT_SERVER_STARS_PER_GRAM` | `0` | курс пополнения звёздами |
| `RESPEGRAM_DEFAULT_SERVER_CONTACT` | пусто | контакт оператора |

## Как это работает

1. **Вход.** Юзер выбирает приватку и вводит номер. RespeGram ищет аккаунт
   через Admin API (`resolve-by-phone`), генерирует 5-значный код и отправляет
   его личным сообщением через `broadcasts/create`. Код живёт 5 минут, максимум
   5 попыток, не больше 3 кодов за 10 минут. После проверки создаётся сессия,
   в localStorage кладётся Bearer-токен `dm_...`; в базе хранится только его
   SHA-256.
2. **Витрина.** Лоты выставляет оператор приватки через `/api/operator/lots`
   или `servers.json`. Виды: `username`, `number`, `gift`. Цена фиксированная
   или аукцион на 1 час — 30 дней. Пользователь также может выставить свой
   канал или коллекционный юзернейм по фиксированной цене либо на аукцион:
   инвентарь берётся из Admin API RespeGram, поэтому продать чужой актив нельзя.
3. **Покупка.** Покупка идёт в транзакции с `SELECT ... FOR UPDATE` по лоту и
   пользователю. Баланс хранится в `int64` сотих GRAM, `CHECK (balance >= 0)`
   не даёт уйти в минус. Купленный актив попадает в инвентарь RespeGram.
4. **Аукцион.** Минимальный шаг — 5% от текущей цены (не меньше 1 GRAM).
   Ставка сразу списывается; если её перебили, деньги возвращаются прошлому
   лидеру. Ставка в последние 5 минут продлевает аукцион ещё на 5 минут.
   Фоновый settler каждые 10 секунд закрывает истёкшие аукционы и отдаёт лот
   победителю. Если продавец — пользователь, канал удаляется через
   `POST /v1/channels/delete`, а освободившийся юзернейм минтится победителю
   как коллекционный; коллекционный юзернейм просто передаётся через
   `collectible-usernames/transfer`. Выручка зачисляется продавцу.
5. **Пополнение.** Юзер указывает количество GRAM, RespeGram считает звёзды
   по курсу `stars_per_gram` и списывает их через `debit-stars`. Если курс `0`,
   пополнение выключено.
6. **Вывод.** Актив лежит в инвентаре, пока юзер не нажмёт «Вывести». Тогда
   RespeGram вызывает `mint`/`transfer` для юзернейма или номера, `gifts/give`
   для подарка либо `grant-stars`. Баланс GRAM тоже можно вывести в звёзды:
   1 GRAM = `stars_per_gram` звёзд (по умолчанию 100), GRAM списывается с
   баланса маркета, звёзды приходят на аккаунт RespeGram. У каждой операции
   стабильный `idempotency_key`, поэтому повтор не выдаст актив дважды.
7. **Продажа обратно.** Предмет возвращается на витрину по цене покупки, а
   стоимость зачисляется на баланс.
8. **Модерация.** Владелец RespeGram может выключить приватку через
   `/api/admin/servers/{id}/status` (`Bearer $RESPEGRAM_ADMIN_TOKEN`).

## Изоляция данных

Все таблицы маркета имеют префикс `respegram_market_`:
`servers`, `users`, `login_codes`, `sessions`, `history`, `lots`, `items`,
`bids`, `watchlist`. Таблица миграций — `respegram_market_schema_migrations`.
Старая реализация RespeGram сохранена в `cmd/respegram-legacy` и использует
свои `respegram_*` таблицы, поэтому они не конфликтуют.

Токены приваток шифруются AES-GCM ключом `RESPEGRAM_SECRET_KEY`. Ключи
операторов и сессии хранятся только как SHA-256-хэши.

## Сервер маркета

Публичная форма подключения приватки убрана. RespeGram всегда использует
сервер из `RESPEGRAM_PRIMARY_SERVER_SLUG` (по умолчанию `respegram`), а
`/api/servers` отдаёт только его.

Технический контракт Admin API и webhook-подпись для других интеграций
остались в [CONNECT.md](CONNECT.md), но на работу публичного интерфейса они
не влияют.
