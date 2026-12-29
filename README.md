# foto-ill

Photo gallery manager for sorting, tagging, and organizing images. It runs in two versions that share the same interface and API code:

- **Web:** React 19 · Go / Gin · MySQL
- **Desktop (macOS):** the same frontend and API in a [Wails](https://wails.io) window · SQLite

Moving photos to the Trash, opening them, and Photoshop use macOS commands, so the web version's server is also meant to run on a Mac.

## Features

- Browse folders, filter by mark, and view photos full screen
- Mark photos as Like, GP, Nomad or Book, and rank them
- Collections for each mark; the Book collection also stores the page placement
- Rotate JPEGs without quality loss, by changing only the EXIF orientation
- Find duplicates: files with the same name and size
- Trash bin that moves photos to the macOS Trash after a confirmation

### Keyboard shortcuts in the photo viewer

| Key | Action |
|---|---|
| `←` / `→` | Previous / next photo |
| `E` | Like |
| `D` | Del: put into the trash bin or take out |
| `Esc` | Close |

`E` and `D` do nothing in the Book collection, which has no such buttons.

---

## Desktop app (macOS)

Needs no MySQL and opens no network port. To build it, you need Node.js ≥ 18, Go ≥ 1.23 and the Xcode Command Line Tools.

```bash
npm install
go install github.com/wailsapp/wails/v2/cmd/wails@v2.12.0
cd desktop
wails build -skipbindings
```

This creates `desktop/build/bin/foto-ill.app`. The app is not signed with an Apple developer certificate, so other Macs will warn about it.

Choose the photo folder on the first start, or later with **File → Open Photo Folder…** (`Cmd+O`). Missing thumbnails are created while you browse.

Data is stored in `~/Library/Application Support/foto-ill`, with separate marks and thumbnails for each photo folder.

### Copy marks from the web version

With `server/.env` configured (see below) and the app closed:

```bash
cd desktop
go run ./cmd/import-marks
```

MySQL is only read, and the app opens the same photo folder with the same thumbnails. Marks are **not** synchronized afterwards, while the photo files are shared: rotating or deleting a photo in one version affects the other.

`go run ./cmd/import-marks -replace` copies the marks again and overwrites those made in the app.

---

## Web version

### Prerequisites

- Node.js ≥ 18 + npm
- Go ≥ 1.23
- MySQL 5.7. MySQL 8 does not work yet: `rank` is a reserved word there, and the queries do not quote it.

### 1. Environment

```bash
cp .env.example .env                    # frontend
cp server/.env.example server/.env      # backend
```

`REACT_APP_API_URL` in `.env` points to the Go server (default `http://localhost:8080`).

Edit `server/.env`:

| Variable | Description |
|---|---|
| `DB_DSN` | MySQL connection string (required) |
| `ASSETS_DIR` | Absolute path to `public/assets/origin` (required) |
| `THUMBS_DIR` | Absolute path to `public/assets/300`; the frontend loads thumbnails only from there |
| `API_KEY` | Leave empty: the frontend does not send a key. If set, requests need the `X-API-Key` header |
| `CORS_ALLOWED_ORIGINS` | Comma-separated allowed origins (default: `http://localhost:3000`) |
| `PORT` | Server port (default: `8080`) |
| `PHOTOSHOP_APP` | macOS app name (default: `Adobe Photoshop 2025`) |

The example file has different values for `THUMBS_DIR` and `API_KEY`, so change both.

### 2. Database

Create the database, a user and the table:

```sql
CREATE DATABASE `foto-ill` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'foto'@'localhost' IDENTIFIED BY 'yourpassword';
GRANT ALL PRIVILEGES ON `foto-ill`.* TO 'foto'@'localhost';

USE `foto-ill`;
CREATE TABLE `acts` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `name` VARCHAR(2555),
  `type` VARCHAR(45),
  `folder` VARCHAR(255),
  `comment` LONGTEXT,
  `like` TINYINT,
  `delete` TINYINT,
  `gp` TINYINT,
  `nomad` TINYINT,
  `book` TINYINT,
  `rank` INT,
  `data` LONGTEXT
);
```

### 3. Photos

Put the photos into `public/assets/origin`. This folder is not tracked in git. After the start, press **Generate Thumbs** to create the thumbnails; press it again after adding photos.

### 4. Start

```bash
./dev.sh
```

The script installs the dependencies and starts both servers. To start them separately:

```bash
npm install
npm start                       # frontend on :3000
```

```bash
cd server
go run main.go                  # API on :8080
```

The dev server ignores changes in `public/assets`, so reload the page after editing a photo in another app.

`npm run build` does not copy `public/assets` into the build.

---

## Tests

```bash
cd server && go test ./...
cd desktop && go test ./...     # after the first `wails build`, which creates the embedded frontend
```

There are no working frontend tests yet.

---

## Project structure

```
foto-ill/
├── src/                          # React app, shared by both versions
│   ├── api.js                    # API address
│   ├── assets.js                 # Photo and thumbnail URLs
│   ├── usePreloadedPhotos.js     # Loads neighbouring photos in the viewer
│   └── components/
│       ├── Folders.js            # Gallery browser with tagging
│       ├── Sandbox.js            # Collections (GP / Liked / Nomad / Book)
│       ├── Duplicates.js         # Files with the same name and size
│       ├── Bin.js                # Trash bin
│       ├── RotateButtons.js
│       └── Thumb.js              # Lazy-loaded thumbnail
├── server/
│   ├── main.go                   # Web server: settings, MySQL, CORS
│   ├── api/                      # API shared by both versions
│   └── .env.example
├── desktop/
│   ├── main.go, app.go           # Wails window, menu and request handling
│   ├── library/                  # Settings and SQLite for each photo folder
│   └── cmd/import-marks/         # Copies marks from MySQL
├── scripts/                      # Wrappers for react-scripts that skip public/assets
├── public/
│   └── assets/                   # Photo files (not tracked in git)
│       ├── origin/               # Originals
│       └── 300/                  # Thumbnails
├── .env.example
└── dev.sh                        # Starts the web version
```

---

## API endpoints

The desktop app serves the same endpoints under `/api`.

| Method | Path | Description |
|---|---|---|
| `GET` | `/scan?path=` | List files and folders at path |
| `GET` | `/actions?path=` | Get marks for items in path |
| `POST` | `/actions?name=&action=` | Toggle `like`, `del`, `gp`, `nomad` or `book`; change the rank with `up` or `down` |
| `POST` | `/actions` | Merge values into the photo's data. JSON body: `{"name": "…", "data": {"crop": true}}` |
| `GET` | `/all-gp`, `/all-liked`, `/all-nomad`, `/all-book` | All photos with the mark |
| `GET` | `/duplicates` | Groups of files with the same name and size |
| `GET` | `/trash-bin` | Photos marked for deletion |
| `POST` | `/empty` | Move trash-bin photos to the macOS Trash. JSON body: `{"ids": [1, 2]}` |
| `POST` | `/rotate?name=&direction=` | Rotate a JPEG `left` or `right` |
| `POST` | `/generate-thumbs` | Create missing thumbnails and turn sideways ones upright |
| `GET` | `/open-item?name=` | Open the file in its default app |
| `GET` | `/photoshop?name=` | Open the file in Photoshop |
| `GET` | `/move-gp` | Unfinished and not used by the interface: it does not take `ASSETS_DIR` into account |
