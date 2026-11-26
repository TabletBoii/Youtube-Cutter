<p align="center">
  <img src="docs/icon.png" width="96" height="96" alt="Значок программы «Нарезка звуков»">
</p>

<h1 align="center">Нарезка звуков — вырезать звук из видео YouTube в mp3</h1>

<p align="center">
  <b>YT Sound Cutter</b> — бесплатная программа для Windows, Linux, macOS и Android.<br>
  Вставьте ссылку на YouTube, отметьте отрезок и скачайте звук в <b>mp3, ogg, wav или m4a</b>.<br>
  Без регистрации, рекламы и онлайн-конвертеров: всё работает на вашем компьютере.
</p>

<p align="center">
  <a href="https://github.com/TabletBoii/yt-sound-cutter/releases/latest"><img alt="Последняя версия" src="https://img.shields.io/github/v/release/TabletBoii/yt-sound-cutter?label=%D0%B2%D0%B5%D1%80%D1%81%D0%B8%D1%8F"></a>
  <a href="https://github.com/TabletBoii/yt-sound-cutter/releases"><img alt="Скачивания" src="https://img.shields.io/github/downloads/TabletBoii/yt-sound-cutter/total?label=%D1%81%D0%BA%D0%B0%D1%87%D0%B8%D0%B2%D0%B0%D0%BD%D0%B8%D0%B9"></a>
  <a href="https://github.com/TabletBoii/yt-sound-cutter/actions/workflows/build.yml"><img alt="Сборка" src="https://github.com/TabletBoii/yt-sound-cutter/actions/workflows/build.yml/badge.svg"></a>
</p>

<p align="center">
  <a href="https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Setup.exe"><b>Скачать для Windows</b></a> ·
  <a href="#скачать">Linux, macOS, Android</a> ·
  <a href="https://tabletboii.github.io/yt-sound-cutter/">Сайт</a> ·
  <a href="#english">English</a>
</p>

<p align="center">
  <img src="docs/screenshot.jpg" width="720" alt="Окно программы «Нарезка звуков»: ссылка на видео YouTube, таймлайн с выделенным отрезком, выбор формата mp3, ogg, wav, m4a и пульт с вырезанными звуками">
</p>

Нужен звук из ролика — мемная фраза, реакция, короткий фрагмент для монтажа, рингтон или звуковая кнопка для стрима?
Скачивать всё видео и резать его в аудиоредакторе не нужно. Нарезка звуков открывает ролик во встроенном плеере, вы отмечаете начало и конец, а программа сама скачивает нужный кусок аудиодорожки и вырезает его с точностью до сэмпла.
Готовые звуки складываются на «пульт» — сетку кнопок, которые можно сразу прослушать клавишами 1–9.

