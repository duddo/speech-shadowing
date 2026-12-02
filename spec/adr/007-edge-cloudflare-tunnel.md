# ADR 007 — Edge for v1: Cloudflare Tunnel

Date: 2026-11-30 · Status: accepted for v1 · Decisions: D61, D69

## Context

v1 runs on the owner's hardware at home (Proxmox, Intel N100) (D61). It must
be reachable from the internet over HTTPS without exposing the home network
more than necessary. Learners can be minors, and their recordings travel
through whatever sits in front of the app.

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

Cloudflare Tunnel for the testers and pilot stages. Before the public stage,
move to dynamic DNS or a VPS relay, with TLS ending on our own server
(D152). Revised 2026-12-02 after the legal sweep: Cloudflare is a lawful
processor, but it decrypts children's voices and the EU–US Data Privacy
Framework is under legal challenge.

## Consequences

- No reverse proxy needed at home in v1: `cloudflared` forwards to the app.
- The client IP must be read from the `CF-Connecting-IP` header (rate limits,
  FR-ACC-05). It is always trusted (D125); the app's port must not be exposed
  directly.
- Cloudflare's processing of learner audio is accepted until the public
  stage, and listed in the privacy notes (D157).
- Cloudflare features that set cookies or inject scripts stay off: Bot Fight
  Mode (its `__cf_bm` cookie would break D46), Web Analytics, Email Address
  Obfuscation, Rocket Loader.
- When the edge changes, the client IP source (D125) must change with it:
  without Cloudflare, `CF-Connecting-IP` can be faked by anyone.
- Nothing in the app depends on Cloudflare: changing the edge is an
  infrastructure change only.
