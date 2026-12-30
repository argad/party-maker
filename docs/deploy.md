# Релиз на VDS с Ubuntu (Apache)

Инструкция для сценария «сервер в интернете, игроки заходят с телефонов через
WiFi или мобильную связь». Проверено на Ubuntu 22.04 и 24.04.

Схема: Apache терминирует HTTPS и проксирует на `partymaker`, который слушает
только локальный адрес. Никакой базы, никаких очередей — один процесс и папка
с распакованными паками.

## Что понадобится

- VDS с Ubuntu, 1 ГБ памяти хватает с запасом; узкое место — диск, см. «Сколько
	ресурсов»
- Домен, `A`-запись которого указывает на адрес VDS. **Без домена не обойтись:**
	телефоны ходят по HTTPS, а сертификат на голый IP не выпустить
- Порты 80 и 443 открыты наружу

## 1. Собрать релиз у себя

Фронт собирается первым — Go вшивает готовый `dist`. Затем кросс-компиляция под
Linux: cgo не используется, тулчейн не нужен, на выходе статический бинарник,
которому на сервере не нужно вообще ничего.

Windows, PowerShell:

```powershell
cd web; npm ci; npm run build; cd ..
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o partymaker ./cmd/partymaker; Remove-Item Env:GOOS, Env:GOARCH
```

Linux или macOS:

```bash
cd web && npm ci && npm run build && cd ..
GOOS=linux GOARCH=amd64 go build -o partymaker ./cmd/partymaker
```

Проверить, что собралось то, что нужно:

```bash
file partymaker
```

Должно быть `ELF 64-bit LSB executable, x86-64, statically linked`.

## 2. Подготовить сервер

Отдельный пользователь без домашней папки и без входа в систему:

```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin partymaker
```

```bash
sudo mkdir -p /var/lib/partymaker && sudo chown partymaker:partymaker /var/lib/partymaker
```

## 3. Залить бинарник

Со своей машины:

```bash
scp partymaker root@ВАШ_АДРЕС:/tmp/partymaker
```

На сервере:

```bash
sudo install -m 0755 -o root -g root /tmp/partymaker /usr/local/bin/partymaker
```

## 4. Служба systemd

`/etc/systemd/system/partymaker.service`:

```ini
[Unit]
Description=party maker
After=network-online.target
Wants=network-online.target

[Service]
User=partymaker
Group=partymaker
ExecStart=/usr/local/bin/partymaker \
  -addr 127.0.0.1:8080 \
  -data /var/lib/partymaker \
  -base-url https://party.example.com \
  -trust-proxy \
  -max-pack 300 \
  -max-rooms 50
Restart=on-failure
RestartSec=2

# Комнат может быть много, а в каждой десяток сокетов.
LimitNOFILE=65535

NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
ReadWritePaths=/var/lib/partymaker

[Install]
WantedBy=multi-user.target
```

Что здесь важно:

- **`-addr 127.0.0.1:8080`** — наружу порт не смотрит вовсе, снаружи доступен
	только Apache
- **`-base-url`** — ваш настоящий адрес. Без него в QR-коде окажется то, что
	пришло в заголовке `Host`, и телефоны могут не найти комнату
- **`-trust-proxy`** — за прокси все запросы приходят с `127.0.0.1`, и без
	этого флага ограничение частоты сложило бы весь мир в одну корзину.
	Включать **только** за своим прокси: заголовок подделывается
- **`-max-pack`** и **`-max-rooms`** — защита диска, см. «Сколько ресурсов»

Запустить:

```bash
sudo systemctl daemon-reload && sudo systemctl enable --now partymaker
```

### Проверка ответов моделью

По умолчанию инференс отключён. Без ведущего сервер обращается к модели,
если сверка с паком не дала совпадения. Параметры командной строки
`-ai-provider` и `-ai-model` имеют приоритет над `PM_AI_PROVIDER` и `PM_AI_MODEL`.

- Для локальной Ollama достаточно `-ai-model qwen3:8b`. Провайдер по умолчанию
  — `ollama`. Модель должна быть установлена в Ollama на `127.0.0.1:11434`.
- Для OpenRouter укажите `-ai-provider openrouter -ai-model openai/gpt-4o-mini`
  и задайте `OPENROUTER_API_KEY` в окружении сервера. Нужна модель с поддержкой
  структурированных ответов JSON Schema. Без ключа или модели сервер не запустится.
  OpenRouter и поставщик модели получают текст вопроса, типы медиа, эталоны
  и ответ игрока. Сами медиафайлы не отправляются. Запросы могут быть платными.

