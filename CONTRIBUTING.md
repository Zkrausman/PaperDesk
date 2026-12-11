# Contributing

PaperDesk is an alpha local editor and device emulator. The repository's host and simulator checks do not establish physical E1002 behavior. Keep that distinction explicit in code, docs, and review notes. Project code is licensed under MIT; bundled data and media retain their own terms in the [assets and licensing guide](docs/assets-and-licensing.md).

## Boundaries

- Keep the editor loopback-only and preserve private local storage behavior.
- Keep calendar and photo inputs explicitly selected. Do not add account access, background collection, or automatic publication of local content.
- Keep optional public data requests limited to their documented hosts, routes, and fields. Never include private coordinates, calendar data, API contact details, credentials, workspace files, or user photos in fixtures or logs.
- Keep Next Studio isolated until the migration ledger's integration and acceptance gates are completed.
- Do not flash or exercise physical hardware as part of unattended development. Physical acceptance must follow the repository checklist under owner supervision.
- For every bundled image, dataset, font, or other third-party material, retain its source URL, exact item identity, rights statement, and digest where practical. Do not infer a license from age, source availability, or an item's presence in the repository.

## Checks

Use the smallest relevant source checks for the change. The [root README](README.md) lists deterministic Go and JavaScript unit commands; the [bug-bash matrix](docs/bug-bash-matrix.md) maps features to broader acceptance. Review hosted CI for the exact branch before reporting its result. Browser rendering, native Windows behavior, and physical device behavior require their own acceptance evidence.

See the [documentation index](docs/README.md) for canonical feature, host, migration, and firmware guides.