Внутри работают [yt-dlp](https://github.com/yt-dlp/yt-dlp) и [ffmpeg](https://ffmpeg.org). Программа скачивает и обновляет их сама: Python, командная строка и настройка не нужны.

## Скачать

Ссылки ведут на последнюю версию со страницы [Releases](https://github.com/TabletBoii/yt-sound-cutter/releases/latest).

| Система | Установщик (рекомендуется) | Portable, без установки |
|---|---|---|
| **Windows 10 и 11** | [YT-Sound-Cutter-Setup.exe](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Setup.exe) | [x64](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Windows-x64-Portable.zip) · [ARM64](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Windows-ARM64-Portable.zip) |
| **Ubuntu, Debian, Linux Mint** | [.deb x64](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Linux-x64.deb) · [.deb ARM64](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Linux-ARM64.deb) | [x64](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Linux-x64-Portable.tar.gz) · [ARM64](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Linux-ARM64-Portable.tar.gz) |
| **Fedora, openSUSE** | [.rpm x64](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Linux-x64.rpm) · [.rpm ARM64](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Linux-ARM64.rpm) | те же portable-архивы |
| **macOS 12+** (Intel и Apple Silicon) | [YT-Sound-Cutter-macOS.dmg](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-macOS.dmg) | [.zip](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-macOS.zip) |
| **Android 10+** | [YT-Sound-Cutter.apk](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter.apk) (~60 МБ) | — |
| **iPhone** | — | с компьютера по QR-коду, см. [«Телефон»](#телефон) |

- **Установщик Windows** ставит программу только для вас, без прав администратора, в `%LOCALAPPDATA%\Programs\YT Sound Cutter`.
  Добавляет её в меню «Пуск» и на рабочий стол, а удалить её можно обычным способом: «Параметры» → «Приложения».
  Один установщик подходит и для обычных компьютеров (x64), и для ноутбуков на ARM (Snapdragon, Surface).
- **Пакеты .deb и .rpm** ставят программу в `/usr/bin` и добавляют её в меню приложений. Откройте файл двойным кликом или выполните `sudo apt install ./YT-Sound-Cutter-Linux-x64.deb`.
- **Portable-версия** ничего не устанавливает. Распакуйте архив и запустите `YT-Sound-Cutter.exe` (на Linux — `./yt-sound-cutter`).
  Всё, что нужно программе, хранится в папке `data` рядом с ней, поэтому папку можно носить на флешке. Удалить — значит удалить папку.

При первом запуске программа скачивает компоненты, примерно 130 МБ, и показывает прогресс прямо на странице. Дальше всё работает сразу.

## Возможности

- **Любые ссылки YouTube:** `youtube.com/watch`, `youtu.be`, Shorts, `/live/`, `/embed/`, YouTube Music. Метка `?t=1m23s` сразу подставляется как начало отрезка.
- **Точный выбор отрезка:** маркеры на таймлайне, ввод времени (`1:23.5`, `83.5`, `1m23s`), кнопки ±0,1 с, «взять время из плеера» (клавиши <kbd>I</kbd> и <kbd>O</kbd>), приближение таймлайна к отрезку.
- **Форматы:** **mp3** (открывается везде), **ogg/Opus** (как голосовые в Telegram), **wav** (без сжатия, для монтажа), **m4a/AAC**.
- **Выравнивание громкости** (EBU R128, −14 LUFS), плавное появление и затухание.
- **Пульт со звуками:** вырезанные фрагменты становятся кнопками, клавиши <kbd>1</kbd>–<kbd>9</kbd> проигрывают их.
- **Быстро даже на длинных видео:** из стрима на несколько часов скачивается только нужный кусок, а несколько звуков из одного ролика — это одно скачивание.
- **С телефона без установки:** кнопка «С телефона» показывает QR-код, и интерфейс открывается на телефоне в той же Wi‑Fi сети.
- **Сама обновляется:** yt-dlp обновляется раз в неделю и после непонятных ошибок, потому что YouTube часто что-то меняет.
- **Ничего лишнего:** программа принимает только ссылки YouTube и выключается сама, когда вы закрываете вкладку.

## Как вырезать звук из видео YouTube

1. Запустите программу. Она откроется в браузере.
2. Вставьте ссылку на видео и нажмите «Открыть».
3. Отметьте начало и конец: перетащите синие маркеры, введите время или поставьте плеер на нужный момент и нажмите <kbd>I</kbd> (начало) и <kbd>O</kbd> (конец). <kbd>P</kbd> — прослушать отрезок.
4. Выберите формат (mp3, ogg, wav или m4a) и нажмите «Вырезать звук».
5. Звук появится на пульте. Ссылка «Скачать» под кнопкой сохраняет файл.

Горячие клавиши работают в любой раскладке. Если автор запретил встраивание видео, плеер не покажется, но вырезать звук всё равно можно по времени, введённому вручную.

## Частые вопросы

**Это бесплатно? Нужна регистрация?**
Да, бесплатно. Регистрации, рекламы и ограничений по количеству нет. Звук обрабатывается на вашем компьютере, а не на чужом сервере.

**Чем установщик отличается от portable-версии?**
Установщик добавляет программу в «Пуск» и в список приложений, а данные хранит в папке пользователя.
Portable-версия ничего не устанавливает и держит всё в своей папке. Удобно, если нет прав на установку или вы хотите носить программу на флешке.

**Windows пишет «Система Windows защитила ваш компьютер».**
Нажмите «Подробнее» → «Выполнить в любом случае». Так Windows реагирует на программы без платной цифровой подписи.
Контрольные суммы файлов лежат в `SHA256SUMS.txt` в каждом релизе.

**macOS пишет «Не удалось проверить разработчика».**
Откройте «Системные настройки» → «Конфиденциальность и безопасность» и внизу нажмите «Всё равно открыть».
Если пишет «повреждено», выполните в Терминале `xattr -cr "/Applications/Нарезка звуков.app"`.

**Можно на телефоне? А на iPhone?**
На Android есть отдельное приложение: оно работает без компьютера, и ссылку можно отправить в него из YouTube через «Поделиться».
На iPhone приложения нет: iOS не разрешает запускать yt-dlp и ffmpeg. Зато можно открыть программу с компьютера по QR-коду.

**Перестало скачивать или пишет «подтвердите, что вы не бот».**
Программа сама обновляет yt-dlp раз в неделю. Чтобы обновить сразу, запустите её с ключом `--update`.
Если YouTube просит подтверждение, подключите cookies (переменная `COOKIES_FILE`) или прокси (`YTDLP_PROXY`), см. [«Настройки»](#настройки).

**Видео с возрастным ограничением или только для спонсоров?**
Нужны cookies аккаунта, у которого есть доступ. Прямые трансляции нарезаются после окончания эфира.

**Как удалить программу?**
Если ставили установщиком: «Параметры» → «Приложения» → «Нарезка звуков» (он предложит удалить и скачанные компоненты).
Если пакетом: `sudo apt remove yt-sound-cutter` или `sudo dnf remove yt-sound-cutter`. Portable-версию удаляют вместе с папкой.
Скачанные компоненты и журнал `log.txt` лежат здесь:

| Система | Папка с данными |
|---|---|
| Windows | `%LOCALAPPDATA%\YTSoundCutter` |
| macOS | `~/Library/Application Support/YTSoundCutter` |
| Linux | `~/.local/share/yt-sound-cutter` |
| Portable-версия | папка `data` рядом с программой |

## Что происходит при запуске

1. Программа запускает встроенный сервер на `http://127.0.0.1:8000` и открывает его в браузере.
   Если порт занят, берётся свободный. Повторный запуск просто откроет уже работающую программу.
2. При первом запуске она скачивает компоненты:
   - **yt-dlp** — с GitHub, сверяется с контрольными суммами релиза;
   - **ffmpeg** — стабильная сборка: [BtbN](https://github.com/BtbN/FFmpeg-Builds) для Windows, [martin-riedl.de](https://ffmpeg.martin-riedl.de) для macOS и Linux (из архива на 200 МБ скачивается только `ffmpeg`);
   - **deno** — с GitHub, он нужен yt-dlp для JS-проверок YouTube.

   Если ffmpeg или deno уже установлены в системе, используются они.
3. Закрыли вкладку — через полторы минуты программа выключается сама. Можно и сразу кнопкой «Выключить».
   На Windows программу видно как окно консоли, его можно просто закрыть.

## Телефон

**Через компьютер (Android и iPhone).** Нажмите «С телефона» → «Включить доступ с телефона» и отсканируйте QR-код камерой телефона.
Телефон должен быть в той же Wi‑Fi сети. Нарезка идёт на компьютере, телефон только показывает интерфейс.
Ссылка содержит секретный ключ, без него с других устройств зайти нельзя. Windows при включении спросит разрешение на доступ к сети — его нужно дать.

**Android-приложение.** Работает само по себе, без компьютера. Внутри та же программа и тот же интерфейс.
Python, ffmpeg и QuickJS под ARM даёт библиотека [youtubedl-android](https://github.com/yausername/youtubedl-android).
- Ссылку можно отправить из приложения YouTube: «Поделиться» → «Нарезка звуков».
- Кнопка «Скачать» сохраняет файл в «Загрузки/Нарезка звуков».
- Нужен Android 10+ и 64-битный процессор (почти все телефоны с 2017 года).
- При установке APK Android спрашивает разрешение ставить приложения из этого источника (Telegram, браузера, «Файлов») — его нужно дать.

## Сервер и Docker

```bash
docker compose up -d --build     # http://localhost:8000
# или без Docker:
./yt-sound-cutter --server       # слушает HOST:PORT (по умолчанию 0.0.0.0:8000)
```

В режиме сервера программа не открывает браузер и не выключается сама, кнопок «Выключить» и «С телефона» нет.
Авторизации внутри нет: для публичного доступа поставьте перед сервисом nginx или Caddy с паролем, иначе YouTube быстро заблокирует IP сервера.

## Настройки

```
yt-sound-cutter [--server] [--port 8000] [--host 0.0.0.0] [--data папка] [--no-browser] [--update] [--version]
```

| Переменная | По умолчанию | Описание |
|---|---|---|
| `HOST`, `PORT` | `127.0.0.1`, `8000` | Где слушать. `HOST` учитывается только с `--server` (там по умолчанию `0.0.0.0`) |
| `DATA_DIR` | папка пользователя (см. выше), для `--server` — `data` | Программы, кэш, готовые файлы |
| `FILE_TTL_MINUTES` | 1440 (сутки), для `--server` — 60 | Через сколько удалять готовые файлы и кэш |
| `MAX_CLIP_SECONDS` | `600` | Максимальная длина отрезка |
| `MAX_VIDEO_MINUTES` | `240` | Видео длиннее не обрабатываются |
| `PARTIAL_DOWNLOAD_AFTER_MINUTES` | `20` | Для видео длиннее качать только нужный кусок |
| `WORKERS`, `MAX_QUEUE` | `2`, `20` | Параллельные задачи и длина очереди |
| `COOKIES_FILE` | — | Файл cookies (формат Netscape) для yt-dlp |
| `YTDLP_PROXY` | — | Прокси для yt-dlp и для скачивания компонентов |
| `YTDLP_JS_RUNTIMES` | найденный или скачанный deno | Например `node` или `quickjs:/path/qjs` |
| `YTDLP_CHANNEL` | `stable` | `nightly`, если исправления нужны быстрее |
| `YTDLP_PATH`, `FFMPEG_PATH`, `DENO_PATH` | — | Свои программы вместо скачанных. Свой yt-dlp не обновляется |
| `LOG_LEVEL` | `INFO` | `DEBUG`, `WARN`, `ERROR` |

## API

Всё, что делает интерфейс, доступно по HTTP. Время передаётся числом секунд или строкой (`"1:23.5"`, `"1m23s"`).

| Метод | Путь | Что делает |
|---|---|---|
| `GET` | `/api/info?url=…` | Название, длительность, автор, превью; `start` — метка `?t=` из ссылки |
| `POST` | `/api/clips` | Ставит задачу нарезки, возвращает её `id` (статус 202) |
| `GET` | `/api/clips/{id}` | Статус: `queued` → `downloading` → `processing` → `done` / `error`, `progress` от 0 до 1 |
| `GET` | `/api/clips/{id}/file` | Готовый файл (`?inline=1` — для проигрывания в браузере) |
| `GET` | `/api/config`, `/api/health` | Ограничения сервиса; проверка ffmpeg, deno и версии yt-dlp |
| `GET` | `/api/events`, `/api/setup` | Прогресс подготовки (Server-Sent Events и снимок состояния) |
| `POST` | `/api/setup/retry` | Повторить скачивание компонентов после ошибки |
| `GET`/`POST` | `/api/lan`, `/api/lan/qr.png` | Доступ с телефона. Только с этого компьютера |
| `POST` | `/api/shutdown` | Выключить программу. Только с этого компьютера |

```bash
JOB=$(curl -s -X POST localhost:8000/api/clips -H 'Content-Type: application/json' \
  -d '{"url":"https://youtu.be/VIDEO_ID","start":"0:42.5","end":"0:45","format":"ogg","normalize":true}' | jq -r .id)
until s=$(curl -s localhost:8000/api/clips/$JOB | jq -r .status); [ "$s" = done ] || [ "$s" = error ]; do sleep 1; done
curl -OJ localhost:8000/api/clips/$JOB/file   # сохранит под названием видео
```

## Сборка из исходников

Ставить ничего не нужно. Скрипты сами скачают в `.tools/` портативный Go, Inno Setup для установщика Windows, а для APK ещё JDK 17, Android SDK и Gradle. В систему ничего не устанавливается.

```powershell
# Windows
.\build.ps1                 # Windows, macOS, Linux → dist\
.\build.ps1 -Only windows   # установщик и portable-версии Windows
.\build.ps1 -Only android   # APK (первый раз скачает ~1 ГБ инструментов)
.\build.ps1 -All            # всё сразу
.\build.ps1 -Test           # тесты
.\build.ps1 -Run            # собрать и запустить на этом компьютере
```

```sh
# macOS / Linux (установщик Windows здесь не собирается: нужен Inno Setup)
./build.sh                  # всё → dist/
./build.sh -only linux      # .deb, .rpm и portable-версии Linux
./build.sh test
```

Или одной командой, если Go уже стоит: `go install github.com/TabletBoii/yt-sound-cutter/cmd/yt-sound-cutter@latest`.

Версия программы задаётся в файле `VERSION`.
[GitHub Actions](.github/workflows/build.yml) прогоняет тесты и собирает все файлы. При пуше тега `v1.2.3` (он должен совпадать с `VERSION`) файлы выкладываются в [Releases](https://github.com/TabletBoii/yt-sound-cutter/releases).
Сайт проекта лежит в [docs/](docs/) и публикуется через GitHub Pages.

**Ключ подписи APK.** Без него каждая сборка на GitHub подписывается новым отладочным ключом, и обновление не встанет поверх старой версии. Ключ создаётся один раз:

```sh
keytool -genkeypair -v -keystore release.jks -alias ytc -keyalg RSA -keysize 4096 -validity 10000
base64 -w0 release.jks   # → секрет ANDROID_KEYSTORE_BASE64
```

Ещё нужны секреты `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS=ytc` и `ANDROID_KEY_PASSWORD`. Сам `release.jks` в репозиторий не кладите.

**Тесты** не ходят в YouTube: роль yt-dlp играет сам тестовый бинарник, а звук он генерирует через ffmpeg (без ffmpeg звуковые тесты пропускаются).
Проверяются точность реза, все форматы, кэш, частичная загрузка длинных видео, ошибки, очистка, защита от чужих сайтов, доступ с телефона и переносной режим.
Сетевой тест загрузки настоящих компонентов запускается отдельно: `YTC_NET_TESTS=1 go test ./internal/deps/`.

## Устройство

```
cmd/yt-sound-cutter/   запуск: режимы, браузер, автовыключение, окно с ошибкой
internal/
  config/      настройки из переменных окружения, переносной режим
  deps/        поиск, скачивание и обновление yt-dlp, ffmpeg, deno
  youtube/     разбор ссылок, вызов yt-dlp, кэш аудио
  audio/       нарезка и конвертация через ffmpeg
  jobs/        очередь задач, очистка старых файлов
  server/      HTTP API, события, доступ с телефона
  procutil/    запуск программ без окон и с завершением всего дерева процессов
  timeparse/   разбор времени «1:23.5», «1m23s»
  testutil/    заглушка yt-dlp и помощники для тестов
web/           интерфейс (встраивается в программу)
tools/package/ сборка дистрибутивов: установщик Windows (Inno Setup), .deb, .rpm,
               portable-архивы, .app для macOS, значки
android/       Android-приложение: WebView + сервер на Go + youtubedl-android
docs/          сайт проекта (GitHub Pages)
```

## English

**YT Sound Cutter** is a free desktop app to **cut audio clips from YouTube videos** and save them as **MP3, OGG (Opus), WAV or M4A**.
Paste a YouTube link, mark the fragment in the built-in player and get a sample-accurate sound file. Clips stay on a soundboard and play with keys 1–9.

- Windows installer ([YT-Sound-Cutter-Setup.exe](https://github.com/TabletBoii/yt-sound-cutter/releases/latest/download/YT-Sound-Cutter-Setup.exe)) and portable ZIP, Linux `.deb`, `.rpm` and portable tarball, macOS app, Android APK.
- No Python or command line: yt-dlp, ffmpeg and deno are downloaded and kept up to date automatically.
- Works with videos, Shorts, live streams and YouTube Music; only the needed part of long videos is downloaded.
- Loudness normalization (EBU R128), fade in/out, HTTP API, Docker image, phone access via QR code.
- The interface is in Russian.

## О правах

Это инструмент для личного использования: короткие фрагменты для мемов, реакций, монтажа.
Звуки в роликах принадлежат их авторам. Соблюдайте авторские права и условия использования YouTube, особенно если публикуете результат.
На скриншоте — мультфильм [Big Buck Bunny](https://peach.blender.org) © Blender Foundation, лицензия CC BY 3.0.
