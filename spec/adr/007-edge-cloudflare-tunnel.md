# ADR 007 — Edge for v1: Cloudflare Tunnel

Date: 2026-11-30 · Status: accepted for v1 · Decisions: D61, D69

## Context

v1 runs on the owner's hardware at home (Proxmox, Intel N100) (D61). It must
be reachable from the internet over HTTPS without exposing the home network
more than necessary. Learners can be minors, and their recordings travel
through whatever sits in front of the app (O1).

## Options

- **Cloudflare Tunnel**: `cloudflared` opens an outbound connection to
  Cloudflare; no router ports opened; home IP hidden; free; TLS certificates
  handled. Cloudflare terminates TLS: traffic is decrypted at its edge
  (recordings, nicknames, author emails, cookies) and re-encrypted into the
  tunnel. Cloudflare acts as a data processor and offers a standard DPA.
- **Tailscale Funnel**: relays encrypted traffic without decrypting it; the
  certificate lives on our server. Easy setup. A `*.ts.net` hostname (custom
  domains to be checked) and bandwidth limits.
- **Own VPS as relay**: a small VPS forwards encrypted traffic to home over
  WireGuard, without decrypting it. A few € per month and more setup.
- **Port forwarding + dynamic DNS**: free and direct, TLS ends on our server.
  Exposes the home IP and router.

## Decision

Cloudflare Tunnel for v1. Move to dynamic DNS or a VPS, with TLS ending on
our own server, when demand grows or the privacy review (O1) asks for it.

## Consequences

- No reverse proxy needed at home in v1: `cloudflared` forwards to the app.
- The client IP must be read from the `CF-Connecting-IP` header (rate limits,
  FR-ACC-05). It is always trusted (D125); the app's port must not be exposed
  directly.
- Cloudflare's processing of learner audio is part of the privacy review
  (O1).
- Nothing in the app depends on Cloudflare: changing the edge is an
  infrastructure change only.