Для systemd можно добавить в секцию `[Service]` строку
`EnvironmentFile=/etc/partymaker.env`. В этом файле задайте переменные по одной
на строку в формате `ИМЯ=значение`. Файл с ключом оставьте доступным только
root (права `0600`). После изменения юнита выполните `systemctl daemon-reload`
и перезапустите службу между партиями.

## 5. Apache

```bash
sudo apt update && sudo apt install -y apache2
```

Модули. `proxy_wstunnel` обязателен: без него игровой сокет не проксируется.
`headers` нужен, чтобы сообщить серверу схему запроса.

```bash
sudo a2enmod proxy proxy_http proxy_wstunnel headers
```

Конфигурация `/etc/apache2/sites-available/partymaker.conf`:

```apache
<VirtualHost *:80>
	ServerName party.example.com

	# Открытым прокси быть не собираемся.
	ProxyRequests Off

	# Обязательно. Без этого Apache подставит бэкенду свой Host, а библиотека
	# сокета сверяет Origin именно с Host — и рукопожатие получит 403
	# с текстом: Origin ... is not authorized for Host 127.0.0.1:8080
	ProxyPreserveHost On

	# Apache сам ставит X-Forwarded-For, но не ставит схему. Она нужна серверу,
	# чтобы пометить cookie владельца как Secure и собрать верную ссылку в QR.
	# Через expr значение останется правильным и в HTTPS-копии от certbot.
	RequestHeader set X-Forwarded-Proto expr=%{REQUEST_SCHEME}

	# Игровой сокет — отдельным правилом и раньше общего: порядок здесь значим.
	ProxyPass        /ws ws://127.0.0.1:8080/ws
	ProxyPassReverse /ws ws://127.0.0.1:8080/ws

	ProxyPass        / http://127.0.0.1:8080/
	ProxyPassReverse / http://127.0.0.1:8080/

	ErrorLog  ${APACHE_LOG_DIR}/partymaker-error.log
	CustomLog ${APACHE_LOG_DIR}/partymaker-access.log combined
</VirtualHost>
```

Включить свой сайт и выключить заглушку Apache:

```bash
sudo a2ensite partymaker && sudo a2dissite 000-default
```

```bash
sudo apache2ctl configtest && sudo systemctl reload apache2
```

## 6. HTTPS

```bash
sudo apt install -y certbot python3-certbot-apache
```

```bash
sudo certbot --apache -d party.example.com
```

Certbot выпустит сертификат, создаст рядом виртуальный хост на 443, скопировав
в него правила проксирования, и предложит включить переадресацию с HTTP.
Соглашайтесь: телефоны должны приходить только по HTTPS, иначе браузер
заблокирует сокет как смешанный контент. Продление certbot берёт на себя.

Убедитесь, что в HTTPS-хосте на месте и `ProxyPreserveHost On`, и правило
для `/ws`: certbot копирует директивы, но проверить дешевле, чем ловить
потом 403 на рукопожатии.

```bash
sudo grep -E "ProxyPreserveHost|/ws|X-Forwarded-Proto" /etc/apache2/sites-available/partymaker-le-ssl.conf
```

## 7. Файрвол

```bash
sudo ufw allow OpenSSH && sudo ufw allow 80/tcp && sudo ufw allow 443/tcp && sudo ufw enable
```

Порт 8080 открывать не нужно: он слушает только петлевой адрес.

## 8. Проверка

```bash
curl -sI https://party.example.com/ | head -1
```

Должен ответить `HTTP/2 200`. Дальше — открыть адрес в браузере, создать
комнату, загрузить пак и зайти с телефона по QR.

Логи сервера:

```bash
sudo journalctl -u partymaker -f
```

При старте в логе видно параметры запуска: адрес, папку данных, лимиты
и признак доверия прокси. Если что-то настроено не так, это видно сразу.

При каждом вызове Ollama или OpenRouter сервер пишет в журнал полный JSON запроса
(`input`, уровень INFO) и тело ответа (`output`, INFO или WARN при ошибке).
Связать записи можно по `room` и `inference_id` в пределах одного запуска.
В них видны модель, параметры генерации, текст инструкций, вопросы,
эталоны и ответы игроков. Ограничьте доступ к журналу. Ответы длиннее
64 КиБ обрезаются с отметкой `output_truncated=true`. В итоговой записи
есть длительность `duration_ms`, HTTP-статус при наличии ответа и результат
(`verdict`, `credit`) либо ошибка `err`.

