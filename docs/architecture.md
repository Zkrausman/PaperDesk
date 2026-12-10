# PaperDesk architecture

PaperDesk runs as a Go program on the user's computer. The classic browser editor talks to a loopback-only local server. Workspace settings, explicitly imported files, caches, and generated output stay in local storage unless the user deliberately exports a file.

```mermaid
flowchart LR
    A[Classic browser editor] <--> B[Go loopback host]
    B <--> C[Local workspace and selected files]
    B --> D[Local six-ink renderer]
    D --> E[PNG preview and export]
    F[Explicit optional public data requests] --> B
    G[Separate ESP32 firmware path] --> H[Device frame feed]
```

The renderer uses bundled artwork and data where available and does not make network requests while composing a frame. Weather, astronomy, and calendar features have separate, explicit source paths; the product guide documents their hosts, fields, update behavior, and local cache boundaries.

Next Studio is an optional frontend migration with its own parity ledger. The classic editor remains the supported default. Firmware is a separate program and frame-feed path. Host tests and simulator output do not establish panel, Wi-Fi, refresh, or pigment behavior on a physical E1002; use the [firmware verification notes](../firmware/verification.md) and [first power-on checklist](../firmware/first-power-on.md) for those boundaries.
