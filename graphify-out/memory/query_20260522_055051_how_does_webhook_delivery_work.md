---
type: "query"
date: "2026-05-22T05:50:51.816426+00:00"
question: "how does webhook delivery work"
contributor: "graphify"
source_nodes: ["Webhook", "WebhookWorker", "WebhookDelivery"]
---

# Q: how does webhook delivery work

## Answer

WebhookWorker processes deliveries from a Redis queue, signs payloads with HMAC-SHA256, and delivers via HTTP POST with retry backoff

## Source Nodes

- Webhook
- WebhookWorker
- WebhookDelivery