# nzbup

A Telegram bot that automates downloading files via aria2c and uploading them to Usenet using ngPost.

## Overview

**nzbup** is a Go-based automation tool that:
- Accepts download URLs via Telegram commands
- Downloads files using aria2c (a powerful download manager)
- Automatically compresses and uploads completed downloads to Usenet via ngPost
- Generates and shares NZB files for easy retrieval
- Provides real-time download status tracking

## Prerequisites

Before setting up nzbup, ensure you have:

- **Go** 1.25.5 or higher ([install guide](https://go.dev/doc/install))
- **aria2c** - Download manager with RPC support
- **ngPost** - Usenet posting tool ([GitHub](https://github.com/mbruel/ngPost))
- **Telegram Bot Token** - Create via [@BotFather](https://t.me/botfather)
- **Usenet Account** - For uploading files

### Edit Configuration

```bash
cp example.nzbup.yaml .nzbup.yaml
```

Edit `.nzbup.yaml` with your settings:

### Build the Application

```bash
make build
```

### Telegram Commands

Once the bot is running, use these commands in Telegram:

- **`/post <URL>`** - Download a file
  ```
  /post https://example.com/file.zip
  ```

- **`/status <GID>`** - Check download status
  ```
  /status 1234567890abcdef
  ```

- **`/cancel <GID>`** - Cancel a download
  ```
  /cancel 1234567890abcdef
  ```

- **`/help`** - Show help message

### Building for Production

```bash
# Build binary
make build

# Install to ~/.local/bin
make install
```

## Contributing

Contributions are welcome! Please:
1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Submit a pull request

Follow this guide for Go code style: https://google.github.io/styleguide/go/