Логи прокси:

```bash
sudo tail -f /var/log/apache2/partymaker-error.log
```

## Если что-то не работает

**Интерфейс бесконечно пишет «Подключаемся…».** Это сокет. Проверьте, что
включён `proxy_wstunnel` и что правило `/ws` стоит **выше** общего
`ProxyPass /`: выигрывает то, которое идёт первым.

**403 на рукопожатии, в логе `Origin ... is not authorized for Host`.**
Потерялся `ProxyPreserveHost On` — скорее всего в HTTPS-хосте, созданном
certbot.

**Комната создаётся, но телефон по QR попадает не туда.** Не задан или задан
неверно `-base-url`.

**Пак не загружается на большом файле.** Сначала проверьте, что размер
укладывается в `-max-pack`: сервер отвечает понятным текстом и кодом 413.
Если дело не в этом — смотрите `LimitRequestBody` (по умолчанию не ограничен)
и `RequestReadTimeout` из `/etc/apache2/conf-enabled/reqtimeout.conf`.
Стандартное `body=20,MinRate=500` продлевает время по мере поступления данных
и обычно не мешает, но на очень медленном канале это первый подозреваемый.

**Сокет рвётся после нескольких минут тишины.** `ProxyTimeout` по умолчанию
300 секунд. Клиент пингует каждые 15, поэтому тишины такой длины не бывает —
но если правили таймауты, помните об этом.

## Обновление

Рестарт убивает все идущие партии — состояние живёт в памяти процесса.
Обновляйте, когда никто не играет.

```bash
scp partymaker root@ВАШ_АДРЕС:/tmp/partymaker
```

```bash
sudo systemctl stop partymaker && sudo install -m 0755 /tmp/partymaker /usr/local/bin/partymaker && sudo systemctl start partymaker
```

Apache трогать не нужно — он проксирует, а не раздаёт файлы. Папки от
прерванных партий подметает сам сервер при следующем запуске.

## Сколько ресурсов

**Память.** Бинарник около 10 МБ, состояние комнаты — единицы килобайт.
Гигабайта хватает с большим запасом.

**Диск — вот это узкое место.** Каждая комната распаковывает свой пак и держит
его на диске всю партию. Считать так:

```
диск ≈ max-rooms × средний размер пака
```

Плюс во время импорта пик примерно вдвое больше размера пака: рядом лежат
исходный `.siq` и уже распакованное медиа.

Отсюда `-max-rooms 50` в примере: при паке в 300 МБ это худшие 15 ГБ, что
влезает в типичный VDS. Если диск 20 ГБ, а паки у вас по 100 МБ — можно
поднять до сотни. Ставить `-max-rooms 200` при `-max-pack 300` без 60 ГБ
свободного места нельзя.

Смотреть занятое:

```bash
df -h /var/lib/partymaker
```

**Канал.** Медиа скачивает только экран, телефонам оно не отдаётся вовсе.
Зато экран тянет каждый файл в момент открытия вопроса, без предзагрузки:
на слабом канале первое видео подвиснет на секунду-другую.

Загрузка пака идёт с аплинка того, кто создаёт комнату: 88 МБ при 10 Мбит —
больше минуты. Прогресс на экране показывается, но докачки при обрыве нет.

## О чём помнить

**Комната живёт, пока жива вкладка экрана.** Ноутбук у телевизора заснул
дольше чем на минуту — партия закрыта. Так же закрывается и комната, которую
создали, но экраном так и не открыли.

**Рестарт сервера убивает все партии.** Персистентности нет и не планируется:
`Restart=on-failure` поднимет упавший процесс, но игры не вернёт.

**Честность кнопки на смешанных сетях.** Побеждает тот, чей `buzz` первым
дошёл до сервера. Пока все играют с одного домашнего WiFi, разница в задержке
мала и всё честно. Если часть гостей сидит на мобильном интернете, у них
систематически хуже на десятки миллисекунд — больше, чем разница в реакции
людей. Место под калибровку заложено (поле `clientTs` в протоколе, флаг
`calibration` в настройках комнаты), но она не реализована — см.
[tech.md](tech.md).
