# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Felix is an AI-powered personal assistant with a Python backend and a Go-based edge service (`felix-pi`, likely for Raspberry Pi). The backend integrates with Claude AI, Google services (Gmail/Calendar), wake-word detection (Porcupine), TTS, and job search (Indeed).

**Deployment tiers** (set via `FELIX_DEPLOYMENT_TIER`): `self_hosted` | `hybrid` | `cloud`

## Infrastructure Stack

- **Backend**: Python (pytest for testing)
- **Database**: PostgreSQL at `postgresql://felix:felix@localhost:5432/felix`
- **Cache/Broker**: Redis at `redis://localhost:6379`
- **Edge service**: Go (`../felix-pi/`)
- **Local dev**: Docker Compose (`docker-compose.yml`)

## Environment Setup

Copy `.env.example` to `.env` and fill in the required keys:
- `ANTHROPIC_API_KEY` — Claude AI
- `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` / `GOOGLE_REDIRECT_URI` — Gmail and Calendar OAuth
- `PORCUPINE_ACCESS_KEY` — wake-word detection
- `COQUI_MODEL_PATH` — self-hosted TTS (only for `self_hosted` tier)
- `AWS_*` — cloud TTS via Polly (only for `cloud` tier)
- `INDEED_API_KEY` — Job Hunt Expert feature
