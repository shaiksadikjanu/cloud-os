# Cloud-OS Architecture

## Overview
Cloud-OS is a browser-based cloud terminal. It provides a real PTY shell
session over WebSocket, accessible from any browser with no installation.

## Stack
- **Backend**: Go 1.22.4
- **Terminal**: creack/pty — real pseudo-terminal
- **WebSocket**: gorilla/websocket
- **Frontend**: xterm.js 5.3.0 + FitAddon
- **Process manager**: systemd
- **Server**: EC2 t3.micro, Ubuntu 24.04 LTS, ap-south-1

## Structure
cloud-os/
├── cmd/main.go              — entry point, HTTP routing
├── internal/
│   ├── terminal/            — PTY + WebSocket bridge
│   ├── auth/                — authentication (upcoming)
│   └── fs/                  — file operations (upcoming)
├── web/
│   ├── static/index.html    — terminal frontend
│   └── templates/           — future templates
└── docs/                    — architecture + decisions

￼
BASH
￼▶ Run

## How the terminal works
1. Browser opens WebSocket to /ws/terminal
2. Server spawns /bin/bash with a PTY via creack/pty
3. Raw bytes flow both ways — browser keystrokes → PTY, PTY output → browser
4. xterm.js renders the output exactly as a real terminal would

## What's next
- [ ] Terminal resize handling (SIGWINCH)
- [ ] Authentication layer
- [ ] File manager
- [ ] Monaco code editor
- [ ] System monitor panel
