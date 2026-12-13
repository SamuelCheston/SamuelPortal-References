---
title: About Samuel's personal portal
publishedAt: 2026-11-30
summary: What this portal is, what it shares, how to explore it, and where conversation data lives.
tags: personal portal, AI chat, projects, privacy
lang: en
---

# About Samuel's personal portal

## What this portal is
I'm Samuel. This is my first-person project portal: a chat entrance to the projects I build, how they fit together, and the games I make. Visitors ask directly instead of browsing page after page, and answers introduce each project's role, how components combine, and what state it is in. It is a portfolio, not a customer-support channel, and the interface is available in Simplified Chinese and English.

## What it shares
The material covers identity and Minecraft services, Rusted Warfare servers and matchmaking, deployment and release tooling, portals and documentation, simulation games, and standalone experiments. The catalogue currently lists 43 repositories, including renamed projects and archived PHP-era code. Answers start from a local reference set and may consult linked public documentation when a question goes beyond what that set covers.

## How to explore
Ask by project name ("What is Scribe?"), by a complete chain ("Which projects make up the Minecraft skin site?"), by comparison ("Armorial vs BlessingSkin"), or by history ("When was HRPAuth renamed?"). Old names work too. The home screen offers six starting points: what the portal is, which topics exist, how to find answers faster, how the skin-site services fit together, the Armorial identity ecosystem, and the confirmed project renames.

## Privacy and conversation storage
Conversation history stays in the visitor's own browser; each browser keeps its own copy and can clear it. Questions are sent to the site-configured model service to generate an answer, and the server may fetch public documents from a maintained allowlist when local evidence is insufficient. Visitors use the site's model settings. Do not enter passwords, identity numbers or contact details.

## Health endpoint response
- Earlier Next.js build ID fallback: if `.next/BUILD_ID` was empty, whitespace-only, missing, or unreadable, the JSON response contained `"buildId": null`. The service read the file once at module load and handled those cases without changing the HTTP status.
- Go build ID: `buildId` comes from the running binary's build metadata. Local builds default to `development`.
- Go HTTP status: `GET /api/health` returns HTTP 200 with `ok: true` when its running reference corpus is available. If reading the corpus fails in the running service, it returns HTTP 500 with `ok: false`.
- Public fields include `ok`, `buildId`, `referenceCount`, `modelMode`, `modelTarget`, and `researchModelTarget`. The Go response also includes `referenceVersion` and `answerRouting`. Model diagnostics expose `apiKeyConfigured` as a boolean for each target and omit the API key itself.

## Reference pack startup validation
A malformed versioned pack can prevent the Go service from starting.
